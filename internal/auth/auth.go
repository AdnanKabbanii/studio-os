package auth

import (
	"context"
	"sync"

	"studioos/platform/internal/domain"
)

type Authenticator interface {
	Authenticate(ctx context.Context, header func(string) string) (domain.Actor, bool)
}

// DevUserHeader names the person a development request acts as, so tests and load runs can play
// several people at once. Only the development authenticator reads it.
const DevUserHeader = "X-Dev-User"

// Dev signs every request in as one person, or as the active person named in DevUserHeader. It is only
// ever constructed in development; staging and production get real sign-in or nothing.
type Dev struct {
	Actor  domain.Actor
	Lookup func(ctx context.Context, email string) (domain.Actor, error)
	known  sync.Map
}

func (d *Dev) Authenticate(ctx context.Context, header func(string) string) (domain.Actor, bool) {
	email := header(DevUserHeader)
	if email == "" || d.Lookup == nil {
		return d.Actor, true
	}
	if a, ok := d.known.Load(email); ok {
		return a.(domain.Actor), true
	}
	a, err := d.Lookup(ctx, email)
	if err != nil {
		return domain.Actor{}, false
	}
	d.known.Store(email, a)
	return a, true
}

type DenyAll struct{}

func (DenyAll) Authenticate(context.Context, func(string) string) (domain.Actor, bool) {
	return domain.Actor{}, false
}
