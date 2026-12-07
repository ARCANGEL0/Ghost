//go:build linux && !arm && !386 && !ios && !android

package model

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/swadhinbiswas/ghost/internal/message"
	"github.com/swadhinbiswas/ghost/internal/ui/attachments"
)

func installFakeWLPaste(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "wl-paste")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
}

func TestReadWaylandClipboardImage(t *testing.T) {
	installFakeWLPaste(t, "#!/bin/sh\nprintf '%s' \"$*\" > \"$WL_PASTE_ARGS\"\nprintf '\\211PNG\\r\\n\\032\\n'\n")
	argsFile := filepath.Join(t.TempDir(), "args")
	t.Setenv("WL_PASTE_ARGS", argsFile)

	data, err := readClipboard(clipboardFormatImage)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("unexpected clipboard data: %v", data)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(args) != "--no-newline --type image/png" {
		t.Fatalf("unexpected wl-paste arguments: %q", args)
	}
}

func TestPasteImageFromClipboard(t *testing.T) {
	installFakeWLPaste(t, "#!/bin/sh\nprintf '\\211PNG\\r\\n\\032\\n'\n")
	ui := &UI{attachments: attachments.New(nil, attachments.Keymap{})}
	msg := ui.pasteImageFromClipboard()
	attachment, ok := msg.(message.Attachment)
	if !ok {
		t.Fatalf("expected an image attachment, got %T", msg)
	}
	if attachment.MimeType != "image/png" || len(attachment.Content) == 0 {
		t.Fatalf("invalid image attachment: %#v", attachment)
	}
}

func TestPasteImageFromClipboardIgnoresEmptyData(t *testing.T) {
	installFakeWLPaste(t, "#!/bin/sh\nexit 0\n")
	ui := &UI{attachments: attachments.New(nil, attachments.Keymap{})}
	if msg := ui.pasteImageFromClipboard(); msg != nil {
		t.Fatalf("expected no attachment, got %#v", msg)
	}
}
