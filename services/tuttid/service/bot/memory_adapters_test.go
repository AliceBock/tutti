package bot

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
)

func linkHermesTestDirectory(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd.exe", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("create test junction: %v (%s)", err, out)
		}
	} else if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestHermesMemoryAcceptsStateAncestorButRejectsScopeLinks(t *testing.T) {
	base := t.TempDir()
	realState, linkedState := filepath.Join(base, "data"), filepath.Join(base, "linked-data")
	realHome := filepath.Join(realState, hermesMemoryDirectory, "scope")
	memory := filepath.Join(realHome, "memories")
	if err := os.MkdirAll(memory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(memory, "MEMORY.md"), []byte("allowed memory"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkHermesTestDirectory(t, realState, linkedState)
	scope := bot.Scope{WorkspaceID: "ws", Kind: "independent"}
	notes, err := readHermesMemory(linkedState, "scope", scope)
	if err != nil || len(notes) != 1 || notes[0].Text != "allowed memory" {
		t.Errorf("state ancestor link: %#v %v", notes, err)
	}
	neighbor := filepath.Join(realState, hermesMemoryDirectory, "neighbor")
	linkHermesTestDirectory(t, realHome, neighbor)
	if notes, err := readHermesMemory(realState, "neighbor", scope); err == nil || len(notes) != 0 {
		t.Errorf("scope link was followed: %#v %v", notes, err)
	}
	other := filepath.Join(realState, hermesMemoryDirectory, "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	linkHermesTestDirectory(t, memory, filepath.Join(other, "memories"))
	if notes, err := readHermesMemory(realState, "other", scope); err == nil || len(notes) != 0 {
		t.Errorf("memory directory escaped scope: %#v %v", notes, err)
	}
}
