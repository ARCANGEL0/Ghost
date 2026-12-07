package model

import (
	"testing"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/swadhinbiswas/ghost/internal/ui/attachments"
	"github.com/swadhinbiswas/ghost/internal/ui/dialog"
)

func TestEditorNavigationBindings(t *testing.T) {
	km := DefaultKeyMap()
	tests := []struct {
		name    string
		msg     tea.KeyPressMsg
		binding key.Binding
	}{
		{name: "page up history", msg: tea.KeyPressMsg{Code: tea.KeyPgUp}, binding: km.Editor.PageUp},
		{name: "page down history", msg: tea.KeyPressMsg{Code: tea.KeyPgDown}, binding: km.Editor.PageDown},
		{name: "ctrl end", msg: tea.KeyPressMsg{Code: tea.KeyEnd, Mod: tea.ModCtrl}, binding: km.Editor.MoveToEnd},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !key.Matches(tt.msg, tt.binding) {
				t.Fatalf("%q does not match its editor binding", tt.msg.String())
			}
		})
	}
}

func TestEditorPageKeysNavigateHistory(t *testing.T) {
	ui := newEditorNavigationTestUI()
	ui.textarea.SetValue("draft")
	ui.promptHistory.messages = []string{"recent", "older"}
	ui.promptHistory.index = -1

	ui.handleKeyPressMsg(tea.KeyPressMsg{Code: tea.KeyPgUp})
	if got := ui.textarea.Value(); got != "recent" {
		t.Fatalf("first PgUp: want recent, got %q", got)
	}
	ui.handleKeyPressMsg(tea.KeyPressMsg{Code: tea.KeyPgUp})
	if got := ui.textarea.Value(); got != "older" {
		t.Fatalf("second PgUp: want older, got %q", got)
	}
	ui.handleKeyPressMsg(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if got := ui.textarea.Value(); got != "recent" {
		t.Fatalf("first PgDown: want recent, got %q", got)
	}
	ui.handleKeyPressMsg(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if got := ui.textarea.Value(); got != "draft" {
		t.Fatalf("second PgDown: want draft, got %q", got)
	}
}

func TestEditorCtrlEndMovesToBottom(t *testing.T) {
	ui := newEditorNavigationTestUI()
	ui.textarea.SetValue("first\nsecond\nthird")
	ui.textarea.MoveToBegin()

	ui.handleKeyPressMsg(tea.KeyPressMsg{Code: tea.KeyEnd, Mod: tea.ModCtrl})
	if got, want := ui.textarea.Line(), ui.textarea.LineCount()-1; got != want {
		t.Fatalf("Ctrl+End line: want %d, got %d", want, got)
	}
	if !ui.isAtEditorEnd() {
		t.Fatal("Ctrl+End did not move to the end of the editor")
	}
}

func newEditorNavigationTestUI() *UI {
	ta := textarea.New()
	ta.CharLimit = -1
	ta.MinHeight = 1
	ta.MaxHeight = TextareaMaxHeight
	ta.Focus()
	return &UI{
		dialog:      dialog.NewOverlay(),
		attachments: attachments.New(nil, attachments.Keymap{}),
		status:      &Status{},
		keyMap:      DefaultKeyMap(),
		textarea:    ta,
		state:       uiLanding,
		focus:       uiFocusEditor,
	}
}
