package domain

// BriefAsks says who can answer a missing brief field: the client, or someone inside the organisation.
type BriefAsks string

const (
	BriefAsksClient   BriefAsks = "client"
	BriefAsksInternal BriefAsks = "internal"
)

func AllBriefAsks() []BriefAsks {
	return []BriefAsks{BriefAsksClient, BriefAsksInternal}
}

func ParseBriefAsks(s string) (BriefAsks, error) {
	return parse("asks", s, AllBriefAsks())
}

type BriefCheckStatus string

const (
	BriefCheckQueued    BriefCheckStatus = "queued"
	BriefCheckRunning   BriefCheckStatus = "running"
	BriefCheckCompleted BriefCheckStatus = "completed"
	BriefCheckFailed    BriefCheckStatus = "failed"
)

func AllBriefCheckStatuses() []BriefCheckStatus {
	return []BriefCheckStatus{BriefCheckQueued, BriefCheckRunning, BriefCheckCompleted, BriefCheckFailed}
}

func (s BriefCheckStatus) Finished() bool {
	switch s {
	case BriefCheckCompleted, BriefCheckFailed:
		return true
	case BriefCheckQueued, BriefCheckRunning:
		return false
	}
	return false
}

type BriefItemStatus string

const (
	BriefItemPresent       BriefItemStatus = "present"
	BriefItemMissing       BriefItemStatus = "missing"
	BriefItemUnclear       BriefItemStatus = "unclear"
	BriefItemNotApplicable BriefItemStatus = "not_applicable"
)

func AllBriefItemStatuses() []BriefItemStatus {
	return []BriefItemStatus{BriefItemPresent, BriefItemMissing, BriefItemUnclear, BriefItemNotApplicable}
}

func ParseBriefItemStatus(s string) (BriefItemStatus, error) {
	return parse("status", s, AllBriefItemStatuses())
}
