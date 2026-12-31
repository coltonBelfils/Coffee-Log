package auth

import (
	"context"

	"coffeelog/internal/store"
)

type ctxKey int

const (
	userCtxKey ctxKey = iota + 1
	sessionTokenHashCtxKey
)

// WithUser stores the authenticated user on ctx.
func WithUser(ctx context.Context, user *store.User) context.Context {
	return context.WithValue(ctx, userCtxKey, user)
}

// UserFromContext returns the authenticated user from ctx, if present.
func UserFromContext(ctx context.Context) (*store.User, bool) {
	u, ok := ctx.Value(userCtxKey).(*store.User)
	return u, ok && u != nil
}

// WithSessionTokenHash attaches the current session cookie's token hash to ctx.
func WithSessionTokenHash(ctx context.Context, tokenHash string) context.Context {
	return context.WithValue(ctx, sessionTokenHashCtxKey, tokenHash)
}

// SessionTokenHashFromContext returns the current session cookie's token hash, if present.
func SessionTokenHashFromContext(ctx context.Context) (string, bool) {
	h, ok := ctx.Value(sessionTokenHashCtxKey).(string)
	return h, ok && h != ""
}
