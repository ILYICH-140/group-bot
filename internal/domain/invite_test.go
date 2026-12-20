package domain

import (
	"errors"
	"testing"
	"time"
)

func TestInviteIsExpired(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

	if (Invite{}).IsExpired(now) {
		t.Fatal("zero expiry must not be expired")
	}
	if !(Invite{ExpiresAt: now.Add(-time.Second)}).IsExpired(now) {
		t.Fatal("past expiry must be expired")
	}
	if (Invite{ExpiresAt: now.Add(time.Second)}).IsExpired(now) {
		t.Fatal("future expiry must not be expired")
	}
}

func TestInviteIsExhausted(t *testing.T) {
	cases := []struct {
		max, used int
		want      bool
	}{
		{1, 0, false},
		{1, 1, true},
		{5, 4, false},
		{5, 5, true},
		{5, 6, true},
	}
	for _, c := range cases {
		if got := (Invite{MaxUses: c.max, UsedCount: c.used}).IsExhausted(); got != c.want {
			t.Errorf("%d/%d: got %v want %v", c.used, c.max, got, c.want)
		}
	}
}

func TestInviteIsUsable(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		inv  Invite
		want error
	}{
		{"valid personal", Invite{MaxUses: 1, UsedCount: 0, ExpiresAt: now.Add(time.Hour)}, nil},
		{"valid group", Invite{MaxUses: 50, UsedCount: 10, ExpiresAt: now.Add(time.Hour)}, nil},
		{"no expiry", Invite{MaxUses: 1, UsedCount: 0}, nil},
		{"revoked", Invite{MaxUses: 1, IsRevoked: true}, ErrInviteRevoked},
		{"expired", Invite{MaxUses: 1, ExpiresAt: now.Add(-time.Minute)}, ErrInviteExpired},
		{"exhausted", Invite{MaxUses: 1, UsedCount: 1}, ErrInviteExhausted},
		{"exhausted at limit", Invite{MaxUses: 5, UsedCount: 5}, ErrInviteExhausted},
		{"revoked wins over expired", Invite{IsRevoked: true, ExpiresAt: now.Add(-time.Hour)}, ErrInviteRevoked},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.inv.IsUsable(now); !errors.Is(got, c.want) {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}
