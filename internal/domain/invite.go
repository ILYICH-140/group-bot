package domain

import "time"

type Invite struct {
	ID        int64
	Code      string
	GroupID   int64
	Role      Role
	MaxUses   int
	UsedCount int
	ExpiresAt time.Time // zero = no expiry
	IsRevoked bool
}

func (i Invite) IsExpired(now time.Time) bool {
	return !i.ExpiresAt.IsZero() && now.After(i.ExpiresAt)
}

func (i Invite) IsExhausted() bool {
	return i.UsedCount >= i.MaxUses
}

// IsUsable проверяет, можно ли сейчас использовать инвайт.
func (i Invite) IsUsable(now time.Time) error {
	if i.IsRevoked {
		return ErrInviteRevoked
	}
	if i.IsExpired(now) {
		return ErrInviteExpired
	}
	if i.IsExhausted() {
		return ErrInviteExhausted
	}
	return nil
}
