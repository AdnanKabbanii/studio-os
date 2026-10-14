package brief

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"studioos/platform/internal/domain"
)

// testRuleSet is a synthetic template for an event stand brief, written for these tests.
func testRuleSet() RuleSet {
	field := func(key, label, question string, asks domain.BriefAsks) Field {
		return Field{
			Key: key, Label: Text{EN: label, AR: "حقل " + label}, Description: "What " + label + " means.",
			Asks: asks, Question: Text{EN: question, AR: "سؤال: " + question},
		}
	}
	storage := field("storage", "Storage", "Is storage needed?", domain.BriefAsksClient)
	storage.CanBeNotApplicable, storage.AppliesWhen = true, "when the stand has a back room"
	return RuleSet{
		Name: Text{EN: "Event brief", AR: "موجز الفعالية"}, Version: 3, Threshold: Threshold{Percent: 85},
		Fields: []Field{
			field("client_account", "Client account", "Who owns the account?", domain.BriefAsksInternal),
			field("event_name", "Event name", "Which event is it?", domain.BriefAsksClient),
			field("venue", "Venue", "Where is it held?", domain.BriefAsksClient),
			field("budget", "Budget", "What is the budget?", domain.BriefAsksClient),
			field("hall", "Hall", "Which hall?", domain.BriefAsksClient),
			field("visitor_profile", "Visitor profile", "Who will visit?", domain.BriefAsksClient),
			storage,
		},
	}
}

func TestValidateFields(t *testing.T) {
	rs := testRuleSet()
	if err := ValidateFields(rs.Fields); err != nil {
		t.Fatalf("a good template was refused: %v", err)
	}
	instructions := rs.Instructions()
	for _, f := range rs.Fields {
		if !strings.Contains(instructions, "`"+f.Key+"`") {
			t.Errorf("the prompt doesn't describe %s", f.Key)
		}
	}
	if !strings.Contains(instructions, "Applies when the stand has a back room.") || !strings.Contains(instructions, "organisation's own team") {
		t.Errorf("the prompt should say when a field applies and who is asked:\n%s", instructions)
	}

	mutate := func(edit func(f []Field)) []Field {
		fields := slices.Clone(rs.Fields)
		edit(fields)
		return fields
	}
	tooMany := make([]Field, MaxFields+1)
	for i := range tooMany {
		tooMany[i] = rs.Fields[0]
		tooMany[i].Key = fmt.Sprintf("field_%d", i)
	}
	bad := map[string][]Field{
		"no fields":                       nil,
		"too many fields":                 tooMany,
		"upper-case key":                  mutate(func(f []Field) { f[1].Key = "Event" }),
		"key with dash":                   mutate(func(f []Field) { f[1].Key = "event-name" }),
		"repeated key":                    mutate(func(f []Field) { f[2].Key = f[1].Key }),
		"no English label":                mutate(func(f []Field) { f[0].Label.EN = " " }),
		"no Arabic label":                 mutate(func(f []Field) { f[0].Label.AR = "" }),
		"no question":                     mutate(func(f []Field) { f[0].Question.EN = "" }),
		"no Arabic question":              mutate(func(f []Field) { f[0].Question.AR = "" }),
		"unknown audience":                mutate(func(f []Field) { f[0].Asks = "supplier" }),
		"applies when without the option": mutate(func(f []Field) { f[0].AppliesWhen = "sometimes" }),
	}
	for name, fields := range bad {
		var fe *domain.FieldError
		if err := ValidateFields(fields); !errors.As(err, &fe) || fe.Field != "fields" {
			t.Errorf("%s: want a fields error, got %v", name, err)
		}
	}
}

func TestValidateThreshold(t *testing.T) {
	for _, p := range []int64{1, 85, 100} {
		if err := ValidateThreshold(Threshold{Percent: p}); err != nil {
			t.Errorf("%d%% should be allowed: %v", p, err)
		}
	}
	for _, p := range []int64{-5, 0, 101} {
		if err := ValidateThreshold(Threshold{Percent: p}); err == nil {
			t.Errorf("%d%% should be refused", p)
		}
	}
}

