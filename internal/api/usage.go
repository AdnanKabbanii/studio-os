package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
)

type usageScopeValue service.UsageScopeKind

func (usageScopeValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(service.AllUsageScopeKinds())
}

type usageInput struct {
	From string `query:"from" format:"date" doc:"First day (organisation time zone), YYYY-MM-DD. Defaults to the first day of this month."`
	To   string `query:"to" format:"date" doc:"Last day, included. Defaults to the last day of this month."`
}

type usageTotalsDTO struct {
	Calls                int64  `json:"calls"`
	Failed               int64  `json:"failed"`
	Refused              int64  `json:"refused"`
	InputTokens          int64  `json:"input_tokens" doc:"Uncached input tokens"`
	OutputTokens         int64  `json:"output_tokens" doc:"Includes thinking tokens"`
	ThinkingTokens       int64  `json:"thinking_tokens"`
	CacheWriteTokens     int64  `json:"cache_write_tokens"`
	CacheReadTokens      int64  `json:"cache_read_tokens"`
	CostUSD              string `json:"cost_usd" example:"12.345678"`
	AutomatedCalls       int64  `json:"automated_calls" doc:"Calls not made by a signed-in person"`
	AutomatedCostUSD     string `json:"automated_cost_usd"`
	ActiveUsers          int64  `json:"active_users" doc:"People who used the platform in the range"`
	CostPerActiveUserUSD string `json:"cost_per_active_user_usd" doc:"Cost of people's own calls divided by active people"`
	ProjectedCostUSD     string `json:"projected_cost_usd" doc:"Spend so far extended in a straight line to the end of the range"`
}

type usageUserDTO struct {
	UserID           uuid.UUID  `json:"user_id" format:"uuid"`
	DisplayName      string     `json:"display_name"`
	Role             roleValue  `json:"role"`
	UnitID           *uuid.UUID `json:"unit_id,omitempty" format:"uuid"`
	DepartmentName   *string    `json:"department_name,omitempty"`
	DepartmentNameAr *string    `json:"department_name_ar,omitempty"`
	Calls            int64      `json:"calls"`
	Failed           int64      `json:"failed"`
	InputTokens      int64      `json:"input_tokens" doc:"All input, cached or not"`
	OutputTokens     int64      `json:"output_tokens"`
	CostUSD          string     `json:"cost_usd"`
	ActiveDays       int64      `json:"active_days"`
	LastCallAt       *time.Time `json:"last_call_at,omitempty"`
	LastSeenAt       *time.Time `json:"last_seen_at,omitempty"`
}

type usageRouteDTO struct {
	Route           string `json:"route"`
	Model           string `json:"model"`
	Calls           int64  `json:"calls"`
	Failed          int64  `json:"failed"`
	InputTokens     int64  `json:"input_tokens"`
	OutputTokens    int64  `json:"output_tokens"`
	CacheReadTokens int64  `json:"cache_read_tokens"`
	CostUSD         string `json:"cost_usd"`
	MedianLatencyMs int64  `json:"median_latency_ms"`
}

type usageDayDTO struct {
	Day     string `json:"day" format:"date"`
	Calls   int64  `json:"calls"`
	CostUSD string `json:"cost_usd"`
}

type usageDepartmentDTO struct {
	DepartmentID *uuid.UUID `json:"department_id,omitempty" format:"uuid" doc:"Empty for calls by people without a department, and automated calls"`
	Name         *string    `json:"name,omitempty"`
	NameAr       *string    `json:"name_ar,omitempty"`
	Calls        int64      `json:"calls"`
	CostUSD      string     `json:"cost_usd"`
}

type usageScopeDepartmentDTO struct {
	ID     uuid.UUID `json:"id" format:"uuid"`
	Name   string    `json:"name"`
	NameAr *string   `json:"name_ar,omitempty"`
}

type usageUnitDTO struct {
	UnitID  *uuid.UUID `json:"unit_id,omitempty" format:"uuid" doc:"Empty for calls not tied to a unit"`
	Name    *string    `json:"name,omitempty"`
	NameAr  *string    `json:"name_ar,omitempty"`
	Calls   int64      `json:"calls"`
	CostUSD string     `json:"cost_usd"`
}

type usageOutput struct {
	Body struct {
		Scope        usageScopeValue           `json:"scope"`
		Departments  []usageScopeDepartmentDTO `json:"departments" doc:"For a lead: the departments they head"`
		From         string                    `json:"from" format:"date"`
		To           string                    `json:"to" format:"date"`
		Totals       usageTotalsDTO            `json:"totals"`
		ByUser       []usageUserDTO            `json:"by_user"`
		ByRoute      []usageRouteDTO           `json:"by_route"`
		ByDay        []usageDayDTO             `json:"by_day"`
		ByDepartment []usageDepartmentDTO      `json:"by_department"`
		ByUnit       []usageUnitDTO            `json:"by_unit"`
	}
}

