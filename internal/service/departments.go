package service

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
)

type DepartmentInput struct {
	Name   string
	NameAr *string
	UnitID *uuid.UUID
}

type DepartmentHead struct {
	UserID      uuid.UUID
	DisplayName string
}

type Department struct {
	store.ListDepartmentsRow
	Heads []DepartmentHead
}

func requireAdmin(actor domain.Actor) error {
	if actor.Role != domain.RoleAdmin {
		return domain.ErrForbidden
	}
	return nil
}

func cleanDepartment(in DepartmentInput) (string, *string, error) {
	name, err := domain.CleanText("name", in.Name, 120)
	if err != nil {
		return "", nil, err
	}
	nameAr, err := domain.CleanOptionalText("name_ar", in.NameAr, 120)
	return name, nameAr, err
}

func (s *Service) ListDepartments(ctx context.Context) ([]Department, error) {
	q := store.New(s.pool)
	rows, err := q.ListDepartments(ctx)
	if err != nil {
		return nil, store.Classify(err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	heads, err := q.ListDepartmentHeads(ctx, ids)
	if err != nil {
		return nil, store.Classify(err)
	}
	byDept := map[uuid.UUID][]DepartmentHead{}
	for _, h := range heads {
		byDept[h.DepartmentID] = append(byDept[h.DepartmentID], DepartmentHead{UserID: h.UserID, DisplayName: h.DisplayName})
	}
	out := make([]Department, len(rows))
	for i, r := range rows {
		out[i] = Department{ListDepartmentsRow: r, Heads: byDept[r.ID]}
		if out[i].Heads == nil {
			out[i].Heads = []DepartmentHead{}
		}
	}
	return out, nil
}

func (s *Service) CreateDepartment(ctx context.Context, actor domain.Actor, in DepartmentInput) (store.Department, error) {
	if err := requireAdmin(actor); err != nil {
		return store.Department{}, err
	}
	name, nameAr, err := cleanDepartment(in)
	if err != nil {
		return store.Department{}, err
	}
	var d store.Department
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		d, err = q.CreateDepartment(ctx, store.CreateDepartmentParams{Name: name, NameAr: nameAr, UnitID: in.UnitID})
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{action: "department.created", entityType: "department", entityID: d.ID, after: d})
	})
	if err != nil {
		return store.Department{}, store.Classify(err)
	}
	return d, nil
}

func (s *Service) UpdateDepartment(ctx context.Context, actor domain.Actor, id uuid.UUID, in DepartmentInput) (store.Department, error) {
	if err := requireAdmin(actor); err != nil {
		return store.Department{}, err
	}
	name, nameAr, err := cleanDepartment(in)
	if err != nil {
		return store.Department{}, err
	}
	var after store.Department
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		before, err := q.LockDepartment(ctx, id)
		if err != nil {
			return err
		}
		after, err = q.UpdateDepartment(ctx, store.UpdateDepartmentParams{ID: id, Name: name, NameAr: nameAr, UnitID: in.UnitID})
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{action: "department.updated", entityType: "department", entityID: id, before: before, after: after})
	})
	if err != nil {
		return store.Department{}, store.Classify(err)
	}
	return after, nil
}

// Archiving needs an empty department, so nobody is left with an archived home department.
func (s *Service) ArchiveDepartment(ctx context.Context, actor domain.Actor, id uuid.UUID) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	err := store.InTx(ctx, s.pool, func(q *store.Queries) error {
		before, err := q.LockDepartment(ctx, id)
		if err != nil {
			return err
		}
		members, err := q.CountDepartmentMembers(ctx, &id)
		if err != nil {
			return err
		}
		if members > 0 {
			return &domain.FieldError{Field: "department", Reason: "move its people to another department first"}
		}
		after, err := q.ArchiveDepartment(ctx, id)
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{action: "department.archived", entityType: "department", entityID: id, before: before, after: after})
	})
	return store.Classify(err)
}

// Only active leads and admins can head a department: heads approve gates and see their department's usage.
func (s *Service) SetDepartmentHeads(ctx context.Context, actor domain.Actor, id uuid.UUID, userIDs []uuid.UUID) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	slices.SortFunc(userIDs, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	userIDs = slices.Compact(userIDs)
	err := store.InTx(ctx, s.pool, func(q *store.Queries) error {
		if _, err := q.LockDepartment(ctx, id); err != nil {
			return err
		}
		people, err := q.GetUsersByIDs(ctx, userIDs)
		if err != nil {
			return err
		}
		if len(people) != len(userIDs) {
			return &domain.FieldError{Field: "heads", Reason: "unknown person"}
		}
		for _, p := range people {
			if p.DeactivatedAt != nil || (p.Role != domain.RoleLead && p.Role != domain.RoleAdmin) {
				return &domain.FieldError{Field: "heads", Reason: "only active leads and admins can head a department"}
			}
		}
		current, err := q.ListDepartmentHeads(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		before := make([]uuid.UUID, len(current))
		for i, h := range current {
			before[i] = h.UserID
		}
		if err := q.DeleteDepartmentHeads(ctx, id); err != nil {
			return err
		}
		for _, uid := range userIDs {
			if err := q.AddDepartmentHead(ctx, store.AddDepartmentHeadParams{DepartmentID: id, UserID: uid}); err != nil {
				return err
			}
		}
		return record(ctx, q, actor, auditEntry{
			action: "department.heads_changed", entityType: "department", entityID: id,
			before: map[string]any{"heads": before}, after: map[string]any{"heads": userIDs},
		})
	})
	return store.Classify(err)
}

func (s *Service) ListUsers(ctx context.Context) ([]store.User, error) {
	users, err := store.New(s.pool).ListUsers(ctx)
	return users, store.Classify(err)
}

func (s *Service) SetUserDepartment(ctx context.Context, actor domain.Actor, userID uuid.UUID, departmentID *uuid.UUID) (store.User, error) {
	if err := requireAdmin(actor); err != nil {
		return store.User{}, err
	}
	var after store.User
	err := store.InTx(ctx, s.pool, func(q *store.Queries) error {
		before, err := q.LockUser(ctx, userID)
		if err != nil {
			return err
		}
		if departmentID != nil {
			if _, err := q.ShareLockDepartment(ctx, *departmentID); errors.Is(err, pgx.ErrNoRows) {
				return &domain.FieldError{Field: "department_id", Reason: "unknown or archived department"}
			} else if err != nil {
				return err
			}
		}
		after, err = q.SetUserDepartment(ctx, store.SetUserDepartmentParams{ID: userID, DepartmentID: departmentID})
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "user.department_changed", entityType: "user", entityID: userID,
			before: map[string]any{"department_id": before.DepartmentID}, after: map[string]any{"department_id": after.DepartmentID},
		})
	})
	if err != nil {
		return store.User{}, store.Classify(err)
	}
	return after, nil
}
