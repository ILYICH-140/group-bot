package domain

import "errors"

var (
	ErrNotFound = errors.New("not found")

	ErrGroupNotFound = errors.New("group not found")

	ErrStudentNotFound     = errors.New("student not found")
	ErrAlreadyMember       = errors.New("already a member of this group")
	ErrMultipleMemberships = errors.New("student belongs to multiple groups")

	ErrInviteNotFound  = errors.New("invite not found")
	ErrInviteRevoked   = errors.New("invite revoked")
	ErrInviteExpired   = errors.New("invite expired")
	ErrInviteExhausted = errors.New("invite exhausted")

	ErrQueueNotFound  = errors.New("queue not found")
	ErrQueueClosed    = errors.New("queue is closed")
	ErrAlreadyInQueue = errors.New("already in queue")
	ErrNotInQueue     = errors.New("not in queue")
	ErrLastInQueue    = errors.New("last in queue")
	ErrInvalidTitle   = errors.New("invalid title")
	ErrInvalidPairNum = errors.New("invalid pair number")
	ErrInvalidDate    = errors.New("invalid date")
	ErrTopicNotSet    = errors.New("queue topic is not set")

	ErrInvalidStatus = errors.New("invalid attendance status")

	ErrUnauthorized = errors.New("unauthorized")
)
