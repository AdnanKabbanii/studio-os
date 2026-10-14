package domain

type TextStatus string

const (
	TextExtracted   TextStatus = "extracted"
	TextEmpty       TextStatus = "empty"
	TextUnsupported TextStatus = "unsupported"
	TextFailed      TextStatus = "failed"
)

func AllTextStatuses() []TextStatus {
	return []TextStatus{TextExtracted, TextEmpty, TextUnsupported, TextFailed}
}

type TextUnit string

const (
	UnitPage    TextUnit = "page"
	UnitSlide   TextUnit = "slide"
	UnitSheet   TextUnit = "sheet"
	UnitSection TextUnit = "section"
)

func AllTextUnits() []TextUnit {
	return []TextUnit{UnitPage, UnitSlide, UnitSheet, UnitSection}
}

type MessageRole string

const (
	MessageUser      MessageRole = "user"
	MessageAssistant MessageRole = "assistant"
)

func AllMessageRoles() []MessageRole {
	return []MessageRole{MessageUser, MessageAssistant}
}

type MessageStatus string

const (
	MessageComplete MessageStatus = "complete"
	MessageStopped  MessageStatus = "stopped"
	MessageFailed   MessageStatus = "failed"
)

func AllMessageStatuses() []MessageStatus {
	return []MessageStatus{MessageComplete, MessageStopped, MessageFailed}
}

type FeedbackRating string

const (
	RatingUp   FeedbackRating = "up"
	RatingDown FeedbackRating = "down"
)

func AllFeedbackRatings() []FeedbackRating {
	return []FeedbackRating{RatingUp, RatingDown}
}

func ParseFeedbackRating(s string) (FeedbackRating, error) {
	return parse("rating", s, AllFeedbackRatings())
}
