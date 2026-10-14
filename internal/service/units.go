package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
)

const maxUnitPhases = 30

type PhaseInput struct {
	// ID names an existing phase to keep and rename; empty adds a new one.
	ID     *uuid.UUID
	Name   string
	NameAr *string
}

type UnitInput struct {
	Name   string
	NameAr *string
	// Phases are the unit's project phases in order. The list replaces the current one.
	Phases []PhaseInput
}

type Unit struct {
	store.Unit
	Phases []store.UnitPhase
}

type cleanPhase struct {
	id     *uuid.UUID
	name   string
	nameAr *string
}

func cleanUnit(in UnitInput) (string, *string, []cleanPhase, error) {
	name, err := domain.CleanText("name", in.Name, 120)
	if err != nil {
		return "", nil, nil, err
	}
	nameAr, err := domain.CleanOptionalText("name_ar", in.NameAr, 120)
	if err != nil {
		return "", nil, nil, err
	}
	if len(in.Phases) == 0 {
		return "", nil, nil, &domain.FieldError{Field: "phases", Reason: "add at least one phase"}
	}
	if len(in.Phases) > maxUnitPhases {
		return "", nil, nil, &domain.FieldError{Field: "phases", Reason: fmt.Sprintf("use at most %d phases", maxUnitPhases)}
	}
	phases := make([]cleanPhase, len(in.Phases))
	seenNames := map[string]bool{}
	seenIDs := map[uuid.UUID]bool{}
	for i, p := range in.Phases {
		pn, err := domain.CleanText("phases", p.Name, 120)
		if err != nil {
			return "", nil, nil, err
		}
		pa, err := domain.CleanOptionalText("phases", p.NameAr, 120)
		if err != nil {
			return "", nil, nil, err
		}
		key := strings.ToLower(pn)
		if seenNames[key] {
			return "", nil, nil, &domain.FieldError{Field: "phases", Reason: fmt.Sprintf("%q is used twice", pn)}
		}
		seenNames[key] = true
		if p.ID != nil {
			if seenIDs[*p.ID] {
				return "", nil, nil, &domain.FieldError{Field: "phases", Reason: "a phase is listed twice"}
			}
			seenIDs[*p.ID] = true
		}
		phases[i] = cleanPhase{id: p.ID, name: pn, nameAr: pa}
	}
	return name, nameAr, phases, nil
}

func (s *Service) ListUnits(ctx context.Context) ([]Unit, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	units, err := q.ListUnits(ctx)
	if err != nil {
		return nil, store.Classify(err)
	}
	return withPhases(ctx, q, units)
}

func withPhases(ctx context.Context, q *store.Queries, units []store.Unit) ([]Unit, error) {
	ids := make([]uuid.UUID, len(units))
	for i, u := range units {
		ids[i] = u.ID
	}
	phases, err := q.ListUnitPhases(ctx, ids)
	if err != nil {
		return nil, store.Classify(err)
	}
	byUnit := map[uuid.UUID][]store.UnitPhase{}
	for _, p := range phases {
		byUnit[p.UnitID] = append(byUnit[p.UnitID], p)
	}
	out := make([]Unit, len(units))
	for i, u := range units {
		out[i] = Unit{Unit: u, Phases: byUnit[u.ID]}
		if out[i].Phases == nil {
			out[i].Phases = []store.UnitPhase{}
		}
	}
	return out, nil
}

func (s *Service) GetUnit(ctx context.Context, id uuid.UUID) (Unit, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return Unit{}, err
	}
	defer release()
	u, err := q.GetUnit(ctx, id)
	if err != nil {
		return Unit{}, store.Classify(err)
	}
	out, err := withPhases(ctx, q, []store.Unit{u})
	if err != nil {
		return Unit{}, err
	}
	return out[0], nil
}

