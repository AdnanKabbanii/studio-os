package domain

// AssistantKnowledge says which Library documents an assistant reads: all of them, the ones chosen for
// it, or none (for work that needs no SOPs, which also saves the cost of sending them).
type AssistantKnowledge string

const (
	KnowledgeLibrary  AssistantKnowledge = "library"
	KnowledgeSelected AssistantKnowledge = "selected"
	KnowledgeNone     AssistantKnowledge = "none"
)

func AllAssistantKnowledge() []AssistantKnowledge {
	return []AssistantKnowledge{KnowledgeLibrary, KnowledgeSelected, KnowledgeNone}
}

func ParseAssistantKnowledge(s string) (AssistantKnowledge, error) {
	return parse("knowledge", s, AllAssistantKnowledge())
}

// AssistantEfforts are the efforts an assistant may run at; the higher ones are left to engine routes.
func AssistantEfforts() []Effort {
	return []Effort{EffortLow, EffortMedium, EffortHigh}
}
