package sessionimport

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCursorImportByIDAndTitle(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CURSOR_HOME", root)
	id := "eac3dc2f-115a-4fec-a341-4ed3c7734566"
	transcript := filepath.Join(root, "projects", "project", "agent-transcripts", id, id+".jsonl")
	writeSessionImportFixture(t, transcript, ""+
		"{\"role\":\"user\",\"message\":{\"content\":[{\"type\":\"text\",\"text\":\"Fix the importer\"}]}}\n"+
		"{\"role\":\"assistant\",\"message\":{\"content\":[{\"type\":\"text\",\"text\":\"I will inspect it.\"},{\"type\":\"tool_use\",\"name\":\"read_file\",\"input\":{\"path\":\"main.go\"}}]}}\n"+
		"{\"role\":\"user\",\"message\":{\"content\":[{\"type\":\"tool_result\",\"tool_use_id\":\"cursor-2-1\",\"content\":[{\"type\":\"text\",\"text\":\"file contents\"}]}]}}\n"+
		"{\"type\":\"turn_ended\",\"status\":\"completed\"}\n")
	writeSessionImportFixture(t, filepath.Join(root, "chats", "workspace", id, "meta.json"), `{"title":"Cursor Import Test"}`)

	for _, reference := range []string{id, "Import Test"} {
		result, err := Import(context.Background(), "cursor", reference, "")
		if err != nil {
			t.Fatalf("import by %q: %v", reference, err)
		}
		if result.Provider != "cursor" || result.ID != id || result.Title != "Cursor Import Test" {
			t.Fatalf("unexpected result metadata: %#v", result)
		}
		if len(result.Messages) != 3 {
			t.Fatalf("want 3 messages, got %d", len(result.Messages))
		}
		if result.Messages[0].Role != "user" || result.Messages[0].Text != "Fix the importer" {
			t.Fatalf("unexpected user message: %#v", result.Messages[0])
		}
		calls := result.Messages[1].ToolCalls
		if len(calls) != 1 || calls[0].ID == "" || calls[0].Name != "read_file" {
			t.Fatalf("unexpected tool calls: %#v", calls)
		}
		if result.Messages[2].Role != "tool" || len(result.Messages[2].ToolResults) != 1 {
			t.Fatalf("unexpected tool result: %#v", result.Messages[2])
		}
	}
}

func writeSessionImportFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
