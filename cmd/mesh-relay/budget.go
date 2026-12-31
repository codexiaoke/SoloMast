package main

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"solomast/internal/mesh/pgstore"
)

const burstBytes = 64 << 10

type nodeMeter struct {
	mu        sync.Mutex
	credit    pgstore.Reservation
	remaining int64
	tokens    float64
	last      time.Time
	exchange  func(pgstore.Reservation, int64) (pgstore.Reservation, error)
	fault     error
}

func supportsMeter(ctx context.Context, core string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, core, "--solomast-meter-version") //nolint:gosec // G204: The trusted operator supplies an absolute core path.
	cmd.Env = []string{}
	out, err := cmd.Output()
	return err == nil && string(out) == "solomast-meter-v1\n"
}

// Always take the meter before the database session so all slots share one outstanding block.
func (m *nodeMeter) refresh(session *pgstore.RelaySession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.exchange = session.Exchange
	return m.reserve(0)
}

func (m *nodeMeter) refill(now time.Time) {
	if !m.last.IsZero() && m.credit.Mbps > 0 {
		m.tokens = math.Min(burstBytes, m.tokens+now.Sub(m.last).Seconds()*float64(m.credit.Mbps)*125000)
	}
	m.last = now
}

func (m *nodeMeter) reserve(request int64) error {
	// An ambiguous commit cannot be replayed. Stop this session and leave its reservation frozen.
	if m.fault != nil {
		return m.fault
	}
	next, err := m.exchange(m.credit, request)
	if err != nil {
		m.fault = err
		return err
	}
	m.refill(time.Now())
	if m.credit.Mbps == 0 {
		m.tokens = 0
	}
	m.credit = next
	m.remaining = next.Held
	return nil
}

func (m *nodeMeter) state() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fault != nil {
		return "failed"
	}
	if m.credit.Day.IsZero() {
		return "unconfigured"
	}
	if m.credit.Exhausted {
		return "exhausted"
	}
	return ""
}

func (m *nodeMeter) admit(ctx context.Context, slot string, n int64) bool {
	for ctx.Err() == nil {
		wait, ok := m.tryAdmit(slot, n)
		if wait == 0 {
			return ok
		}
		// Dropping every burst forces TCP into retransmission backoff, even with ample quota.
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
		}
	}
	return false
}

func (m *nodeMeter) tryAdmit(slot string, n int64) (time.Duration, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n <= 0 || n > 4<<20 || m.fault != nil || m.credit.Exhausted || m.credit.Day.IsZero() {
		return 0, false
	}
	now := time.Now()
	if m.remaining < n || !now.Before(m.credit.Deadline) {
		if m.reserve(n) != nil || m.remaining < n || !time.Now().Before(m.credit.Deadline) {
			return 0, false
		}
	}
	m.refill(time.Now())
	if m.credit.Mbps > 0 {
		if n > burstBytes {
			return 0, false
		}
		if missing := float64(n) - m.tokens; missing > 0 {
			return time.Duration(math.Ceil(missing * float64(time.Second) / (float64(m.credit.Mbps) * 125000))), false
		}
		m.tokens -= float64(n)
	}
	m.remaining -= n
	m.credit.Used[slot] += n
	return 0, true
}

func (p *relayProcess) openBudget() error {
	if p.meter == nil {
		return errors.New("missing relay meter")
	}
	l, err := (&net.ListenConfig{}).Listen(p.ctx, "unix", filepath.Join(p.dir, "budget.sock"))
	if err != nil {
		return err
	}
	life, cancel := context.WithCancel(p.ctx)
	done := make(chan struct{})
	// Each private directory belongs to exactly one core. Closing the listener cancels a pending accept.
	go func() {
		defer close(done)
		c, err := l.Accept()
		if err != nil {
			return
		}
		stop := context.AfterFunc(life, func() { _ = c.Close() })
		defer stop()
		defer func() { _ = c.Close() }()
		var buf [8]byte
		for {
			if _, err := io.ReadFull(c, buf[:]); err != nil {
				return
			}
			size := binary.BigEndian.Uint64(buf[:])
			if size == 0 || size > 4<<20 {
				return
			}
			reply := byte(0)
			if p.meter.admit(life, p.slot.ID, int64(size)) {
				reply = 1
			}
			if _, err = c.Write([]byte{reply}); err != nil {
				return
			}
		}
	}()
	p.closeBudget = func() { cancel(); _ = l.Close(); <-done }
	return nil
}
