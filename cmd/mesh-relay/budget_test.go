package main

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"solomast/internal/mesh/pgstore"
)

func TestNodeRateSharedAcrossNetworks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var settled int64
		m := &nodeMeter{exchange: func(prev pgstore.Reservation, request int64) (pgstore.Reservation, error) {
			for _, v := range prev.Used {
				settled += v
			}
			credit := pgstore.Reservation{Mbps: 2, Day: time.Now(), Deadline: time.Now().Add(time.Hour), Used: map[string]int64{}}
			if request > 0 {
				credit.Held = burstBytes
			}
			return credit, nil
		}}
		if err := m.reserve(0); err != nil {
			t.Fatal(err)
		}
		before := time.Now()
		var wg sync.WaitGroup
		for _, name := range []string{"a", "b"} {
			wg.Go(func() {
				for range 125 {
					if !m.admit(t.Context(), name, 1000) {
						t.Error("unexpected drop")
						return
					}
				}
			})
		}
		wg.Wait()
		if err := m.reserve(0); err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(before); elapsed != time.Second || settled != 250000 {
			t.Fatalf("shared 2 Mbps: %d bytes in %s", settled, elapsed)
		}
		time.Sleep(time.Hour)
		// An idle period grants one burst to the node, regardless of the number of networks.
		if !m.admit(t.Context(), "a", burstBytes) {
			t.Fatal("missing burst")
		}
		if delay, ok := m.tryAdmit("b", 1); ok || delay <= 0 {
			t.Fatal("second network obtained a second burst")
		}
	})
}

func TestNodeBudgetFaultDoesNotReplay(t *testing.T) {
	calls := 0
	m := &nodeMeter{exchange: func(pgstore.Reservation, int64) (pgstore.Reservation, error) {
		calls++
		return pgstore.Reservation{}, errors.New("ambiguous commit")
	}}
	if err := m.reserve(1); err == nil {
		t.Fatal("ambiguous commit accepted")
	}
	if m.reserve(1) == nil || calls != 1 || m.admit(t.Context(), "home", 1) {
		t.Fatal("reservation replayed after a database failure")
	}
}
