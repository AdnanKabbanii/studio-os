package service

import (
	"context"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
)

func (s *Service) EnsureDevUser(ctx context.Context, email string) (domain.Actor, error) {
	u, err := store.New(s.pool).UpsertUserByEmail(ctx, store.UpsertUserByEmailParams{
		Email:       email,
		DisplayName: "Local Developer",
		Role:        domain.RoleAdmin,
	})
	if err != nil {
		return domain.Actor{}, store.Classify(err)
	}
	return domain.Actor{UserID: u.ID, Role: u.Role}, nil
}

// DevActor finds an active person by email, for the development sign-in that tests several people at once.
func (s *Service) DevActor(ctx context.Context, email string) (domain.Actor, error) {
	u, err := store.New(s.pool).GetActiveUserByEmail(ctx, email)
	if err != nil {
		return domain.Actor{}, store.Classify(err)
	}
	return domain.Actor{UserID: u.ID, Role: u.Role}, nil
}

func (s *Service) GetUser(ctx context.Context, id uuid.UUID) (store.User, error) {
	u, err := store.New(s.pool).GetUser(ctx, id)
	return u, store.Classify(err)
}
