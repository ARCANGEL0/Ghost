package model

import (
	"context"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/swadhinbiswas/ghost/internal/config"
	"github.com/swadhinbiswas/ghost/internal/ui/util"
)

// AgentMode is the operating mode of the assistant, cycled with shift+tab.
type AgentMode int

const (
	// ModePlan is read-only exploration and planning.
	ModePlan AgentMode = iota
	// ModeAction allows edits and command execution with permission prompts.
	ModeAction
	// ModeFullAuto bypasses all permission prompts.
	ModeFullAuto
)

// String returns the human-readable name of the mode.
func (m AgentMode) String() string {
	switch m {
	case ModePlan:
		return "Plan mode"
	case ModeFullAuto:
		return "Full auto"
	default:
		return "Action mode"
	}
}

// isPlanMode reports whether Plan mode is currently enabled.
func (m *UI) isPlanMode() bool {
	cfg := m.com.Config()
	return cfg != nil && cfg.Options != nil && cfg.Options.TUI != nil && cfg.Options.TUI.PlanMode
}

// currentMode derives the active mode from the config store and permission
// service, which are the source of truth.
func (m *UI) currentMode() AgentMode {
	if m.isPlanMode() {
		return ModePlan
	}
	if m.com.App.Permissions != nil && m.com.App.Permissions.SkipRequests() {
		return ModeFullAuto
	}
	return ModeAction
}

// cycleMode advances Plan -> Action -> Full auto -> Plan and applies it.
func (m *UI) cycleMode() tea.Cmd {
	var next AgentMode
	switch m.currentMode() {
	case ModePlan:
		next = ModeAction
	case ModeAction:
		next = ModeFullAuto
	default:
		next = ModePlan
	}
	return m.applyMode(next)
}

// applyMode updates the in-memory config and permission service, refreshes the
// editor affordances, and reboots the agent so the new system prompt and tool
// set take effect immediately.
func (m *UI) applyMode(mode AgentMode) tea.Cmd {
	persist := m.applyModeState(mode)

	cmds := []tea.Cmd{util.CmdHandler(util.NewInfoMsg(mode.String() + " enabled"))}
	if persist != nil {
		cmds = append(cmds, persist)
	}
	if cmd := m.rebuildAgentCmd(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// applyModeState updates the in-memory mode flags without rebuilding the
// agent. It returns a command that persists the plan-mode flag to disk, or nil
// when there is no store. Callers that need to send a prompt immediately
// afterwards should sequence the returned command and rebuildAgentCmd before
// the send.
func (m *UI) applyModeState(mode AgentMode) tea.Cmd {
	cfg := m.com.Config()
	if cfg != nil && cfg.Options != nil {
		if cfg.Options.TUI == nil {
			cfg.Options.TUI = &config.TUIOptions{}
		}
		cfg.Options.TUI.PlanMode = mode == ModePlan
	}
	if m.com.App.Permissions != nil {
		m.com.App.Permissions.SetSkipRequests(mode == ModeFullAuto)
	}

	m.refreshEditorPrompt()
	m.refreshEditorPlaceholder()

	// Persist only the plan-mode flag; full auto is intentionally session-only.
	store := m.com.Store()
	if store == nil {
		return nil
	}
	planMode := mode == ModePlan
	return func() tea.Msg {
		if err := store.SetPlanMode(config.ScopeGlobal, planMode); err != nil {
			return util.InfoMsg{Type: util.InfoTypeError, Msg: err.Error()}
		}
		return nil
	}
}

// proceedWithPlan switches to Action mode and rebuilds the agent before
// sending the follow-up prompt, so the new tools and system prompt are ready
// for the implementing turn.
func (m *UI) proceedWithPlan(prompt string) tea.Cmd {
	seq := make([]tea.Cmd, 0, 3)
	if persist := m.applyModeState(ModeAction); persist != nil {
		seq = append(seq, persist)
	}
	if rebuild := m.rebuildAgentCmd(); rebuild != nil {
		seq = append(seq, rebuild)
	}
	seq = append(seq, m.sendMessage(prompt))
	return tea.Sequence(seq...)
}

// rebuildAgentCmd rebuilds the current agent's system prompt and tools so a
// mode switch takes effect before the next prompt is sent. The returned
// command completes only after the rebuild finishes, so it can be sequenced
// with a message send.
func (m *UI) rebuildAgentCmd() tea.Cmd {
	if m.com.App.AgentCoordinator == nil {
		return nil
	}
	return func() tea.Msg {
		if err := m.com.App.AgentCoordinator.ApplyMode(context.Background()); err != nil {
			return util.InfoMsg{Type: util.InfoTypeError, Msg: err.Error()}
		}
		return nil
	}
}

// refreshEditorPrompt points the textarea prompt at the active mode's style.
func (m *UI) refreshEditorPrompt() {
	switch m.currentMode() {
	case ModePlan:
		m.textarea.SetPromptFunc(4, m.planPromptFunc)
	case ModeFullAuto:
		m.textarea.SetPromptFunc(4, m.yoloPromptFunc)
	default:
		m.textarea.SetPromptFunc(4, m.normalPromptFunc)
	}
}

// refreshEditorPlaceholder updates the empty-editor hint for the active mode.
func (m *UI) refreshEditorPlaceholder() {
	if m.isAgentBusy() {
		m.textarea.Placeholder = m.workingPlaceholder
		return
	}
	switch m.currentMode() {
	case ModePlan:
		m.textarea.Placeholder = "Plan mode — describe what you want planned"
	case ModeFullAuto:
		m.textarea.Placeholder = "Full auto — Ghost runs without asking"
	default:
		m.textarea.Placeholder = m.readyPlaceholder
	}
}

// planPromptFunc returns the editor prompt style for Plan mode.
func (m *UI) planPromptFunc(info textarea.PromptInfo) string {
	t := m.com.Styles
	if info.LineNumber == 0 {
		if info.Focused {
			return t.EditorPromptPlanIconFocused.Render()
		}
		return t.EditorPromptPlanIconBlurred.Render()
	}
	if info.Focused {
		return t.EditorPromptPlanDotsFocused.Render()
	}
	return t.EditorPromptPlanDotsBlurred.Render()
}

// modeIndicator returns a styled, human-readable label for the active mode,
// suitable for the sidebar and header.
func (m *UI) modeIndicator() string {
	mode := m.currentMode()
	style := m.com.Styles.Muted
	switch mode {
	case ModePlan:
		style = lipgloss.NewStyle().Foreground(m.com.Styles.Primary).Bold(true)
	case ModeFullAuto:
		style = lipgloss.NewStyle().Foreground(m.com.Styles.Warning).Bold(true)
	}
	return style.Render(mode.String())
}
