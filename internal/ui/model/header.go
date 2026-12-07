package model

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/swadhinbiswas/ghost/internal/config"
	"github.com/swadhinbiswas/ghost/internal/csync"
	"github.com/swadhinbiswas/ghost/internal/fsext"
	"github.com/swadhinbiswas/ghost/internal/lsp"
	"github.com/swadhinbiswas/ghost/internal/session"
	"github.com/swadhinbiswas/ghost/internal/ui/common"
	"github.com/swadhinbiswas/ghost/internal/ui/styles"
)

const (
	headerDiag           = "╱"
	minHeaderDiags       = 3
	leftPadding          = 1
	rightPadding         = 1
	diagToDetailsSpacing = 1 // space between diagonal pattern and details section
)

type header struct {
	// cached compact logo
	compactLogo string

	com     *common.Common
	width   int
	compact bool
}

// newHeader creates a new header model.
func newHeader(com *common.Common) *header {
	h := &header{
		com: com,
	}
	t := com.Styles
	h.compactLogo = styles.ApplyBoldForegroundGrad(t, "GHOST", t.Secondary, t.Primary) + " "
	return h
}

// drawHeader draws the header for the given session.
func (h *header) drawHeader(
	scr uv.Screen,
	area uv.Rectangle,
	session *session.Session,
	compact bool,
	detailsOpen bool,
	width int,
) {
	t := h.com.Styles

	h.width = width
	h.compact = compact

	if session == nil || session.ID == "" || h.com.App == nil {
		return
	}

	if !compact {
		return
	}

	var b strings.Builder
	b.WriteString(h.compactLogo)

	availDetailWidth := width - leftPadding - rightPadding - lipgloss.Width(b.String()) - minHeaderDiags - diagToDetailsSpacing
	details := renderHeaderDetails(
		h.com,
		session,
		h.com.App.LSPManager.Clients(),
		detailsOpen,
		availDetailWidth,
	)

	remainingWidth := width -
		lipgloss.Width(b.String()) -
		lipgloss.Width(details) -
		leftPadding -
		rightPadding -
		diagToDetailsSpacing

	if remainingWidth > 0 {
		b.WriteString(t.Header.Diagonals.Render(
			strings.Repeat(headerDiag, max(minHeaderDiags, remainingWidth)),
		))
		b.WriteString(" ")
	}

	b.WriteString(details)

	view := uv.NewStyledString(
		t.Base.Padding(0, rightPadding, 0, leftPadding).Render(b.String()))
	view.Draw(scr, area)
}

// renderHeaderDetails renders the details section of the header.
func renderHeaderDetails(
	com *common.Common,
	session *session.Session,
	lspClients *csync.Map[string, *lsp.Client],
	detailsOpen bool,
	availWidth int,
) string {
	t := com.Styles

	var parts []string

	errorCount := 0
	for l := range lspClients.Seq() {
		errorCount += l.GetDiagnosticCounts().Error
	}

	if errorCount > 0 {
		parts = append(parts, t.LSP.ErrorDiagnostic.Render(fmt.Sprintf("%s%d", styles.LSPErrorIcon, errorCount)))
	}
	if session.Shared {
		parts = append(parts, t.Subtle.Render("shared"))
	}

	agentCfg := com.Config().Agents[config.AgentCoder]
	modelCfg, hasModel := com.Config().Models[agentCfg.Model]
	model := com.Config().GetModelByType(agentCfg.Model)
	modelName := modelCfg.Model
	if model != nil && model.Name != "" {
		modelName = model.Name
	}
	providerName := modelCfg.Provider
	if provider, ok := com.Config().Providers.Get(modelCfg.Provider); ok && provider.Name != "" {
		providerName = provider.Name
	}
	if !hasModel {
		modelName = "unknown"
		providerName = "unknown"
	}
	parts = append(parts,
		t.Header.WorkingDir.Render("Active model: ")+t.Header.Percentage.Render(modelName),
		t.Header.WorkingDir.Render("Provider: ")+t.Header.Percentage.Render(providerName),
	)

	modeName := "Action mode"
	if com.Config().Options != nil && com.Config().Options.TUI != nil && com.Config().Options.TUI.PlanMode {
		modeName = "Plan mode"
	} else if com.App != nil && com.App.Permissions != nil && com.App.Permissions.SkipRequests() {
		modeName = "Full auto"
	}
	parts = append(parts, t.Header.WorkingDir.Render("Mode: ")+t.Header.Percentage.Render(modeName))
	contextWindow := int64(0)
	if model != nil {
		contextWindow = model.ContextWindow
	}
	percentage := 0
	if contextWindow > 0 {
		percentage = int((float64(session.CompletionTokens+session.PromptTokens) / float64(contextWindow)) * 100)
	}
	parts = append(parts, t.Header.WorkingDir.Render("Context window: ")+t.Header.Percentage.Render(fmt.Sprintf("%d%%", percentage)))

	const keystroke = "ctrl+d"
	if detailsOpen {
		parts = append(parts, t.Header.Keystroke.Render(keystroke)+t.Header.KeystrokeTip.Render(" close"))
	} else {
		parts = append(parts, t.Header.Keystroke.Render(keystroke)+t.Header.KeystrokeTip.Render(" open "))
	}

	dot := t.Header.Separator.Render(" • ")
	metadata := strings.Join(parts, dot)
	metadata = dot + metadata

	const dirTrimLimit = 4
	cwd := fsext.DirTrim(fsext.PrettyPath(com.Store().WorkingDir()), dirTrimLimit)
	cwd = t.Header.WorkingDir.Render(cwd)

	result := cwd + metadata
	return ansi.Truncate(result, max(0, availWidth), "…")
}
