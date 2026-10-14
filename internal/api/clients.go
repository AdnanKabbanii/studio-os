package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
)

type clientDTO struct {
	ID        uuid.UUID `json:"id" format:"uuid"`
	Name      string    `json:"name"`
	NameAr    *string   `json:"name_ar,omitempty"`
	Industry  *string   `json:"industry,omitempty"`
	Website   *string   `json:"website,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toClientDTO(c store.Client) clientDTO {
	return clientDTO{
		ID:        c.ID,
		Name:      c.Name,
		NameAr:    c.NameAr,
		Industry:  c.Industry,
		Website:   c.Website,
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	}
}

type createClientInput struct {
	Body struct {
		Name     string  `json:"name" minLength:"1" maxLength:"200"`
		NameAr   *string `json:"name_ar,omitempty" maxLength:"200"`
		Industry *string `json:"industry,omitempty" maxLength:"120"`
		Website  *string `json:"website,omitempty" maxLength:"300" format:"uri"`
	}
}

type clientOutput struct {
	Body clientDTO
}

type listClientsInput struct {
	Limit int32 `query:"limit" minimum:"1" maximum:"500" default:"100"`
}

type clientListOutput struct {
	Body struct {
		Items []clientDTO `json:"items"`
	}
}

func (h handlers) registerClients(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "create-client",
		Method:        http.MethodPost,
		Path:          "/clients",
		Summary:       "Create a client company",
		Tags:          []string{"clients"},
		DefaultStatus: http.StatusCreated,
	}, h.createClient)
	huma.Register(api, huma.Operation{
		OperationID: "list-clients",
		Method:      http.MethodGet,
		Path:        "/clients",
		Summary:     "List active clients by name",
		Tags:        []string{"clients"},
	}, h.listClients)
}

func (h handlers) createClient(ctx context.Context, in *createClientInput) (*clientOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.svc.CreateClient(ctx, actor, service.NewClient{
		Name:     in.Body.Name,
		NameAr:   in.Body.NameAr,
		Industry: in.Body.Industry,
		Website:  in.Body.Website,
	})
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &clientOutput{Body: toClientDTO(c)}, nil
}

func (h handlers) listClients(ctx context.Context, in *listClientsInput) (*clientListOutput, error) {
	clients, err := h.svc.ListClients(ctx, in.Limit)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &clientListOutput{}
	out.Body.Items = make([]clientDTO, len(clients))
	for i, c := range clients {
		out.Body.Items[i] = toClientDTO(c)
	}
	return out, nil
}
