package agentextension

import (
	"context"
	"strings"
	"testing"
)

func TestStreamRewindOutputDrainsDuringShutdown(t *testing.T) {
	terminal := strings.NewReader(strings.Repeat("output\n", 4096))
	done := make(chan struct{})
	close(done)

	streamRewindOutput(terminal, make(chan string), done)

	if unread := terminal.Len(); unread != 0 {
		t.Fatalf("stopped reading with %d bytes of terminal output left", unread)
	}
}

func TestOpenAntigravityRewindPickerDismissesStartupNotices(t *testing.T) {
	notices := 2
	screen := "esc to dismiss"
	picker := "Rewind Conversation (chat only)\nWorkspace and artifact files are left untouched.\n> (current)"
	send := func(key string) error {
		if key != "\x1b" {
			t.Fatalf("unexpected input %q while opening the picker", key)
		}
		switch {
		case notices > 0:
			notices--
			screen = "? for shortcuts"
		case screen == "press esc again to rewind":
			screen = picker
		case screen == picker:
			t.Fatal("Escape would close the open picker")
		default:
			screen = "press esc again to rewind"
		}
		return nil
	}
	wait := func(_ context.Context, markers ...string) error {
		for _, marker := range markers {
			if !strings.Contains(screen, marker) {
				return context.DeadlineExceeded
			}
		}
		return nil
	}

	if err := openAntigravityRewindPicker(t.Context(), send, wait); err != nil {
		t.Fatalf("open rewind picker: %v", err)
	}
	if screen != picker {
		t.Fatalf("chat-only picker did not open, got %q", screen)
	}
}
