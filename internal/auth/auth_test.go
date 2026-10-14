package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"studioos/platform/internal/auth"
	"studioos/platform/internal/domain"
)

func TestDevSignsInThePersonNamedInTheHeader(t *testing.T) {
	me := domain.Actor{UserID: uuid.New(), Role: domain.RoleAdmin}
	member := domain.Actor{UserID: uuid.New(), Role: domain.RoleMember}
	lookups := 0
	d := &auth.Dev{Actor: me, Lookup: func(_ context.Context, email string) (domain.Actor, error) {
		lookups++
		if email == "member@example.test" {
			return member, nil
		}
		return domain.Actor{}, errors.New("no such person")
	}}
	header := func(v string) func(string) string {
		return func(name string) string {
			if name == auth.DevUserHeader {
				return v
			}
			return ""
		}
	}
	ctx := context.Background()
	if a, ok := d.Authenticate(ctx, header("")); !ok || a != me {
		t.Errorf("without the header: %v %v", a, ok)
	}
	for range 3 {
		if a, ok := d.Authenticate(ctx, header("member@example.test")); !ok || a != member {
			t.Errorf("with the header: %v %v", a, ok)
		}
	}
	if lookups != 1 {
		t.Errorf("a known person is looked up once, got %d", lookups)
	}
	if _, ok := d.Authenticate(ctx, header("stranger@example.com")); ok {
		t.Error("an unknown or deactivated person is refused")
	}
}
