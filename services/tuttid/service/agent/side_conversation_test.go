package agent

import (
	"strings"
	"testing"
)

func TestFormatSideConversationReferenceMessagesOrdersChronologicallyAndFiltersRoles(t *testing.T) {
	t.Parallel()

	// Descending order as returned by ListMessages(Order: MessageOrderDesc).
	desc := []SessionMessage{
		{Role: "assistant", Payload: map[string]any{"text": "Second answer"}},
		{Role: "user", Payload: map[string]any{"content": []any{map[string]any{"type": "text", "text": "Second question"}}}},
		{Role: "tool", Payload: map[string]any{"text": "ignored tool output"}},
		{Role: "assistant", Payload: map[string]any{"text": "First answer"}},
		{Role: "user", Payload: map[string]any{"text": "First question"}},
	}

	got := formatSideConversationReferenceMessages(desc)
	want := "User: First question\n\nAssistant: First answer\n\nUser: Second question\n\nAssistant: Second answer"
	if got != want {
		t.Fatalf("formatSideConversationReferenceMessages() =\n%q\nwant:\n%q", got, want)
	}
	if strings.Contains(got, "ignored tool output") {
		t.Fatal("tool role message leaked into side reference context")
	}
}
