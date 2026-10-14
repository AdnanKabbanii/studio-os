package service_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/testdb"
)

func fieldOf(err error) string {
	var fe *domain.FieldError
	if errors.As(err, &fe) {
		return fe.Field
	}
	return ""
}

func TestNoDepartmentsAreSeeded(t *testing.T) {
	depts, err := service.New(testdb.New(t)).ListDepartments(context.Background())
	if err != nil || len(depts) != 0 {
		t.Errorf("a fresh database has no departments, got %v, %v", depts, err)
	}
}

func TestOnlyAdminsChangeDepartments(t *testing.T) {
	tm := newTeam(t)
	ctx := context.Background()
	for _, actor := range []domain.Actor{tm.leadA, tm.memberA} {
		_, err := tm.svc.CreateDepartment(ctx, actor, service.DepartmentInput{Name: "Finance"})
		if !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s create: %v", actor.Role, err)
		}
		if _, err := tm.svc.UpdateDepartment(ctx, actor, tm.design, service.DepartmentInput{Name: "Design"}); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s update: %v", actor.Role, err)
		}
		if err := tm.svc.SetDepartmentHeads(ctx, actor, tm.design, nil); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s heads: %v", actor.Role, err)
		}
		if err := tm.svc.ArchiveDepartment(ctx, actor, tm.design); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s archive: %v", actor.Role, err)
		}
		if _, err := tm.svc.SetUserDepartment(ctx, actor, actor.UserID, nil); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s move person: %v", actor.Role, err)
		}
	}
}

func TestDepartmentLifecycle(t *testing.T) {
	tm := newTeam(t)
	ctx := context.Background()
	unit := newUnit(t, tm.svc, tm.admin, "Studio", "Intake")
	nameAr := "المالية"

	d, err := tm.svc.CreateDepartment(ctx, tm.admin, service.DepartmentInput{Name: "  Finance ", NameAr: &nameAr, UnitID: &unit.ID})
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "Finance" || d.UnitID == nil || *d.UnitID != unit.ID {
		t.Errorf("created = %+v", d)
	}
	if _, err := tm.svc.CreateDepartment(ctx, tm.admin, service.DepartmentInput{Name: "finance"}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a second active department with the same name must conflict, got %v", err)
	}
	if _, err := tm.svc.CreateDepartment(ctx, tm.admin, service.DepartmentInput{Name: "   "}); fieldOf(err) != "name" {
		t.Errorf("a blank name must be rejected, got %v", err)
	}

	renamed, err := tm.svc.UpdateDepartment(ctx, tm.admin, d.ID, service.DepartmentInput{Name: "Finance & Admin"})
	if err != nil || renamed.Name != "Finance & Admin" || renamed.UnitID != nil || renamed.NameAr != nil {
		t.Fatalf("renamed = %+v, %v", renamed, err)
	}

	if _, err := tm.svc.SetUserDepartment(ctx, tm.admin, tm.memberA.UserID, &d.ID); err != nil {
		t.Fatal(err)
	}
	if err := tm.svc.ArchiveDepartment(ctx, tm.admin, d.ID); fieldOf(err) != "department" {
		t.Errorf("a department with people must not be archived, got %v", err)
	}
	if _, err := tm.svc.SetUserDepartment(ctx, tm.admin, tm.memberA.UserID, nil); err != nil {
		t.Fatal(err)
	}
	if err := tm.svc.ArchiveDepartment(ctx, tm.admin, d.ID); err != nil {
		t.Fatalf("archive an empty department: %v", err)
	}
	if err := tm.svc.ArchiveDepartment(ctx, tm.admin, d.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("archiving twice must be not found, got %v", err)
	}
	if _, err := tm.svc.SetUserDepartment(ctx, tm.admin, tm.memberA.UserID, &d.ID); fieldOf(err) != "department_id" {
		t.Errorf("nobody can join an archived department, got %v", err)
	}
	if _, err := tm.svc.CreateDepartment(ctx, tm.admin, service.DepartmentInput{Name: "Finance & Admin"}); err != nil {
		t.Errorf("an archived department's name can be reused: %v", err)
	}

	depts, err := tm.svc.ListDepartments(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range depts {
		if x.ID == d.ID {
			t.Error("archived departments must not be listed")
		}
	}

	var actions []string
	rows, err := tm.pool.Query(ctx, "SELECT action FROM audit_log WHERE entity_id IN ($1, $2) ORDER BY occurred_at, id", d.ID, tm.memberA.UserID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, a)
	}
	rows.Close()
	want := []string{"user.department_changed", "department.created", "department.updated", "user.department_changed", "user.department_changed", "department.archived"}
	slices.Sort(actions)
	slices.Sort(want)
	if !slices.Equal(actions, want) {
		t.Errorf("audit actions = %v, want %v", actions, want)
	}
}

func TestDepartmentHeads(t *testing.T) {
	tm := newTeam(t)
	ctx := context.Background()
	heads := func() []uuid.UUID {
		t.Helper()
		depts, err := tm.svc.ListDepartments(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range depts {
			if d.ID == tm.design {
				var ids []uuid.UUID
				for _, h := range d.Heads {
					ids = append(ids, h.UserID)
				}
				return ids
			}
		}
		t.Fatal("design department missing")
		return nil
	}

	if err := tm.svc.SetDepartmentHeads(ctx, tm.admin, tm.design, []uuid.UUID{tm.memberA.UserID}); fieldOf(err) != "heads" {
		t.Errorf("a member must not head a department, got %v", err)
	}
	if err := tm.svc.SetDepartmentHeads(ctx, tm.admin, tm.design, []uuid.UUID{uuid.New()}); fieldOf(err) != "heads" {
		t.Errorf("an unknown person must be rejected, got %v", err)
	}
	if got := heads(); !slices.Equal(got, []uuid.UUID{tm.leadA.UserID}) {
		t.Errorf("a rejected change must leave heads untouched: %v", got)
	}
	both := []uuid.UUID{tm.leadA.UserID, tm.admin.UserID, tm.leadA.UserID}
	if err := tm.svc.SetDepartmentHeads(ctx, tm.admin, tm.design, both); err != nil {
		t.Fatal(err)
	}
	if got := heads(); len(got) != 2 {
		t.Errorf("heads = %v, want the lead and the admin once each", got)
	}
	if err := tm.svc.SetDepartmentHeads(ctx, tm.admin, tm.design, nil); err != nil || len(heads()) != 0 {
		t.Errorf("an empty list removes every head: %v, %v", err, heads())
	}
}
