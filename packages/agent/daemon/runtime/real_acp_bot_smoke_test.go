package agentruntime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tutti-os/tutti/packages/agent/daemon/providerregistry"
	"github.com/tutti-os/tutti/packages/agent/store-sqlite/canonical"
)

// This opt-in smoke performs native initialize and session/new through the
// production spawn path. It never sends a prompt or calls authenticate.
func TestRealACPBotIsolatedStartup(t *testing.T) {
	provider := os.Getenv("TUTTI_REAL_ACP_BOT_PROVIDER")
	if provider == "" {
		t.Skip("set TUTTI_REAL_ACP_BOT_PROVIDER and TUTTI_REAL_ACP_BOT_COMMAND")
	}
	policy := providerregistry.BotPolicy(provider)
	if policy.MemoryIsolation != providerregistry.BotMemoryIsolatedACP {
		t.Fatalf("%s has no isolated ACP Bot policy", provider)
	}
	var command []string
	if err := json.Unmarshal([]byte(os.Getenv("TUTTI_REAL_ACP_BOT_COMMAND")), &command); err != nil || len(command) == 0 {
		t.Fatal("TUTTI_REAL_ACP_BOT_COMMAND must be the installed provider argv as a JSON array")
	}
	config := StandardACPAdapterConfig{
		Provider: provider, Name: "real-acp-bot-smoke", Command: command,
	}
	if provider == "acp:antigravity" || provider == "acp:qoder" || provider == "acp:hermes" {
		config.PermissionConfigOptionID = "mode"
	}
	config.PermissionModes = map[string]string{policy.FullAccessMode: policy.FullAccessMode}
	config.AutomaticPermissionDecisions = map[string]string{policy.FullAccessMode: "approved"}
	raw, err := NewStandardACPAdapter(config, NewLocalProcessTransport(), LegacyHostMetadata())
	if err != nil {
		t.Fatal(err)
	}
	adapter := raw.(*standardACPAdapter)
	home := filepath.Join(t.TempDir(), "bot-acp")
	if err := os.MkdirAll(filepath.Join(home, "."+strings.TrimPrefix(provider, "acp:")), 0o700); err != nil {
		t.Fatal(err)
	}
	session := standardTestSession(provider)
	session.AgentSessionID = "bot-native-startup-smoke"
	session.CWD = t.TempDir()
	session.PermissionModeID = policy.FullAccessMode
	session.Env = []string{"TUTTI_BOT_ACP_HOME=" + home}
	session.RuntimeContext = map[string]any{
		canonical.BotMemoryIsolationRuntimeContextKey: policy.MemoryIsolation,
		canonical.FixedToolAuthorityRuntimeContextKey: providerregistry.BotFullAccess,
	}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	events, err := adapter.Start(ctx, session)
	if err != nil {
		t.Fatalf("isolated native startup: %v", err)
	}
	session.ProviderSessionID = events[0].ProviderSessionID
	t.Cleanup(func() {
		if err := adapter.Close(context.WithoutCancel(t.Context()), session); err != nil {
			t.Errorf("close native ACP process: %v", err)
		}
	})
	t.Logf("native ACP Start succeeded in mode %q", adapter.sessionCurrentMode(session.AgentSessionID))
}
