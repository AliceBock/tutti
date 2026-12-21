package workspace

type AgentHandoffDestination struct {
	SessionID       string
	SourceSessionID string
	TargetID        string
	Title           string
	Ordinal         int
}