func statuses(total, filled, notApplicable int, rest domain.BriefItemStatus) map[string]domain.BriefItemStatus {
	m := map[string]domain.BriefItemStatus{}
	for i := range total {
		key := fmt.Sprintf("field_%02d", i)
		switch {
		case i < filled:
			m[key] = domain.BriefItemPresent
		case i < filled+notApplicable:
			m[key] = domain.BriefItemNotApplicable
		default:
			m[key] = rest
		}
	}
	return m
}

func TestScoreFollowsTheThresholdExactly(t *testing.T) {
	above := Threshold{Percent: 85}
	atLeast := Threshold{Percent: 100, Inclusive: true}
	tests := []struct {
		name    string
		th      Threshold
		got     map[string]domain.BriefItemStatus
		filled  int64
		applies int64
		meets   bool
	}{
		{"23 of 27 is above 85%", above, statuses(27, 23, 0, domain.BriefItemMissing), 23, 27, true},
		{"22 of 27 is not", above, statuses(27, 22, 0, domain.BriefItemMissing), 22, 27, false},
		{"unclear does not count as filled", above, statuses(27, 22, 0, domain.BriefItemUnclear), 22, 27, false},
		{"fields that don't apply leave the count", above, statuses(27, 22, 2, domain.BriefItemMissing), 22, 25, true},
		{"exactly 85% is not above 85%", above, statuses(27, 17, 7, domain.BriefItemMissing), 17, 20, false},
		{"an inclusive pass mark of 100 needs every field", atLeast, statuses(15, 15, 0, domain.BriefItemMissing), 15, 15, true},
		{"one gap fails an inclusive 100", atLeast, statuses(15, 14, 0, domain.BriefItemUnclear), 14, 15, false},
		{"nothing known", above, map[string]domain.BriefItemStatus{}, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := ScoreOf(tt.th, tt.got)
			if s.Filled != tt.filled || s.Applicable != tt.applies || s.MeetsPass != tt.meets {
				t.Errorf("score = %+v", s)
			}
		})
	}
}

func TestQuotesAreFoundAsWritten(t *testing.T) {
	docs := []Document{
		{Number: 1, Title: "Project record", Pages: []Page{{Number: 1, Text: "Client: Acme Trading"}}},
		{Number: 2, Title: "RFP", Pages: []Page{
			{Number: 1, Text: "Stand B12 in Hall 3.\nBudget:   EUR 420,000 including VAT."},
			{Number: 2, Text: "نحتاجُ إلى منطقة اجتماعات تتسع لستة أشخاص، وغرفة تخزين صغيرة."},
		}},
	}
	c := newCorpus(docs)
	tests := []struct {
		name  string
		ev    Evidence
		found bool
		page  int64
		doc   int64
	}{
		{"exact", Evidence{2, 1, "Stand B12 in Hall 3."}, true, 1, 2},
		{"spacing and case", Evidence{2, 1, "budget: eur 420,000"}, true, 1, 2},
		{"wrong page is corrected", Evidence{2, 2, "Stand B12 in Hall 3"}, true, 1, 2},
		{"wrong document is corrected", Evidence{2, 1, "Acme Trading"}, true, 1, 1},
		{"Arabic without diacritics", Evidence{2, 2, "نحتاج الى منطقة اجتماعات"}, true, 2, 2},
		{"ellipsis joins two parts in order", Evidence{2, 1, "Stand B12 … including VAT"}, true, 1, 2},
		{"parts out of order", Evidence{2, 1, "including VAT ... Stand B12"}, false, 0, 0},
		{"invented", Evidence{2, 1, "Budget: EUR 500,000"}, false, 0, 0},
		{"too short to prove anything", Evidence{2, 1, "B1"}, false, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := c.locate(tt.ev)
			if ok != tt.found || (ok && (got.Page != tt.page || got.Document != tt.doc)) {
				t.Errorf("locate(%+v) = %+v, %v", tt.ev, got, ok)
			}
		})
	}
}

