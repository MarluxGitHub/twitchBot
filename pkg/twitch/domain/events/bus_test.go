package events

import (
	"testing"
	"time"
)

func TestBusFanOut(t *testing.T) {
	b := NewBus()
	ch1, unsub1 := b.Subscribe()
	ch2, unsub2 := b.Subscribe()
	defer unsub1()
	defer unsub2()

	b.Publish(NewDeathCounterChanged("chan", "deaths", 1))

	for i, ch := range []<-chan Event{ch1, ch2} {
		select {
		case got := <-ch:
			if got.Kind != KindDeathCounterChanged {
				t.Fatalf("subscriber %d: kind = %q, want %q", i, got.Kind, KindDeathCounterChanged)
			}
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d: timed out waiting for event", i)
		}
	}
}

func TestBusUnsubscribe(t *testing.T) {
	b := NewBus()
	ch, unsub := b.Subscribe()
	unsub()

	b.Publish(NewDeathCounterChanged("chan", "deaths", 1))

	select {
	case ev, ok := <-ch:
		if ok {
			t.Fatalf("received event %v after unsubscribe", ev)
		}
	default:
		// no event delivered — correct
	}
}

func TestBusDropsWhenFull(t *testing.T) {
	b := NewBus()
	ch, unsub := b.Subscribe()
	defer unsub()

	// Publish more than the buffer can hold while nothing drains; Publish must
	// not block and the excess must be dropped.
	total := subscriberBuffer + 10
	done := make(chan struct{})
	go func() {
		for i := 0; i < total; i++ {
			b.Publish(NewDeathCounterChanged("c", "deaths", i))
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish blocked when subscriber buffer was full")
	}

	got := 0
	for drained := false; !drained; {
		select {
		case <-ch:
			got++
		default:
			drained = true
		}
	}
	if got != subscriberBuffer {
		t.Fatalf("buffered events = %d, want %d (excess should be dropped)", got, subscriberBuffer)
	}
}
