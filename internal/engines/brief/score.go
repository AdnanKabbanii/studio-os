package brief

import "studioos/platform/internal/domain"

// Score is completeness against the template's pass mark: filled fields over the fields that apply.
// Unclear counts as not filled, and a field that doesn't apply leaves the count. It is the plain
// reading of "complete"; the template's owner decides whether the mark is right.
type Score struct {
	Filled        int64   `json:"filled"`
	Applicable    int64   `json:"applicable"`
	Missing       int64   `json:"missing"`
	Unclear       int64   `json:"unclear"`
	NotApplicable int64   `json:"not_applicable"`
	Percent       float64 `json:"percent"`
	MeetsPass     bool    `json:"meets_pass"`
}

// ScoreOf scores the effective status of each field of a check. MeetsPass compares whole numbers, so
// 85.2% never rounds into or out of "above 85%".
func ScoreOf(th Threshold, statuses map[string]domain.BriefItemStatus) Score {
	var s Score
	for _, status := range statuses {
		switch status {
		case domain.BriefItemPresent:
			s.Filled++
		case domain.BriefItemUnclear:
			s.Unclear++
		case domain.BriefItemNotApplicable:
			s.NotApplicable++
			continue
		case domain.BriefItemMissing:
			s.Missing++
		default:
			s.Missing++
		}
		s.Applicable++
	}
	if s.Applicable == 0 {
		return s
	}
	s.Percent = float64(s.Filled) * 100 / float64(s.Applicable)
	need := th.Percent * s.Applicable
	got := s.Filled * 100
	s.MeetsPass = got > need || (th.Inclusive && got == need)
	return s
}
