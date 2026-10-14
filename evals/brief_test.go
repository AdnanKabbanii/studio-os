//go:build eval

// Package evals runs prompt routes against the real Claude API with synthetic cases and known answers.
// It costs money, so it only builds with the eval tag: just eval.
package evals

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/shopspring/decimal"

	"studioos/platform/internal/blob"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/service"
	"studioos/platform/internal/testdb"
)

//go:embed brief/*.json
var briefCases embed.FS

// minPassRate is the share of expected field statuses the route must get right across all cases.
const minPassRate = 0.9

type briefCase struct {
	Name      string `json:"name"`
	Client    string `json:"client"`
	Documents []struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	} `json:"documents"`
	Expect          map[string][]domain.BriefItemStatus `json:"expect"`
	MeetsPass       bool                                `json:"meets_pass"`
	ArabicQuestions bool                                `json:"arabic_questions"`
}

var arabic = regexp.MustCompile(`\p{Arabic}`)

func TestBriefCheckEvals(t *testing.T) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		t.Skip("ANTHROPIC_API_KEY is not set")
	}
	model := os.Getenv("LLM_MODEL")
	if model == "" {
		model = "claude-sonnet-5-5"
	}
	ctx := context.Background()
	pool := testdb.New(t)
	logger := slog.New(slog.DiscardHandler)
	claude, err := llm.New(llm.Config{APIKey: key, Model: model, Timeout: 5 * time.Minute, MaxRetries: 2}, pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	blobs, err := blob.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blobs.Close() })
	queue, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(pool, service.WithBlobs(blobs), service.WithLLM(claude), service.WithJobs(queue))
	admin, err := svc.EnsureDevUser(ctx, "evals@example.test")
	if err != nil {
		t.Fatal(err)
	}
	unit, err := svc.CreateUnit(ctx, admin, service.UnitInput{Name: "Studio", Phases: []service.PhaseInput{{Name: "Intake"}}})
	if err != nil {
		t.Fatal(err)
	}
	field := func(key, asks string) service.BriefTemplateFieldInput {
		return service.BriefTemplateFieldInput{
			Key: key, Label: key, LabelAr: "حقل", Asks: domain.BriefAsks(asks),
			Question: "What is " + key + "?", QuestionAr: "ما هو؟",
		}
	}
	fields := []service.BriefTemplateFieldInput{
		field("client_name", "client"), field("event_name", "client"), field("venue", "client"),
		field("dates", "client"), field("audience", "client"), field("objective", "client"),
		field("budget", "client"), field("deliverables", "client"), field("approval", "internal"),
	}
	constraints := field("constraints", "client")
	constraints.CanBeNotApplicable = true
	constraints.AppliesWhen = "when the venue or the client sets a limit"
	fields = append(fields, constraints)
	tpl, err := svc.CreateBriefTemplate(ctx, admin, service.BriefTemplateInput{Name: "Event brief", PassThreshold: 85, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}

	files, err := briefCases.ReadDir("brief")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var met, expected int
	t.Run("cases", func(t *testing.T) {
		for _, f := range files {
			raw, err := briefCases.ReadFile(path.Join("brief", f.Name()))
			if err != nil {
				t.Fatal(err)
			}
			var c briefCase
			if err := json.Unmarshal(raw, &c); err != nil {
				t.Fatalf("%s: %v", f.Name(), err)
			}
			t.Run(strings.TrimSuffix(f.Name(), ".json"), func(t *testing.T) {
				t.Parallel()
				ok, n := runBriefCase(ctx, t, svc, admin, unit.ID, tpl.ID, c)
				mu.Lock()
				met, expected = met+ok, expected+n
				mu.Unlock()
			})
		}
	})

	var cost decimal.Decimal
	if err := pool.QueryRow(ctx, "SELECT coalesce(sum(cost_usd), 0) FROM llm_calls WHERE route = 'brief.check'").Scan(&cost); err != nil {
		t.Fatal(err)
	}
	rate := float64(met) / float64(max(expected, 1))
	t.Logf("brief.check on %s: %d of %d expectations met (%.0f%%), cost $%s", model, met, expected, rate*100, cost.StringFixed(4))
	if rate < minPassRate {
		t.Errorf("pass rate %.0f%% is below %.0f%%", rate*100, minPassRate*100)
	}
}

// runBriefCase checks one synthetic brief end to end, through the database, the job and the real model,
// and returns how many of its expectations held.
func runBriefCase(ctx context.Context, t *testing.T, svc *service.Service, admin domain.Actor, unitID, templateID uuid.UUID, c briefCase) (int, int) {
	cl, err := svc.CreateClient(ctx, admin, service.NewClient{Name: c.Client + " (" + c.Name + ")"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.CreateProject(ctx, admin, service.NewProject{UnitID: unitID, Title: c.Name, ClientID: &cl.ID, OwnerID: &admin.UserID})
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, d := range c.Documents {
		texts = append(texts, d.Title+"\n\n"+d.Text)
	}
	check, err := svc.StartBriefCheck(ctx, admin, p.Code, service.NewBriefCheck{TemplateID: templateID, Text: strings.Join(texts, "\n\n---\n\n")})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RunBriefCheck(ctx, check.ID, true); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetBriefCheck(ctx, check.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.BriefCheckCompleted {
		t.Fatalf("check %s: %v", got.Status, got.ErrorCode)
	}
	status := map[string]service.BriefCheckItem{}
	for _, it := range got.Items {
		status[it.FieldKey] = it
	}
	met, n := 0, 0
	var misses []string
	for key, want := range c.Expect {
		n++
		it := status[key]
		if slices.Contains(want, it.Status) {
			met++
			continue
		}
		misses = append(misses, fmt.Sprintf("%s: got %s, want %v (%q)", key, it.Status, want, it.Note))
	}
	n++
	if got.Found.MeetsPass == c.MeetsPass {
		met++
	} else {
		misses = append(misses, fmt.Sprintf("meets the pass mark: got %v at %.1f%%", got.Found.MeetsPass, got.Found.Percent))
	}
	if c.ArabicQuestions {
		n++
		arabicOK := true
		for _, it := range got.Items {
			if (it.Status == domain.BriefItemMissing || it.Status == domain.BriefItemUnclear) && !arabic.MatchString(it.QuestionAr) {
				arabicOK = false
			}
		}
		if arabicOK {
			met++
		} else {
			misses = append(misses, "every open field needs an Arabic question")
		}
	}
	t.Logf("%s: %d/%d, score %.1f%%", c.Name, met, n, got.Found.Percent)
	for _, m := range misses {
		t.Logf("  miss %s", m)
	}
	return met, n
}
