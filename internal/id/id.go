package id

import (
	"fmt"

	"github.com/google/uuid"
)

// New generates a new RFC 9562 UUIDv7 identifier as a canonical string.
func New() (string, error) {
	u, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("generate uuidv7: %w", err)
	}
	return u.String(), nil
}

// MustNew generates a UUIDv7 string and panics if entropy fails.
// Intended for tests and initialization paths where failure is unrecoverable.
func MustNew() string {
	s, err := New()
	if err != nil {
		panic(err)
	}
	return s
}

// Valid reports whether s is a syntactically valid UUID string.
func Valid(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}