func TestApplyKeepsTheModelHonest(t *testing.T) {
	rs := testRuleSet()
	docs := []Document{{Number: 2, Title: "RFP", Pages: []Page{{Number: 1, Text: "Space-only stand B12 in Hall 3. Budget EUR 420,000."}}}}
	fields := []modelField{
		{Key: "venue", Status: "present", Value: "Hall 3", Evidence: []Evidence{{2, 1, "stand B12 in Hall 3"}}},
		{Key: "venue", Status: "missing"},
		{Key: "budget", Status: "present", Value: "EUR 500,000", Evidence: []Evidence{{2, 1, "Budget EUR 500,000"}}},
		{Key: "hall", Status: "present", Value: "", Evidence: []Evidence{{2, 1, "Hall 3"}}},
		{Key: "storage", Status: "not_applicable", Value: "Space-only stand", Evidence: []Evidence{{2, 1, "Space-only stand"}}},
		{Key: "client_account", Status: "not_applicable"},
		{Key: "event_name", Status: "missing", Value: "made up", Evidence: []Evidence{{2, 1, "Hall 3"}}, QuestionEN: "Which show is it?", QuestionAR: ""},
		{Key: "invented_field", Status: "present", Value: "x"},
	}
	raw, err := json.Marshal(modelOutput{Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	items, err := Apply(rs, raw, docs)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != len(rs.Fields) || items[0].Position != 1 || items[0].Key != rs.Fields[0].Key {
		t.Fatalf("items must follow the template: %d items", len(items))
	}
	byKey := map[string]Item{}
	for _, it := range items {
		byKey[it.Key] = it
	}
	check := func(key string, status domain.BriefItemStatus, note string) Item {
		t.Helper()
		it := byKey[key]
		if it.Status != status || (note != "" && !strings.Contains(it.Note, note)) {
			t.Errorf("%s = %s (%q), want %s with %q", key, it.Status, it.Note, status, note)
		}
		return it
	}
	if it := check("venue", domain.BriefItemPresent, ""); len(it.Evidence) != 1 || it.QuestionEN != "" {
		t.Errorf("a verified field keeps its evidence and needs no question: %+v", it)
	}
	if it := check("budget", domain.BriefItemUnclear, NoteUnverified); len(it.Evidence) != 0 || it.QuestionAR == "" {
		t.Errorf("an invented quote is dropped and the field asked about: %+v", it)
	}
	check("hall", domain.BriefItemUnclear, NoteNoValue)
	check("storage", domain.BriefItemNotApplicable, "")
	check("client_account", domain.BriefItemUnclear, NoteNotApplicable)
	ev := check("event_name", domain.BriefItemMissing, "")
	if ev.Value != "" || ev.Evidence != nil || ev.QuestionEN != "Which show is it?" || ev.QuestionAR == "" {
		t.Errorf("a missing field has no value or evidence, keeps the model's question and gets a default Arabic one: %+v", ev)
	}
	if it := check("visitor_profile", domain.BriefItemUnclear, NoteNotReported); it.QuestionEN == "" {
		t.Errorf("a field the model left out is asked about: %+v", it)
	}
}

func TestSchemaLimitsKeysToTheTemplate(t *testing.T) {
	rs := testRuleSet()
	fields := rs.Schema()["properties"].(map[string]any)["fields"].(map[string]any)
	item := fields["items"].(map[string]any)
	enum := item["properties"].(map[string]any)["key"].(map[string]any)["enum"].([]string)
	var keys []string
	for _, f := range rs.Fields {
		keys = append(keys, f.Key)
	}
	if !slices.Equal(enum, keys) || item["additionalProperties"] != false || !slices.Contains(item["required"].([]string), "key") {
		t.Errorf("schema keys %v", enum)
	}
}

func TestRenderMarksPages(t *testing.T) {
	d := Document{Pages: []Page{{Number: 1, Text: " one "}, {Number: 2, Text: "two"}}}
	if got := Render(d, domain.UnitSlide); got != "[Slide 1]\none\n\n[Slide 2]\ntwo" {
		t.Errorf("render = %q", got)
	}
}
