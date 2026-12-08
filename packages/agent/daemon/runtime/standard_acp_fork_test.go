package agentruntime

import (
	"encoding/json"
	"testing"
)

func TestACPMessageForkRequiresExplicitInclusiveBoundary(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		wire string
		want bool
	}{
		"OpenMA":             {`{"agentInfo":{"name":"dsh-acp"},"agentCapabilities":{"loadSession":true,"sessionCapabilities":{"fork":{},"close":{}},"_meta":{"jetbrains":{"air":{"fork":{"version":1,"inclusive":true}}}}}}`, true},
		"whole session only": {`{"agentInfo":{"name":"dsh-acp"},"agentCapabilities":{"loadSession":true,"sessionCapabilities":{"fork":{},"close":{}}}}`, false},
		"Antigravity":        {`{"agentCapabilities":{"loadSession":true,"sessionCapabilities":{"resume":{},"load":{},"close":{}}}}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := supportsACPMessageFork(json.RawMessage(tc.wire)); got != tc.want {
				t.Fatalf("fork negotiated = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestACPRewindPrefixMustMatchTurnsInOrder(t *testing.T) {
	t.Parallel()
	first := acpRewindTurnDigest("first prompt", "first reply")
	second := acpRewindTurnDigest("second prompt", "second reply")
	prefix := []string{first, second}
	if !acpRewindHasPrefix(append([]string{first, second}, first), prefix) {
		t.Fatal("later messages must not invalidate the requested source prefix")
	}
	if acpRewindHasPrefix([]string{second, first}, prefix) {
		t.Fatal("reordered turns must not match the requested prefix")
	}
	if acpRewindHasPrefix([]string{first}, prefix) {
		t.Fatal("an incomplete provider replay must not match the requested prefix")
	}
}
