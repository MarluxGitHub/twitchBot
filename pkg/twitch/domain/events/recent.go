package events

import (
	"context"
	"sync"
	"time"
)

// RecentAlert ist ein Alert samt Zeitstempel für die Historie.
type RecentAlert struct {
	Alert
	Time time.Time `json:"time"`
}

// RecentAlerts hält die letzten Alerts im Speicher vor. So kann ein neu geladenes
// Overlay (z. B. der Event-Ticker) seine Liste über /api/state wiederherstellen.
type RecentAlerts struct {
	bus Bus
	max int

	mu    sync.RWMutex
	items []RecentAlert // älteste zuerst
}

// NewRecentAlerts erzeugt die Historie mit Platz für max Einträge.
func NewRecentAlerts(bus Bus, max int) *RecentAlerts {
	if max < 1 {
		max = 20
	}
	return &RecentAlerts{bus: bus, max: max}
}

// Run sammelt Alerts vom Bus, bis ctx endet. Test-Alerts werden mitgeführt,
// damit man den Ticker ohne echte Ereignisse ausprobieren kann.
func (r *RecentAlerts) Run(ctx context.Context) {
	ch, unsubscribe := r.bus.Subscribe()
	defer unsubscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			if a, ok := ev.Payload.(Alert); ok && ev.Kind == KindAlert {
				r.add(RecentAlert{Alert: a, Time: ev.Time})
			}
		}
	}
}

func (r *RecentAlerts) add(a RecentAlert) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = append(r.items, a)
	if len(r.items) > r.max {
		r.items = r.items[len(r.items)-r.max:]
	}
}

// Snapshot liefert eine Kopie der Historie, neueste zuletzt.
func (r *RecentAlerts) Snapshot() []RecentAlert {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]RecentAlert, len(r.items))
	copy(out, r.items)
	return out
}
