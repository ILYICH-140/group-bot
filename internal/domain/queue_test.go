package domain

import (
	"errors"
	"testing"
)

func TestQueueCanJoin(t *testing.T) {
	if err := (Queue{IsOpen: true}).CanJoin(); err != nil {
		t.Fatalf("open queue: %v", err)
	}
	if err := (Queue{IsOpen: false}).CanJoin(); !errors.Is(err, ErrQueueClosed) {
		t.Fatalf("closed queue: got %v", err)
	}
}

func TestQueueIsScheduled(t *testing.T) {
	cases := []struct {
		name string
		q    Queue
		want bool
	}{
		{"scheduled", Queue{IsOpen: false, OpenAt: "2026-12-19 20:00"}, true},
		{"open queue with open_at", Queue{IsOpen: true, OpenAt: "2026-12-19 20:00"}, false},
		{"closed without open_at", Queue{IsOpen: false, OpenAt: ""}, false},
	}
	for _, c := range cases {
		if got := c.q.IsScheduled(); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
