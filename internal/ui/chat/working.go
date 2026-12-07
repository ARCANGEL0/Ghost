package chat

import (
	"fmt"
	"image/color"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/swadhinbiswas/ghost/internal/ui/styles"
)

var workingBrailleFrames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

func renderWorkingStatus(sty *styles.Styles, label string, elapsed time.Duration) string {
	separator := lipgloss.NewStyle().Foreground(sty.FgSubtle).Render("·")
	duration := lipgloss.NewStyle().Foreground(sty.FgSubtle).Render(formatWorkingDuration(elapsed))
	return fmt.Sprintf("%s %s %s", renderAnimatedStatus(sty, label, elapsed), separator, duration)
}

func renderAnimatedStatus(sty *styles.Styles, label string, elapsed time.Duration) string {
	frame := int(elapsed/(90*time.Millisecond)) % len(workingBrailleFrames)
	spinner := lipgloss.NewStyle().Foreground(sty.Primary).Bold(true).Render(string(workingBrailleFrames[frame]))
	return fmt.Sprintf("%s %s", spinner, shimmerWorkingLabel(label, sty.FgHalfMuted, sty.Primary, frame))
}

func shimmerWorkingLabel(label string, base, highlight color.Color, frame int) string {
	baseColor, baseOK := colorful.MakeColor(base)
	highlightColor, highlightOK := colorful.MakeColor(highlight)
	if !baseOK || !highlightOK {
		return lipgloss.NewStyle().Foreground(base).Render(label)
	}

	runes := []rune(label)
	position := frame % (len(runes) + 4)
	result := make([]rune, 0, len(runes))
	for i, r := range runes {
		distance := i - position + 2
		if distance < 0 {
			distance = -distance
		}
		intensity := 0.0
		if distance < 3 {
			intensity = (3 - float64(distance)) / 3
		}
		blended := baseColor.BlendLuv(highlightColor, intensity*0.85)
		result = append(result, []rune(lipgloss.NewStyle().Foreground(blended).Render(string(r)))...)
	}
	return string(result)
}

func formatWorkingDuration(elapsed time.Duration) string {
	if elapsed < 0 {
		elapsed = 0
	}
	seconds := int(elapsed / time.Second)
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
}
