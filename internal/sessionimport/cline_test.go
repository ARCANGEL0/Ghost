package sessionimport

import (
	"context"
	"path/filepath"
	"testing"
)

func TestClineImportByIDAndPrompt(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLINE_GLOBAL_STORAGE_DIR", root)
	id := "1777002178714"
	path := filepath.Join(root, "tasks", id, "api_conversation_history.json")
	writeSessionImportFixture(t, path, `[
		{"role":"user","content":[{"type":"text","text":"Repair the parser"}]},
		{"role":"assistant","content":[{"type":"thinking","thinking":"hidden"},{"type":"text","text":"Done"},{"type":"tool_use","id":"tool-1","name":"edit","input":{"path":"main.go"}}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"tool-1","content":"ok"}]}
	]`)

	for _, reference := range []string{id, "Repair"} {
		result, err := Import(context.Background(), "cline", reference, "")
		if err != nil {
			t.Fatalf("import by %q: %v", reference, err)
		}
		if result.Provider != "cline" || result.ID != id || result.Title != "Repair the parser" {
			t.Fatalf("unexpected result metadata: %#v", result)
		}
		if len(result.Messages) != 3 {
			t.Fatalf("want 3 messages, got %d", len(result.Messages))
		}
		if result.Messages[1].Text != "Done" || len(result.Messages[1].ToolCalls) != 1 {
			t.Fatalf("unexpected assistant message: %#v", result.Messages[1])
		}
		results := result.Messages[2].ToolResults
		if result.Messages[2].Role != "tool" || len(results) != 1 || results[0].Content != "ok" {
			t.Fatalf("unexpected tool result: %#v", result.Messages[2])
		}
	}
}
