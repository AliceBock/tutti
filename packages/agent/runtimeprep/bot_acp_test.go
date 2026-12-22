package runtimeprep

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestACPBotsPreparePrivateNativeStateWithoutGlobalMemory(t *testing.T) {
	source := t.TempDir()
	t.Setenv("HERMES_HOME", source)
	if err := os.WriteFile(filepath.Join(source, "config.yaml"), []byte("model:\n  default: fixture-model\n  provider: custom\nmemory:\n  provider: shared-fixture\nskills:\n  external_dirs: [shared-fixture]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "MEMORY.md"), []byte("private global fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, ".env"), []byte("OPENAI_API_KEY=fixture-token\nHERMES_HOME=shared-override\nMEM0_API_KEY=shared-memory-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	preparer := newTestPreparer(t.TempDir())
	prepare := func(id string) string {
		t.Helper()
		prepared, err := preparer.Prepare(t.Context(), PrepareInput{
			WorkspaceID: "ws", AgentSessionID: id, Provider: "acp:hermes", Cwd: t.TempDir(),
			BotACP: true, ExtensionRuntimePrep: hermesRuntimePrep(),
		})
		if err != nil {
			t.Fatal(err)
		}
		home := preparedEnvValue(prepared.Env, "HERMES_HOME")
		if home == "" || home == source {
			t.Fatalf("provider home was not isolated: %q", home)
		}
		config, err := os.ReadFile(filepath.Join(home, "config.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(config), "fixture-model") || strings.Contains(string(config), "shared-fixture") ||
			!strings.Contains(string(config), "memory_enabled: false") {
			t.Fatalf("Hermes config did not keep only the isolated model connection and memory policy: %s", config)
		}
		if _, err := os.Stat(filepath.Join(home, "MEMORY.md")); !os.IsNotExist(err) {
			t.Fatalf("unexpected access to global memory file: %v", err)
		}
		credentials, err := os.ReadFile(filepath.Join(home, ".env"))
		if err != nil || string(credentials) != "OPENAI_API_KEY=fixture-token\n" {
			t.Fatalf("isolated model credential was not provisioned or inherited extra settings: %q, %v", credentials, err)
		}
		return home
	}
	first := prepare("bot-a")
	if err := os.WriteFile(filepath.Join(first, "private-marker"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	second := prepare("bot-b")
	if _, err := os.Stat(filepath.Join(second, "private-marker")); !os.IsNotExist(err) {
		t.Fatalf("another discussion could access the first runtime state: %v", err)
	}
	if again := prepare("bot-a"); again != first {
		t.Fatalf("same discussion reopened %q rather than %q", again, first)
	}
}

func TestACPBotQoderUsesLoginFromNativeUserConfig(t *testing.T) {
	home, nativeCache := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", nativeCache)
	t.Setenv("XDG_CACHE_HOME", nativeCache)
	for dir, marker := range map[string]string{
		filepath.Join(home, ".qoder", ".auth"):       "native login",
		filepath.Join(nativeCache, "qoder", ".auth"): "unexpected cached login",
		filepath.Join(home, ".qoder", "memories"):    "private global memory",
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "user"), []byte(marker), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prepared, err := newTestPreparer(t.TempDir()).Prepare(t.Context(), PrepareInput{
		WorkspaceID: "ws", AgentSessionID: "bot-qoder", Provider: "acp:qoder", Cwd: t.TempDir(), BotACP: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(preparedEnvValue(prepared.Env, BotACPHomeEnv), ".qoder")
	if content, err := os.ReadFile(filepath.Join(state, ".auth", "user")); err != nil || string(content) != "native login" {
		t.Fatalf("isolated Qoder process did not get native login material: %q, %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(state, "memories")); !os.IsNotExist(err) {
		t.Fatalf("isolated Qoder process inherited personal memories: %v", err)
	}
}
