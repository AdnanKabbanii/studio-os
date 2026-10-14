package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"studioos/platform/internal/database"
	"studioos/platform/internal/domain"
)

const seedDomain = "@loadtest.local"

func userEmail(i int) string { return fmt.Sprintf("load-%04d%s", i, seedDomain) }

// seed fills a separate database with a few years of a busy organisation: people, clients, projects, chats with
// long histories, and Claude calls, all with COPY so it takes seconds. Every value is deterministic.
func seed(ctx context.Context, args []string, logger *slog.Logger) error {
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	url := fs.String("db", "", "database to fill (a dedicated load-test database, never the real one)")
	users := fs.Int("users", 300, "people")
	projects := fs.Int("projects", 2000, "projects")
	chats := fs.Int("chats", 40, "chats per person")
	messages := fs.Int("messages", 24, "messages per chat")
	calls := fs.Int("calls", 400_000, "Claude calls, spread over the last 180 days")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *url == "" || !strings.Contains(*url, "load") {
		return fmt.Errorf("seed only a load-test database: pass -db with a database name containing \"load\"")
	}
	if err := database.Migrate(ctx, *url, logger); err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, *url)
	if err != nil {
		return err
	}
	defer pool.Close()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE email LIKE '%'||$1", seedDomain).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("the database already holds load-test data; drop it and run again")
	}
	now := time.Now().UTC()
	copyRows := func(table string, cols []string, data [][]any) error {
		start := time.Now()
		_, err := pool.CopyFrom(ctx, pgx.Identifier{table}, cols, pgx.CopyFromRows(data))
		if err != nil {
			return fmt.Errorf("copy %s: %w", table, err)
		}
		logger.Info("seeded", "table", table, "rows", len(data), "took", time.Since(start).Round(time.Millisecond).String())
		return nil
	}

	var data [][]any
	departments := make([]uuid.UUID, 6)
	for i := range departments {
		departments[i] = uuid.Must(uuid.NewV7())
		data = append(data, []any{departments[i], fmt.Sprintf("Load department %d", i+1)})
	}
	if err := copyRows("departments", []string{"id", "name"}, data); err != nil {
		return err
	}

	userIDs := make([]uuid.UUID, *users)
	data = nil
	for i := range userIDs {
		userIDs[i] = uuid.Must(uuid.NewV7())
		role := domain.RoleMember
		switch {
		case i == 0:
			role = domain.RoleAdmin
		case i%25 == 0:
			role = domain.RoleLead
		}
		dept := departments[i%len(departments)]
		data = append(data, []any{userIDs[i], userEmail(i), fmt.Sprintf("Load User %04d", i), string(role), dept})
	}
	if err := copyRows("users", []string{"id", "email", "display_name", "role", "department_id"}, data); err != nil {
		return err
	}

	clientIDs := make([]uuid.UUID, 200)
	data = nil
	for i := range clientIDs {
		clientIDs[i] = uuid.Must(uuid.NewV7())
		data = append(data, []any{clientIDs[i], fmt.Sprintf("Load Client %03d", i), "Events"})
	}
	if err := copyRows("clients", []string{"id", "name", "industry"}, data); err != nil {
		return err
	}

	unitIDs := make([]uuid.UUID, 3)
	firstPhase := make([]uuid.UUID, len(unitIDs))
	data = nil
	var phaseData [][]any
	for i := range unitIDs {
		unitIDs[i] = uuid.Must(uuid.NewV7())
		data = append(data, []any{unitIDs[i], fmt.Sprintf("Load unit %d", i+1)})
		for p := range 4 {
			id := uuid.Must(uuid.NewV7())
			if p == 0 {
				firstPhase[i] = id
			}
			phaseData = append(phaseData, []any{id, unitIDs[i], int64(p + 1), fmt.Sprintf("Phase %d", p+1)})
		}
	}
	if err := copyRows("units", []string{"id", "name"}, data); err != nil {
		return err
	}
	if err := copyRows("unit_phases", []string{"id", "unit_id", "position", "name"}, phaseData); err != nil {
		return err
	}

	projectIDs := make([]uuid.UUID, *projects)
	data = nil
	for i := range projectIDs {
		projectIDs[i] = uuid.Must(uuid.NewV7())
		code := fmt.Sprintf("LOAD-2024-%04d", i+1)
		data = append(data, []any{projectIDs[i], code, unitIDs[i%len(unitIDs)], fmt.Sprintf("Load project %04d", i+1), clientIDs[i%len(clientIDs)], userIDs[i%len(userIDs)], firstPhase[i%len(unitIDs)]})
	}
	if err := copyRows("projects", []string{"id", "code", "unit_id", "title", "client_id", "owner_id", "phase_id"}, data); err != nil {
		return err
	}

	if err := seedBriefTemplate(ctx, pool, userIDs[0]); err != nil {
		return err
	}

	var convs, msgs [][]any
	body := strings.Repeat("The client wants a space-only stand with a meeting room, a storage room and four demo pods. ", 5)
	for u, uid := range userIDs {
		for c := range *chats {
			id := uuid.Must(uuid.NewV7())
			at := now.Add(-time.Duration(u*(*chats)+c) * 17 * time.Minute)
			var project any
			if c%4 == 0 {
				project = projectIDs[(u*(*chats)+c)%len(projectIDs)]
			}
			convs = append(convs, []any{id, uid, project, fmt.Sprintf("Brief question %d about stand %d", c, u), at, at})
			for m := range *messages {
				if m%2 == 0 {
					msgs = append(msgs, []any{id, int64(m + 1), "user", uid, "Asked by Load User on a weekday, UTC.", fmt.Sprintf("Question %d: what does the procedure say about item %d?", m, c), nil, nil, "complete"})
				} else {
					msgs = append(msgs, []any{id, int64(m + 1), "assistant", nil, nil, body, []byte(`[]`), []byte(`[]`), "complete"})
				}
			}
		}
	}
	if err := copyRows("conversations", []string{"id", "owner_id", "project_id", "title", "last_message_at", "created_at"}, convs); err != nil {
		return err
	}
	if err := copyRows("messages", []string{"conversation_id", "seq", "role", "author_id", "context", "content", "segments", "citations", "status"}, msgs); err != nil {
		return err
	}

	routes := []string{"chat.answer", "chat.answer", "chat.answer", "chat.title", "brief.check"}
	hash := sha256.Sum256([]byte("load"))
	ph := hex.EncodeToString(hash[:])
	data = nil
	for i := range *calls {
		uid := userIDs[i%len(userIDs)]
		dept := departments[(i%len(userIDs))%len(departments)]
		unit := unitIDs[i%len(unitIDs)]
		at := now.Add(-time.Duration(i%(180*24*60)) * time.Minute)
		in, out, read := int64(200+i%900), int64(300+i%1500), int64(2000+i%5000)
		cost := decimal.New(in*2+out*10, -6).Add(decimal.New(read*2, -7))
		data = append(data, []any{
			at, routes[i%len(routes)], "claude-sonnet-5-5", "medium", ph, in, out, int64(0), int64(0), int64(0), read,
			cost, int64(800 + i%9000), "end_turn", uid, unit, dept, "global", "standard",
		})
		if len(data) == 50_000 || i == *calls-1 {
			if err := copyRows("llm_calls", []string{
				"occurred_at", "route", "model", "effort", "prompt_hash", "input_tokens", "output_tokens", "thinking_tokens",
				"cache_write_5m_tokens", "cache_write_1h_tokens", "cache_read_tokens", "cost_usd", "latency_ms", "stop_reason",
				"actor_id", "unit_id", "department_id", "inference_geo", "service_tier",
			}, data); err != nil {
				return err
			}
			data = nil
		}
	}

	data = nil
	for _, uid := range userIDs {
		for d := range 120 {
			data = append(data, []any{uid, now.Truncate(24*time.Hour).AddDate(0, 0, -d)})
		}
	}
	if err := copyRows("user_activity", []string{"user_id", "active_on"}, data); err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "ANALYZE")
	return err
}

// seedBriefTemplate adds one small brief template, so the brief scenario has something to check against.
func seedBriefTemplate(ctx context.Context, pool *pgxpool.Pool, adminID uuid.UUID) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var templateID, versionID uuid.UUID
		if err := tx.QueryRow(ctx, "INSERT INTO brief_templates (name, created_by) VALUES ('Load brief', $1) RETURNING id", adminID).Scan(&templateID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "INSERT INTO brief_template_versions (template_id, version, pass_threshold, created_by) VALUES ($1, 1, 85, $2) RETURNING id", templateID, adminID).Scan(&versionID); err != nil {
			return err
		}
		for i, key := range []string{"event_name", "venue", "dates", "budget", "objective"} {
			_, err := tx.Exec(ctx, `INSERT INTO brief_template_fields (version_id, position, key, label, label_ar, asks, question, question_ar)
				VALUES ($1, $2, $3, $3, $3, 'client', 'Please share this.', 'يرجى مشاركة هذا.')`, versionID, int64(i+1), key)
			if err != nil {
				return err
			}
		}
		return nil
	})
}