func (h handlers) registerUsage(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-usage",
		Method:      http.MethodGet,
		Path:        "/usage",
		Summary:     "Claude usage and cost: admins see everyone, leads the departments they head, members themselves",
		Tags:        []string{"usage"},
	}, h.getUsage)
}

func (h handlers) getUsage(ctx context.Context, in *usageInput) (*usageOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := h.svc.Settings(ctx)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	now := time.Now().In(settings.Location())
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, -1)
	if in.From != "" {
		if from, err = time.Parse(dateLayout, in.From); err != nil {
			return nil, toAPIError(ctx, &domain.FieldError{Field: "from", Reason: "expected YYYY-MM-DD"})
		}
	}
	if in.To != "" {
		if to, err = time.Parse(dateLayout, in.To); err != nil {
			return nil, toAPIError(ctx, &domain.FieldError{Field: "to", Reason: "expected YYYY-MM-DD"})
		}
	}
	scope, err := h.svc.UsageScopeFor(ctx, actor)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	r, err := h.svc.Usage(ctx, scope, from, to)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return toUsageOutput(r), nil
}

func usd(d decimal.Decimal) string {
	return d.StringFixed(6)
}

func toUsageOutput(r service.UsageReport) *usageOutput {
	out := &usageOutput{}
	b := &out.Body
	b.Scope = usageScopeValue(r.Scope.Kind)
	b.Departments = make([]usageScopeDepartmentDTO, len(r.Scope.Departments))
	for i, d := range r.Scope.Departments {
		b.Departments[i] = usageScopeDepartmentDTO{ID: d.ID, Name: d.Name, NameAr: d.NameAr}
	}
	b.From, b.To = r.From.Format(dateLayout), r.To.Format(dateLayout)
	t := r.Totals
	b.Totals = usageTotalsDTO{
		Calls: t.Calls, Failed: t.Failed, Refused: t.Refused,
		InputTokens: t.InputTokens, OutputTokens: t.OutputTokens, ThinkingTokens: t.ThinkingTokens,
		CacheWriteTokens: t.CacheWriteTokens, CacheReadTokens: t.CacheReadTokens,
		CostUSD: usd(t.CostUsd), AutomatedCalls: t.AutomatedCalls, AutomatedCostUSD: usd(t.AutomatedCostUsd),
		ActiveUsers: r.ActiveUsers, CostPerActiveUserUSD: usd(r.CostPerActiveUserUSD), ProjectedCostUSD: usd(r.ProjectedCostUSD),
	}
	b.ByUser = make([]usageUserDTO, len(r.ByUser))
	for i, u := range r.ByUser {
		b.ByUser[i] = usageUserDTO{
			UserID: u.UserID, DisplayName: u.DisplayName, Role: roleValue(u.Role), UnitID: u.UnitID,
			DepartmentName: u.DepartmentName, DepartmentNameAr: u.DepartmentNameAr,
			Calls: u.Calls, Failed: u.Failed, InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
			CostUSD: usd(u.CostUsd), ActiveDays: u.ActiveDays, LastCallAt: u.LastCallAt, LastSeenAt: u.LastSeenAt,
		}
	}
	b.ByRoute = make([]usageRouteDTO, len(r.ByRoute))
	for i, x := range r.ByRoute {
		b.ByRoute[i] = usageRouteDTO{
			Route: x.Route, Model: x.Model, Calls: x.Calls, Failed: x.Failed, InputTokens: x.InputTokens,
			OutputTokens: x.OutputTokens, CacheReadTokens: x.CacheReadTokens, CostUSD: usd(x.CostUsd),
			MedianLatencyMs: x.MedianLatencyMs,
		}
	}
	b.ByDay = make([]usageDayDTO, len(r.ByDay))
	for i, d := range r.ByDay {
		b.ByDay[i] = usageDayDTO{Day: d.Day.Format(dateLayout), Calls: d.Calls, CostUSD: usd(d.CostUsd)}
	}
	b.ByDepartment = make([]usageDepartmentDTO, len(r.ByDepartment))
	for i, d := range r.ByDepartment {
		b.ByDepartment[i] = usageDepartmentDTO{
			DepartmentID: d.DepartmentID, Name: d.DepartmentName, NameAr: d.DepartmentNameAr,
			Calls: d.Calls, CostUSD: usd(d.CostUsd),
		}
	}
	b.ByUnit = make([]usageUnitDTO, len(r.ByUnit))
	for i, e := range r.ByUnit {
		b.ByUnit[i] = usageUnitDTO{UnitID: e.UnitID, Name: e.UnitName, NameAr: e.UnitNameAr, Calls: e.Calls, CostUSD: usd(e.CostUsd)}
	}
	return out
}
