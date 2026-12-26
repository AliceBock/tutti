package testevidence

// Record holds an Agent report. Inputs and Environment are opaque SHA-256
// fingerprints supplied by the project runner, never paths or scripts.
type Record struct {
	CaseID          string `json:"caseId"`
	Inputs          string `json:"inputs"`
	Environment     string `json:"environment"`
	Result          string `json:"result"`
	Evidence        string `json:"evidence"`
	SourceSessionID string `json:"sourceSessionId"`
	Head            string `json:"head"`
	RecordedAt      int64  `json:"recordedAt"`
	Revision        int64  `json:"-"`
}

// A changed HEAD alone does not invalidate an independently scoped input set.
func MatchReason(records []Record, inputs, environment string) string {
	switch {
	case inputs == "" || environment == "":
		return "unverified"
	case len(records) == 0:
		return "missing"
	case records[0].Result != "pass":
		return "failed"
	case records[0].Inputs != inputs:
		return "inputs_changed"
	case records[0].Environment != environment:
		return "environment_changed"
	default:
		return "match"
	}
}
