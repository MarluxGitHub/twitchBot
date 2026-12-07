package events

import (
	"context"
	"testing"
	"time"
)

func TestRecentAlertsKeepsLastN(t *testing.T) {
	bus := NewBus()
	r := NewRecentAlerts(bus, 3)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.Run(ctx)
	time.Sleep(20 * time.Millisecond) // Subscribe abwarten

	for _, u := range []string{"a", "b", "c", "d"} {
		bus.Publish(NewAlert(Alert{Type: AlertFollow, User: u}))
	}
	bus.Publish(NewHype("ignoriert"))

	deadline := time.After(time.Second)
	for {
		snap := r.Snapshot()
		if len(snap) == 3 && snap[2].User == "d" {
			if snap[0].User != "b" {
				t.Fatalf("älteste = %q, want b", snap[0].User)
			}
			return
		}
		select {
		case <-deadline:
			t.Fatalf("Historie = %+v", snap)
		case <-time.After(10 * time.Millisecond):
		}
	}
}
