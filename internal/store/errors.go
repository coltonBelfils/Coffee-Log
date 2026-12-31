package store

import "errors"

var (
	// ErrNotFound is returned when a requested record does not exist.
	ErrNotFound = errors.New("not found")
	// ErrConflict is returned on uniqueness or optimistic concurrency conflicts.
	ErrConflict = errors.New("conflict")
	// ErrInvalidRef is returned when a referenced foreign entity does not exist.
	ErrInvalidRef = errors.New("invalid reference")
	// ErrBootstrapClosed is returned when attempting initial admin bootstrap after a user exists.
	ErrBootstrapClosed = errors.New("bootstrap is already closed")
	// ErrInvalidInvite is returned when an invite code is missing, revoked, expired, or exhausted.
	ErrInvalidInvite = errors.New("invalid or expired invite code")
	// ErrTokenReused is returned when a revoked or already-rotated refresh token is replayed.
	ErrTokenReused = errors.New("refresh token reuse detected")
	// ErrNotOwner is returned when changing a record that is visible to, but not owned by, the caller.
	ErrNotOwner = errors.New("not the owner")
	// ErrSystemList is returned when renaming or deleting a built-in list.
	ErrSystemList = errors.New("system lists cannot be renamed or deleted")
	// ErrLastAuthFactor is returned when deleting a credential would lock the user out of their account.
	ErrLastAuthFactor = errors.New("cannot remove last authentication factor")
)