func (s *Service) CreateUnit(ctx context.Context, actor domain.Actor, in UnitInput) (Unit, error) {
	if err := requireAdmin(actor); err != nil {
		return Unit{}, err
	}
	name, nameAr, phases, err := cleanUnit(in)
	if err != nil {
		return Unit{}, err
	}
	for _, p := range phases {
		if p.id != nil {
			return Unit{}, &domain.FieldError{Field: "phases", Reason: "a new unit has no existing phases"}
		}
	}
	var id uuid.UUID
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		u, err := q.CreateUnit(ctx, store.CreateUnitParams{Name: name, NameAr: nameAr})
		if err != nil {
			return err
		}
		id = u.ID
		saved, err := savePhases(ctx, q, u.ID, nil, phases)
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "unit.created", entityType: "unit", entityID: u.ID, after: map[string]any{"unit": u, "phases": saved},
		})
	})
	if err != nil {
		return Unit{}, store.Classify(err)
	}
	return s.GetUnit(ctx, id)
}

func (s *Service) UpdateUnit(ctx context.Context, actor domain.Actor, id uuid.UUID, in UnitInput) (Unit, error) {
	if err := requireAdmin(actor); err != nil {
		return Unit{}, err
	}
	name, nameAr, phases, err := cleanUnit(in)
	if err != nil {
		return Unit{}, err
	}
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		before, err := q.LockUnit(ctx, id)
		if err != nil {
			return err
		}
		current, err := q.ListUnitPhases(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		after, err := q.UpdateUnit(ctx, store.UpdateUnitParams{ID: id, Name: name, NameAr: nameAr})
		if err != nil {
			return err
		}
		saved, err := savePhases(ctx, q, id, current, phases)
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "unit.updated", entityType: "unit", entityID: id,
			before: map[string]any{"unit": before, "phases": current}, after: map[string]any{"unit": after, "phases": saved},
		})
	})
	if err != nil {
		return Unit{}, store.Classify(err)
	}
	return s.GetUnit(ctx, id)
}

// savePhases makes the unit's phases match the list, in order. A phase that projects use can be renamed
// and moved but not removed.
func savePhases(ctx context.Context, q *store.Queries, unitID uuid.UUID, current []store.UnitPhase, want []cleanPhase) ([]store.UnitPhase, error) {
	known := map[uuid.UUID]bool{}
	for _, p := range current {
		known[p.ID] = true
	}
	kept := map[uuid.UUID]bool{}
	for _, p := range want {
		if p.id == nil {
			continue
		}
		if !known[*p.id] {
			return nil, &domain.FieldError{Field: "phases", Reason: "unknown phase"}
		}
		kept[*p.id] = true
	}
	for _, p := range current {
		if kept[p.ID] {
			continue
		}
		used, err := q.CountPhaseProjects(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if used > 0 {
			return nil, &domain.FieldError{Field: "phases", Reason: fmt.Sprintf("%q has projects, so it can't be removed; rename it instead", p.Name)}
		}
		if err := q.DeleteUnitPhase(ctx, store.DeleteUnitPhaseParams{ID: p.ID, UnitID: unitID}); err != nil {
			return nil, err
		}
	}
	if err := q.ClearUnitPhaseNames(ctx, unitID); err != nil {
		return nil, err
	}
	saved := make([]store.UnitPhase, 0, len(want))
	for i, p := range want {
		position := int64(i + 1)
		var row store.UnitPhase
		var err error
		if p.id != nil {
			row, err = q.UpdateUnitPhase(ctx, store.UpdateUnitPhaseParams{ID: *p.id, UnitID: unitID, Position: position, Name: p.name, NameAr: p.nameAr})
		} else {
			row, err = q.InsertUnitPhase(ctx, store.InsertUnitPhaseParams{UnitID: unitID, Position: position, Name: p.name, NameAr: p.nameAr})
		}
		if err != nil {
			return nil, err
		}
		saved = append(saved, row)
	}
	return saved, nil
}

// ArchiveUnit hides a unit from the pickers. Its projects keep it, but none may still be open.
func (s *Service) ArchiveUnit(ctx context.Context, actor domain.Actor, id uuid.UUID) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	err := store.InTx(ctx, s.pool, func(q *store.Queries) error {
		before, err := q.LockUnit(ctx, id)
		if err != nil {
			return err
		}
		open, err := q.CountUnitOpenProjects(ctx, id)
		if err != nil {
			return err
		}
		if open > 0 {
			return &domain.FieldError{Field: "unit", Reason: "finish or cancel its open projects first"}
		}
		after, err := q.ArchiveUnit(ctx, id)
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{action: "unit.archived", entityType: "unit", entityID: id, before: before, after: after})
	})
	return store.Classify(err)
}
