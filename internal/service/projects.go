package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
)

type NewProject struct {
	UnitID   uuid.UUID
	Title    string
	ClientID *uuid.UUID
	OwnerID  *uuid.UUID
	DueOn    *time.Time
}

type ProjectFilter struct {
	UnitID *uuid.UUID
	Status *domain.ProjectStatus
	Limit  int32
}

func (s *Service) CreateProject(ctx context.Context, actor domain.Actor, in NewProject) (store.Project, error) {
	title, err := domain.CleanText("title", in.Title, 200)
	if err != nil {
		return store.Project{}, err
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return store.Project{}, err
	}
	year := domain.ProjectYear(s.now(), settings.Location())

	var project store.Project
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		// A share lock lets projects be created side by side while a unit can't be archived under them.
		if _, err := q.ShareLockUnit(ctx, in.UnitID); errors.Is(err, pgx.ErrNoRows) {
			return &domain.FieldError{Field: "unit_id", Reason: "unknown or archived unit"}
		} else if err != nil {
			return err
		}
		phase, err := q.FirstUnitPhase(ctx, in.UnitID)
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.FieldError{Field: "unit_id", Reason: "this unit has no phases yet"}
		} else if err != nil {
			return err
		}
		number, err := q.NextProjectNumber(ctx, year)
		if err != nil {
			return err
		}
		code, err := domain.NewProjectCode(settings.ProjectCodePrefix, year, number)
		if err != nil {
			return err
		}
		project, err = q.CreateProject(ctx, store.CreateProjectParams{
			Code:     code,
			UnitID:   in.UnitID,
			Title:    title,
			ClientID: in.ClientID,
			OwnerID:  in.OwnerID,
			PhaseID:  phase.ID,
			DueOn:    in.DueOn,
		})
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action:     "project.created",
			entityType: "project",
			entityID:   project.ID,
			projectID:  &project.ID,
			after:      project,
		})
	})
	if err != nil {
		return store.Project{}, store.Classify(err)
	}
	return project, nil
}

func (s *Service) GetProject(ctx context.Context, code domain.ProjectCode) (store.Project, error) {
	p, err := store.New(s.pool).GetProjectByCode(ctx, code)
	return p, store.Classify(err)
}

func (s *Service) ListProjects(ctx context.Context, f ProjectFilter) ([]store.Project, error) {
	projects, err := store.New(s.pool).ListProjects(ctx, store.ListProjectsParams{
		UnitID:   f.UnitID,
		Status:   (*string)(f.Status),
		RowLimit: f.Limit,
	})
	return projects, store.Classify(err)
}
