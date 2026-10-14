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

type spendingDTO struct {
	SpentUSD  string    `json:"spent_usd" example:"12.345678"`
	CapUSD    *string   `json:"cap_usd,omitempty" doc:"The monthly limit that applies; absent when there is none" example:"50.00"`
	OwnCap    bool      `json:"own_cap" doc:"The limit was set for this person rather than taken from the company default"`
	Reached   bool      `json:"reached"`
	MonthFrom time.Time `json:"month_from" doc:"Start of the current month in the organisation's time zone"`
}

func optionalUSD(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	s := d.StringFixed(2)
	return &s
}

func toSpendingDTO(sp service.Spending) spendingDTO {
	return spendingDTO{
		SpentUSD: sp.Spent.StringFixed(6), CapUSD: optionalUSD(sp.Cap), OwnCap: sp.OwnCap,
		Reached: sp.Reached(), MonthFrom: sp.MonthFrom,
	}
}

type personSpendingDTO struct {
	UserID      uuid.UUID `json:"user_id" format:"uuid"`
	DisplayName string    `json:"display_name"`
	SpentUSD    string    `json:"spent_usd"`
	CapUSD      *string   `json:"cap_usd,omitempty" doc:"This person's own limit; absent means the company default applies"`
}

type spendingCapsOutput struct {
	Body struct {
		DefaultCapUSD *string             `json:"default_cap_usd,omitempty" doc:"Absent means no limit for people without their own"`
		MonthFrom     time.Time           `json:"month_from"`
		People        []personSpendingDTO `json:"people"`
	}
}

type capBody struct {
	CapUSD *string `json:"cap_usd,omitempty" pattern:"^[0-9]{1,5}(\\.[0-9]{1,2})?$" doc:"Dollars per calendar month; leave out to remove the limit (for a person: to use the company default)" example:"50"`
}

func (b capBody) limit() (*decimal.Decimal, error) {
	if b.CapUSD == nil {
		return nil, nil
	}
	d, err := decimal.NewFromString(*b.CapUSD)
	if err != nil {
		return nil, &domain.FieldError{Field: "cap_usd", Reason: "enter an amount in dollars"}
	}
	return &d, nil
}

type setDefaultCapInput struct {
	Body capBody
}

type setUserCapInput struct {
	ID   string `path:"id" format:"uuid"`
	Body capBody
}

func (h handlers) registerSpending(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-spending-caps", Method: http.MethodGet, Path: "/spending-caps",
		Summary: "Monthly Claude spending limits and this month's spend per person (admins)", Tags: []string{"team"},
	}, h.getSpendingCaps)
	huma.Register(api, huma.Operation{
		OperationID: "set-default-spending-cap", Method: http.MethodPut, Path: "/spending-caps/default",
		Summary: "Set the company-wide monthly limit per person (admins)", Tags: []string{"team"},
	}, h.setDefaultSpendingCap)
	huma.Register(api, huma.Operation{
		OperationID: "set-user-spending-cap", Method: http.MethodPut, Path: "/users/{id}/spending-cap",
		Summary: "Give a person their own monthly limit, or put them back on the default (admins)", Tags: []string{"team"},
	}, h.setUserSpendingCap)
}

func (h handlers) getSpendingCaps(ctx context.Context, _ *struct{}) (*spendingCapsOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	caps, err := h.svc.SpendingCaps(ctx, actor)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &spendingCapsOutput{}
	out.Body.DefaultCapUSD = optionalUSD(caps.DefaultCap)
	out.Body.MonthFrom = caps.MonthFrom
	out.Body.People = make([]personSpendingDTO, len(caps.People))
	for i, p := range caps.People {
		out.Body.People[i] = personSpendingDTO{
			UserID: p.User.ID, DisplayName: p.User.DisplayName, SpentUSD: p.Spent.StringFixed(6),
			CapUSD: optionalUSD(p.User.MonthlyAiCapUsd),
		}
	}
	return out, nil
}

func (h handlers) setDefaultSpendingCap(ctx context.Context, in *setDefaultCapInput) (*spendingCapsOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	limit, err := in.Body.limit()
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	if err := h.svc.SetDefaultSpendingCap(ctx, actor, limit); err != nil {
		return nil, toAPIError(ctx, err)
	}
	return h.getSpendingCaps(ctx, nil)
}

func (h handlers) setUserSpendingCap(ctx context.Context, in *setUserCapInput) (*spendingCapsOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	limit, err := in.Body.limit()
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	if _, err := h.svc.SetUserSpendingCap(ctx, actor, id, limit); err != nil {
		return nil, toAPIError(ctx, err)
	}
	return h.getSpendingCaps(ctx, nil)
}
