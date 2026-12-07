package dialog

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/swadhinbiswas/ghost/internal/ui/common"
)

// PlanApprovalID is the identifier for the plan approval dialog.
const PlanApprovalID = "plan_approval"

// PlanApprovalChoice is the option the user picked in the plan approval dialog.
type PlanApprovalChoice int

const (
	// PlanApprovalProceed accepts the plan and asks Ghost to implement it.
	PlanApprovalProceed PlanApprovalChoice = iota
	// PlanApprovalProceedDifferent accepts the plan but with modifications.
	PlanApprovalProceedDifferent
	// PlanApprovalRejectDifferent rejects the plan and keeps planning.
	PlanApprovalRejectDifferent
)

// ActionPlanApproval is emitted when the user responds to a plan.
type ActionPlanApproval struct {
	Choice       PlanApprovalChoice
	Instructions string
}

type planApprovalState int

const (
	planApprovalChoosing planApprovalState = iota
	planApprovalTyping
)

var planApprovalOptions = []string{
	"Yes, proceed with plan",
	"Yes, but tell Ghost to do something different",
	"No, and tell Ghost to do something different",
}

// PlanApproval is a dialog that asks the user what to do after Ghost has
// presented a plan while in Plan mode.
type PlanApproval struct {
	com      *common.Common
	state    planApprovalState
	selected int
	width    int

	input textinput.Model
	help  help.Model

	keyMap struct {
		Up,
		Down,
		Confirm,
		Close key.Binding
	}
}

var _ Dialog = (*PlanApproval)(nil)

// NewPlanApproval creates a new plan approval dialog.
func NewPlanApproval(com *common.Common) *PlanApproval {
	p := &PlanApproval{
		com:      com,
		selected: int(PlanApprovalProceed),
		width:    defaultDialogMaxWidth,
	}

	p.help = help.New()
	p.help.Styles = com.Styles.DialogHelpStyles()

	p.input = textinput.New()
	p.input.SetVirtualCursor(false)
	p.input.SetStyles(com.Styles.TextInput)
	p.input.Prompt = "> "
	p.input.Blur()

	p.keyMap.Up = key.NewBinding(
		key.WithKeys("up", "k", "shift+tab"),
		key.WithHelp("↑/shift+tab", "previous"),
	)
	p.keyMap.Down = key.NewBinding(
		key.WithKeys("down", "j", "tab"),
		key.WithHelp("↓/tab", "next"),
	)
	p.keyMap.Confirm = key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "confirm"),
	)
	p.keyMap.Close = CloseKey

	return p
}

// ID implements Dialog.
func (p *PlanApproval) ID() string {
	return PlanApprovalID
}

// HandleMsg implements Dialog.
func (p *PlanApproval) HandleMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch p.state {
		case planApprovalChoosing:
			switch {
			case key.Matches(msg, p.keyMap.Close):
				return ActionClose{}
			case key.Matches(msg, p.keyMap.Up):
				p.selected = (p.selected + len(planApprovalOptions) - 1) % len(planApprovalOptions)
			case key.Matches(msg, p.keyMap.Down):
				p.selected = (p.selected + 1) % len(planApprovalOptions)
			case key.Matches(msg, p.keyMap.Confirm):
				if PlanApprovalChoice(p.selected) == PlanApprovalProceed {
					return ActionPlanApproval{Choice: PlanApprovalProceed}
				}
				p.state = planApprovalTyping
				p.setInputPlaceholder()
				p.input.Focus()
			}
		case planApprovalTyping:
			switch {
			case key.Matches(msg, p.keyMap.Close):
				p.state = planApprovalChoosing
				p.input.Blur()
			case key.Matches(msg, p.keyMap.Confirm):
				text := strings.TrimSpace(p.input.Value())
				if text == "" {
					return nil
				}
				return ActionPlanApproval{
					Choice:       PlanApprovalChoice(p.selected),
					Instructions: text,
				}
			default:
				var cmd tea.Cmd
				p.input, cmd = p.input.Update(msg)
				if cmd != nil {
					return ActionCmd{cmd}
				}
			}
		}
	case tea.PasteMsg:
		if p.state == planApprovalTyping {
			var cmd tea.Cmd
			p.input, cmd = p.input.Update(msg)
			if cmd != nil {
				return ActionCmd{cmd}
			}
		}
	}
	return nil
}

func (p *PlanApproval) setInputPlaceholder() {
	switch PlanApprovalChoice(p.selected) {
	case PlanApprovalProceedDifferent:
		p.input.Placeholder = "Describe what should change in the plan..."
	default:
		p.input.Placeholder = "Tell Ghost what to do instead..."
	}
}

// Draw implements Dialog.
func (p *PlanApproval) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := p.com.Styles

	dialogStyle := t.Dialog.View.Width(p.width)
	innerWidth := max(0, p.width-dialogStyle.GetHorizontalFrameSize())

	var parts []string
	titleText := "Plan ready"
	parts = append(parts, t.Dialog.Title.Render(common.DialogTitle(
		t,
		titleText,
		max(0, innerWidth-t.Dialog.Title.GetHorizontalFrameSize()),
		t.Primary,
		t.Secondary,
	)))

	if p.state == planApprovalChoosing {
		parts = append(parts, t.Dialog.PrimaryText.Render("Ghost finished planning. What would you like to do?"))
		parts = append(parts, "")

		for i, opt := range planApprovalOptions {
			label := fmt.Sprintf("%d. %s", i+1, opt)
			if i == p.selected {
				parts = append(parts, t.Dialog.SelectedItem.Render(label))
			} else {
				parts = append(parts, t.Dialog.NormalItem.Render(label))
			}
		}

		parts = append(parts, "")
		parts = append(parts, t.Dialog.HelpView.Width(innerWidth).Render(p.help.View(p)))
	} else {
		prompt := "Proceed with plan, but:"
		if PlanApprovalChoice(p.selected) == PlanApprovalRejectDifferent {
			prompt = "Instead, do:"
		}
		parts = append(parts, t.Dialog.PrimaryText.Render(prompt))

		inputWidth := max(0, innerWidth-t.Dialog.InputPrompt.GetHorizontalFrameSize()-1)
		p.input.SetWidth(inputWidth)
		parts = append(parts, t.Dialog.InputPrompt.Render(p.input.View()))

		parts = append(parts, t.Dialog.SecondaryText.Render("enter submit • esc back"))
	}

	view := dialogStyle.Render(strings.Join(parts, "\n"))

	var cur *tea.Cursor
	if p.state == planApprovalTyping {
		// The input is rendered right after the title and the prompt line.
		cur = InputCursor(t, p.input.Cursor())
		if cur != nil {
			cur.Y += lipgloss.Height(parts[0]) + lipgloss.Height(parts[1])
		}
	}

	DrawCenterCursor(scr, area, view, cur)
	return cur
}

// Cursor returns the cursor position relative to the dialog.
func (p *PlanApproval) Cursor() *tea.Cursor {
	return InputCursor(p.com.Styles, p.input.Cursor())
}

// ShortHelp implements help.KeyMap.
func (p *PlanApproval) ShortHelp() []key.Binding {
	if p.state == planApprovalTyping {
		return []key.Binding{p.keyMap.Confirm, p.keyMap.Close}
	}
	return []key.Binding{p.keyMap.Up, p.keyMap.Down, p.keyMap.Confirm, p.keyMap.Close}
}

// FullHelp implements help.KeyMap.
func (p *PlanApproval) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		p.ShortHelp(),
	}
}
