package prompts

import (
	_ "embed"
	"strings"
)

// Prompts are code: they ship inside the binary, and every call records their hash in llm_calls.

// ProductName is what the assistant calls itself and what the app is called.
const ProductName = "Studio OS"

//go:embed chat/system.md
var chatSystem string

//go:embed chat/title.md
var ChatTitle string

//go:embed brief/extract.md
var BriefExtract string

//go:embed assistants/proposal_drafter.md
var AssistantProposalDrafter string

//go:embed assistants/meeting_actions.md
var AssistantMeetingActions string

//go:embed assistants/email_reply_drafter.md
var AssistantEmailReplyDrafter string

//go:embed assistants/document_summariser.md
var AssistantDocumentSummariser string

const defaultOrganisation = "the organisation that runs this workspace"

// ChatSystem is the chat's system prompt for an organisation. The name changes only when an admin renames
// the organisation, so the prompt stays stable between questions.
func ChatSystem(organisation string) string {
	organisation = strings.TrimSpace(organisation)
	if organisation == "" {
		organisation = defaultOrganisation
	}
	return strings.NewReplacer("{{product}}", ProductName, "{{organisation}}", organisation).Replace(chatSystem)
}
