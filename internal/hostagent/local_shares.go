package hostagent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

type shareRun struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func readPrivateProfile(stateDir, name string, dst any) error {
	if stateDir == "" {
		return errors.New("missing device state")
	}
	root, err := os.OpenRoot(stateDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(filepath.Join("network-grants", name))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !privateGrant(f, info) || info.Size() > 64<<10 {
		return errors.New("expected a private profile")
	}
	d := json.NewDecoder(io.LimitReader(f, 64<<10))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		return errors.New("invalid profile")
	}
	return nil
}

func (s *LocalControlServer) shareConflictLocked(share LocalShare) error {
	for _, v := range s.shares {
		// Two starts can pass the kernel route check before either interface exists.
		if share.tun && v.tun && sameSubnet(share.VirtualAddress, v.VirtualAddress) {
			return errors.New("virtual network already in use")
		}
		if v.ID == share.ID || v.run != nil && v.LocalTarget == share.LocalTarget {
			return errors.New("network instance or local port already in use")
		}
	}
	return nil
}

// Reserve the instance before spawning so offline unbind can also cancel a pending start.
func (s *LocalControlServer) startShare(ctx context.Context, share LocalShare, epoch uint64, expires time.Time, worker func(context.Context, chan<- struct{})) (LocalShare, error) {
	s.mu.Lock()
	if s.hostRole == HostRoleClientOnly || epoch != s.grantEpoch || s.closed {
		s.mu.Unlock()
		return share, errors.New("enable the local development channel first")
	}
	if err := s.shareConflictLocked(share); err != nil {
		s.mu.Unlock()
		return share, err
	}
	// Keep the share alive after the caller disconnects, bounded by the grant and daemon lifecycle.
	life, cancel := context.WithDeadline(context.Background(), expires)
	run := &shareRun{cancel: cancel, done: make(chan struct{})}
	share.run = run
	s.shares[share.ID] = share
	s.mu.Unlock()
	ready := make(chan struct{}, 1)
	go func() {
		defer s.removeFinished(share.ID, run)
		defer close(run.done)
		defer cancel()
		worker(life, ready)
	}()
	select {
	case <-ctx.Done():
	case <-run.done:
	case <-ready:
		s.mu.Lock()
		current, ok := s.shares[share.ID]
		if ok && current.run == run && life.Err() == nil && ctx.Err() == nil {
			current.ready = true
			if current.PublicURL != nil {
				// Older daemons returned a synthesized URL without checking its route.
				current.VerifiedAt = time.Now().UTC().Format(time.RFC3339)
			}
			s.shares[share.ID] = current
			s.mu.Unlock()
			return current, nil
		}
		s.mu.Unlock()
	}
	cancel()
	<-run.done
	return share, errors.New("network process or route verification failed")
}

// A previous process may finish its cleanup after the same instance was reconnected.
func (s *LocalControlServer) removeFinished(id string, run *shareRun) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shares[id].run == run {
		delete(s.shares, id)
	}
}
