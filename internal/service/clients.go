package service

import (
	"context"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
)

type NewClient struct {
	Name     string
	NameAr   *string
	Industry *string
	Website  *string
}

func (s *Service) CreateClient(ctx context.Context, actor domain.Actor, in NewClient) (store.Client, error) {
	name, err := domain.CleanText("name", in.Name, 200)
	if err != nil {
		return store.Client{}, err
	}
	nameAr, err := domain.CleanOptionalText("name_ar", in.NameAr, 200)
	if err != nil {
		return store.Client{}, err
	}
	industry, err := domain.CleanOptionalText("industry", in.Industry, 120)
	if err != nil {
		return store.Client{}, err
	}
	website, err := domain.CleanOptionalText("website", in.Website, 300)
	if err != nil {
		return store.Client{}, err
	}

	var client store.Client
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		client, err = q.CreateClient(ctx, store.CreateClientParams{
			Name:     name,
			NameAr:   nameAr,
			Industry: industry,
			Website:  website,
		})
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action:     "client.created",
			entityType: "client",
			entityID:   client.ID,
			after:      client,
		})
	})
	if err != nil {
		return store.Client{}, store.Classify(err)
	}
	return client, nil
}

func (s *Service) ListClients(ctx context.Context, limit int32) ([]store.Client, error) {
	clients, err := store.New(s.pool).ListClients(ctx, limit)
	return clients, store.Classify(err)
}
