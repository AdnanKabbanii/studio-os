package service

import (
	"studioos/platform/internal/domain"
	"studioos/platform/prompts"
)

type AssistantTemplate struct {
	Key           string
	Name          string
	NameAr        string
	Description   string
	DescriptionAr string
	Instructions  string
	Effort        domain.Effort
	Knowledge     domain.AssistantKnowledge
	Starters      []string
}

// Templates are general-purpose starting points. Creating an assistant copies one; editing the
// assistant never changes the template, and changing a template never changes an assistant.
// Arabic text is a first draft until a native speaker reviews it.
var assistantTemplates = []AssistantTemplate{
	{
		Key: "proposal_drafter", Effort: domain.EffortHigh, Knowledge: domain.KnowledgeLibrary,
		Name: "Proposal drafter", NameAr: "كاتب العروض",
		Description:   "Drafts client proposals from the discovery brief and the project's documents, and lists what is still missing before one can be sent.",
		DescriptionAr: "يصيغ مسودات عروض العملاء من موجز الاستكشاف ومستندات المشروع، ويحدد المعلومات الناقصة قبل الإرسال.",
		Instructions:  prompts.AssistantProposalDrafter,
		Starters: []string{
			"Draft the full proposal from this project's brief and documents.",
			"Write the executive summary and the 'Understanding of the challenge' section.",
			"List what's missing before we can write the proposal, grouped by who should answer.",
		},
	},
	{
		Key: "meeting_actions", Effort: domain.EffortMedium, Knowledge: domain.KnowledgeNone,
		Name: "Meeting notes to actions", NameAr: "من محضر الاجتماع إلى المهام",
		Description:   "Turns a meeting transcript or notes into decisions, action items with owners and dates, open questions and a follow-up note.",
		DescriptionAr: "يحوّل نص الاجتماع أو ملاحظاته إلى قرارات، ومهام بأصحابها ومواعيدها، وأسئلة مفتوحة، ورسالة متابعة.",
		Instructions:  prompts.AssistantMeetingActions,
		Starters: []string{
			"Here's the transcript of today's meeting: give me the decisions and action items.",
			"Draft the follow-up email to the attendees from these notes.",
		},
	},
	{
		Key: "email_reply_drafter", Effort: domain.EffortMedium, Knowledge: domain.KnowledgeNone,
		Name: "Email reply drafter", NameAr: "كاتب الردود على البريد",
		Description:   "Drafts a reply to an email or message in the right tone, and flags anything that needs a fact or a decision from you.",
		DescriptionAr: "يصيغ مسودة رد على رسالة بريد أو محادثة بنبرة مناسبة، وينبّه إلى ما يحتاج إلى معلومة أو قرار منك.",
		Instructions:  prompts.AssistantEmailReplyDrafter,
		Starters: []string{
			"Here's the email I received: draft a polite reply that says we can't meet the date.",
			"Reply to this message and ask for the missing details.",
		},
	},
	{
		Key: "document_summariser", Effort: domain.EffortMedium, Knowledge: domain.KnowledgeNone,
		Name: "Document summariser", NameAr: "ملخّص المستندات",
		Description:   "Summarises contracts, reports and long briefs, and pulls out the numbers, dates, obligations and open questions.",
		DescriptionAr: "يلخّص العقود والتقارير والموجزات الطويلة، ويستخرج الأرقام والمواعيد والالتزامات والأسئلة المفتوحة.",
		Instructions:  prompts.AssistantDocumentSummariser,
		Starters: []string{
			"Summarise the attached document and list every deadline and amount in it.",
			"What obligations does this contract place on us?",
		},
	},
}

func AssistantTemplates() []AssistantTemplate { return assistantTemplates }

func assistantTemplate(key string) (AssistantTemplate, bool) {
	for _, t := range assistantTemplates {
		if t.Key == key {
			return t, true
		}
	}
	return AssistantTemplate{}, false
}
