package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func setup(t *testing.T) (*service.Service, domain.Actor, *store.Queries) {
	t.Helper()
	pool := testdb.New(t)
	svc := service.New(pool)
	actor, err := svc.EnsureDevUser(context.Background(), "producer@example.test")
	if err != nil {
		t.Fatal(err)
	}
	return svc, actor, store.New(pool)
}

// newUnit creates a business unit with the given phases through the service, as an admin would.
func newUnit(t *testing.T, svc *service.Service, admin domain.Actor, name string, phases ...string) service.Unit {
	t.Helper()
	in := service.UnitInput{Name: name}
	for _, p := range phases {
		in.Phases = append(in.Phases, service.PhaseInput{Name: p})
	}
	u, err := svc.CreateUnit(context.Background(), admin, in)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestCreateProjectAssignsSequentialCodesAndAudits(t *testing.T) {
	svc, actor, q := setup(t)
	unit := newUnit(t, svc, actor, "Studio", "Intake", "Delivery")
	ctx := reqctx.WithRequestID(context.Background(), "req-12345678")

	var codes []domain.ProjectCode
	for i := range 3 {
		p, err := svc.CreateProject(ctx, actor, service.NewProject{
			UnitID: unit.ID,
			Title:  fmt.Sprintf("Booth %d", i+1),
		})
		if err != nil {
			t.Fatal(err)
		}
		if p.PhaseID != unit.Phases[0].ID || p.UnitID != unit.ID {
			t.Errorf("a new project starts in its unit's first phase: %+v", p)
		}
		codes = append(codes, p.Code)

		entries, err := q.ListAuditForEntity(ctx, store.ListAuditForEntityParams{EntityType: "project", EntityID: p.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Action != "project.created" {
			t.Fatalf("expected one project.created audit entry, got %+v", entries)
		}
		e := entries[0]
		if e.ActorID == nil || *e.ActorID != actor.UserID || e.RequestID == nil || *e.RequestID != "req-12345678" {
			t.Errorf("audit entry missing actor or request id: %+v", e)
		}
		var after store.Project
		if err := json.Unmarshal(e.After, &after); err != nil || after.Code != p.Code {
			t.Errorf("audit snapshot does not match project: %v", err)
		}
	}
	year := domain.ProjectYear(time.Now(), time.UTC)
	for i, c := range codes {
		want, _ := domain.NewProjectCode("PRJ", year, int64(i+1))
		if c != want {
			t.Errorf("code %d = %s, want %s", i, c, want)
		}
	}
}

func TestCreateProjectCodesStayUniqueUnderConcurrency(t *testing.T) {
	svc, actor, _ := setup(t)
	unit := newUnit(t, svc, actor, "Studio", "Intake")
	const n = 20
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		codes []string
	)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := svc.CreateProject(context.Background(), actor, service.NewProject{
				UnitID: unit.ID,
				Title:  fmt.Sprintf("Shoot %d", i),
			})
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			codes = append(codes, string(p.Code))
			mu.Unlock()
		}()
	}
	wg.Wait()
	slices.Sort(codes)
	unique := slices.Compact(slices.Clone(codes))
	if len(unique) != n {
		t.Fatalf("expected %d unique codes, got %v", n, codes)
	}
	year := domain.ProjectYear(time.Now(), time.UTC)
	last, _ := domain.NewProjectCode("PRJ", year, n)
	if slices.Max(unique) != string(last) {
		t.Errorf("codes should be gapless up to %s, got %v", last, codes)
	}
}

func TestFailedCreateDoesNotConsumeACode(t *testing.T) {
	svc, actor, _ := setup(t)
	ctx := context.Background()
	unit := newUnit(t, svc, actor, "Studio", "Intake")
	missing := uuid.New()
	_, err := svc.CreateProject(ctx, actor, service.NewProject{
		UnitID:  unit.ID,
		Title:   "Booth with unknown owner",
		OwnerID: &missing,
	})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown owner should be invalid, got %v", err)
	}
	p, err := svc.CreateProject(ctx, actor, service.NewProject{UnitID: unit.ID, Title: "Booth"})
	if err != nil {
		t.Fatal(err)
	}
	want, _ := domain.NewProjectCode("PRJ", domain.ProjectYear(time.Now(), time.UTC), 1)
	if p.Code != want {
		t.Errorf("rolled-back create consumed a code: got %s, want %s", p.Code, want)
	}
}

func TestCreateProjectValidatesInput(t *testing.T) {
	svc, actor, _ := setup(t)
	ctx := context.Background()
	unit := newUnit(t, svc, actor, "Studio", "Intake")
	archived := newUnit(t, svc, actor, "Closed", "Intake")
	if err := svc.ArchiveUnit(ctx, actor, archived.ID); err != nil {
		t.Fatal(err)
	}
	for _, in := range []service.NewProject{
		{UnitID: unit.ID, Title: "   "},
		{UnitID: uuid.New(), Title: "Booth"},
		{UnitID: archived.ID, Title: "Booth"},
	} {
		if _, err := svc.CreateProject(ctx, actor, in); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("CreateProject(%+v) should be invalid, got %v", in, err)
		}
	}
}

func TestProjectCodesFollowTheOrganisationSettings(t *testing.T) {
	svc, actor, _ := setup(t)
	ctx := context.Background()
	unit := newUnit(t, svc, actor, "Studio", "Intake")
	first, err := svc.CreateProject(ctx, actor, service.NewProject{UnitID: unit.ID, Title: "One"})
	if err != nil || !strings.HasPrefix(string(first.Code), "PRJ-") {
		t.Fatalf("the default prefix is PRJ: %v %v", first.Code, err)
	}
	if _, err := svc.UpdateSettings(ctx, actor, service.SettingsInput{ProjectCodePrefix: "acme", Timezone: "UTC", WorkingDays: []int64{1}}); err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateProject(ctx, actor, service.NewProject{UnitID: unit.ID, Title: "Two"})
	if err != nil {
		t.Fatal(err)
	}
	want, _ := domain.NewProjectCode("ACME", domain.ProjectYear(time.Now(), time.UTC), 2)
	if second.Code != want {
		t.Errorf("the counter continues under the new prefix: got %s, want %s", second.Code, want)
	}
}

func TestClientNamesAreUniqueIgnoringCase(t *testing.T) {
	svc, actor, _ := setup(t)
	ctx := context.Background()
	if _, err := svc.CreateClient(ctx, actor, service.NewClient{Name: "Northwind Trading"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateClient(ctx, actor, service.NewClient{Name: "northwind trading"}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("duplicate client name should conflict, got %v", err)
	}
}
