package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func names(phases []store.UnitPhase) []string {
	out := make([]string, len(phases))
	for i, p := range phases {
		out[i] = p.Name
	}
	return out
}

func TestUnitsAreAdminManagedWithOrderedPhases(t *testing.T) {
	svc, admin, _ := setup(t)
	ctx := context.Background()
	member := domain.Actor{UserID: uuid.New(), Role: domain.RoleMember}
	lead := domain.Actor{UserID: uuid.New(), Role: domain.RoleLead}

	for _, who := range []domain.Actor{member, lead} {
		_, err := svc.CreateUnit(ctx, who, service.UnitInput{Name: "Studio", Phases: []service.PhaseInput{{Name: "Intake"}}})
		if !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s creating a unit should be forbidden, got %v", who.Role, err)
		}
	}

	nameAr := " ستوديو "
	u, err := svc.CreateUnit(ctx, admin, service.UnitInput{
		Name: " Studio ", NameAr: &nameAr,
		Phases: []service.PhaseInput{{Name: "Intake"}, {Name: "Production"}, {Name: "Delivery"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if u.Name != "Studio" || u.NameAr == nil || *u.NameAr != "ستوديو" || strings.Join(names(u.Phases), ",") != "Intake,Production,Delivery" {
		t.Fatalf("unit not saved as entered: %+v", u)
	}
	for i, p := range u.Phases {
		if p.Position != int64(i+1) {
			t.Errorf("phase %s at position %d, want %d", p.Name, p.Position, i+1)
		}
	}

	invalid := map[string]service.UnitInput{
		"no phases":          {Name: "Other"},
		"blank name":         {Name: " ", Phases: []service.PhaseInput{{Name: "A"}}},
		"blank phase":        {Name: "Other", Phases: []service.PhaseInput{{Name: " "}}},
		"repeated phase":     {Name: "Other", Phases: []service.PhaseInput{{Name: "Intake"}, {Name: "intake"}}},
		"unknown phase id":   {Name: "Other", Phases: []service.PhaseInput{{ID: &member.UserID, Name: "A"}}},
		"too many phases":    {Name: "Other", Phases: make([]service.PhaseInput, 31)},
		"existing id in new": {Name: "Other", Phases: []service.PhaseInput{{ID: &u.Phases[0].ID, Name: "A"}}},
	}
	for i := range invalid["too many phases"].Phases {
		invalid["too many phases"].Phases[i].Name = strings.Repeat("p", i+1)
	}
	for name, in := range invalid {
		if _, err := svc.CreateUnit(ctx, admin, in); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: should be invalid, got %v", name, err)
		}
	}
	if _, err := svc.CreateUnit(ctx, admin, service.UnitInput{Name: "STUDIO", Phases: []service.PhaseInput{{Name: "A"}}}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("unit names are unique ignoring case, got %v", err)
	}

	listed, err := svc.ListUnits(ctx)
	if err != nil || len(listed) != 1 || len(listed[0].Phases) != 3 {
		t.Fatalf("listed = %+v, %v", listed, err)
	}
}

func TestEditingPhasesRenamesReordersAddsAndProtectsUsedOnes(t *testing.T) {
	svc, admin, q := setup(t)
	ctx := context.Background()
	u := newUnit(t, svc, admin, "Studio", "Intake", "Production", "Delivery")
	intake, production, delivery := u.Phases[0], u.Phases[1], u.Phases[2]

	if _, err := svc.CreateProject(ctx, admin, service.NewProject{UnitID: u.ID, Title: "Film"}); err != nil {
		t.Fatal(err)
	}

	got, err := svc.UpdateUnit(ctx, admin, u.ID, service.UnitInput{Name: "Studio", Phases: []service.PhaseInput{
		{ID: &production.ID, Name: "Delivery"},
		{ID: &intake.ID, Name: "Brief"},
		{Name: "Review"},
		{ID: &delivery.ID, Name: "Production"},
	}})
	if err != nil {
		t.Fatalf("renaming, swapping names, reordering and adding must work in one save: %v", err)
	}
	if strings.Join(names(got.Phases), ",") != "Delivery,Brief,Review,Production" {
		t.Errorf("phases = %v", names(got.Phases))
	}
	if got.Phases[0].ID != production.ID || got.Phases[1].ID != intake.ID {
		t.Error("renamed phases keep their identity, so projects stay in them")
	}

	_, err = svc.UpdateUnit(ctx, admin, u.ID, service.UnitInput{Name: "Studio", Phases: []service.PhaseInput{
		{ID: &production.ID, Name: "Delivery"}, {ID: &delivery.ID, Name: "Production"},
	}})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("removing the phase a project is in should be refused, got %v", err)
	}
	after, err := svc.GetUnit(ctx, u.ID)
	if err != nil || len(after.Phases) != 4 {
		t.Errorf("a refused save changes nothing: %+v, %v", after, err)
	}

	got, err = svc.UpdateUnit(ctx, admin, u.ID, service.UnitInput{Name: "Studio", Phases: []service.PhaseInput{
		{ID: &intake.ID, Name: "Brief"}, {ID: &production.ID, Name: "Delivery"}, {ID: &delivery.ID, Name: "Production"},
	}})
	if err != nil || len(got.Phases) != 3 {
		t.Fatalf("an unused phase can be removed: %+v, %v", got, err)
	}
	entries, err := q.ListAuditForEntity(ctx, store.ListAuditForEntityParams{EntityType: "unit", EntityID: u.ID})
	if err != nil || len(entries) != 3 {
		t.Errorf("expected unit.created and two unit.updated entries (a refused save writes none), got %d: %v", len(entries), err)
	}
}

func TestArchivingAUnitNeedsNoOpenProjects(t *testing.T) {
	svc, admin, _ := setup(t)
	ctx := context.Background()
	u := newUnit(t, svc, admin, "Studio", "Intake")
	if _, err := svc.CreateProject(ctx, admin, service.NewProject{UnitID: u.ID, Title: "Film"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ArchiveUnit(ctx, admin, u.ID); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("a unit with an open project can't be archived, got %v", err)
	}
	if err := svc.ArchiveUnit(ctx, domain.Actor{UserID: admin.UserID, Role: domain.RoleLead}, u.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("only admins archive units, got %v", err)
	}
}

func TestProjectsListFilterByUnit(t *testing.T) {
	pool := testdb.New(t)
	svc := service.New(pool)
	ctx := context.Background()
	admin, err := svc.EnsureDevUser(ctx, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	a := newUnit(t, svc, admin, "A", "Intake")
	b := newUnit(t, svc, admin, "B", "Intake")
	for _, u := range []service.Unit{a, a, b} {
		if _, err := svc.CreateProject(ctx, admin, service.NewProject{UnitID: u.ID, Title: "Project"}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := svc.ListProjects(ctx, service.ProjectFilter{UnitID: &a.ID, Limit: 50})
	if err != nil || len(list) != 2 {
		t.Errorf("unit A has two projects, got %d, %v", len(list), err)
	}
	all, err := svc.ListProjects(ctx, service.ProjectFilter{Limit: 50})
	if err != nil || len(all) != 3 {
		t.Errorf("all = %d, %v", len(all), err)
	}
}
