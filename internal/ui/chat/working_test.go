package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/swadhinbiswas/ghost/internal/ui/styles"
)

func TestRenderWorkingStatus(t *testing.T) {
	sty := styles.DefaultStyles("GitHub Dark")
	first := ansi.Strip(renderWorkingStatus(&sty, "Working", 0))
	if !strings.Contains(first, "Working") || !strings.Contains(first, "· 0s") {
		t.Fatalf("unexpected status line: %q", first)
	}
	if strings.Contains(first, "(0s)") {
		t.Fatalf("status should use a compact timer: %q", first)
	}

	later := ansi.Strip(renderWorkingStatus(&sty, "Working", 90*time.Millisecond))
	if first == later {
		t.Fatal("spinner should advance between frames")
	}
	if !strings.Contains(ansi.Strip(renderWorkingStatus(&sty, "Thinking", 65*time.Second)), "1m 05s") {
		t.Fatal("elapsed time should include minutes")
	}
}
