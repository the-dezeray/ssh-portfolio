package terminal

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// Palette: deep midnight panels, ivory type and two restrained signals —
// mint for action and amber for emphasis.
const (
	colorBg      = "#070B14"
	colorPanel   = "#0C1322"
	colorPanel2  = "#111C30"
	colorField   = "#16243B"
	colorBorder  = "#24344F"
	colorText    = "#E8EEF7"
	colorMuted   = "#94A3B8"
	colorFaint   = "#64748B"
	colorAccent  = "#5EEAD4"
	colorAccent2 = "#FBBF24"
	colorBlue    = "#60A5FA"
	colorPink    = "#F472B6"
	colorGreen   = "#34D399"
	colorYellow  = "#FBBF24"
	colorRed     = "#FB7185"
	colorWhite   = "#F8FAFC"
)

// Styles contains every lipgloss style used by the interface. Keeping them in
// one value makes the model cheap to copy and keeps the view code readable.
type Styles struct {
	Card           lipgloss.Style
	Panel          lipgloss.Style
	Title          lipgloss.Style
	Subtitle       lipgloss.Style
	Muted          lipgloss.Style
	Faint          lipgloss.Style
	Accent         lipgloss.Style
	Accent2        lipgloss.Style
	Good           lipgloss.Style
	Warn           lipgloss.Style
	Bad            lipgloss.Style
	Header         lipgloss.Style
	Footer         lipgloss.Style
	Divider        lipgloss.Style
	Button         lipgloss.Style
	ButtonHint     lipgloss.Style
	Item           lipgloss.Style
	ItemDesc       lipgloss.Style
	Selected       lipgloss.Style
	SelDesc        lipgloss.Style
	Keycap         lipgloss.Style
	Key            lipgloss.Style
	Badge          lipgloss.Style
	BadgeMuted     lipgloss.Style
	InfoLabel      lipgloss.Style
	InfoValue      lipgloss.Style
	Label          lipgloss.Style
	Role           lipgloss.Style
	Notice         lipgloss.Style
	Field          lipgloss.Style
	FieldFocused   lipgloss.Style
	InputBox       lipgloss.Style
	InputBoxActive lipgloss.Style
}

// NewStyles builds the palette used by every screen.
func NewStyles() Styles {
	card := lipgloss.NewStyle().
		Background(lipgloss.Color(colorPanel)).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(colorBorder)).
		Padding(1, 2)

	panel := lipgloss.NewStyle().
		Background(lipgloss.Color(colorPanel2)).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(colorBorder)).
		Padding(0, 1)

	field := lipgloss.NewStyle().
		Background(lipgloss.Color(colorField)).
		Foreground(lipgloss.Color(colorMuted)).
		Padding(0, 1)

	fieldFocused := lipgloss.NewStyle().
		Background(lipgloss.Color(colorField)).
		Foreground(lipgloss.Color(colorWhite)).
		Bold(true).
		Padding(0, 1)

	inputBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(colorBorder)).
		Padding(0, 1)

	inputBoxActive := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(colorAccent)).
		Padding(0, 1)

	return Styles{
		Card:           card,
		Panel:          panel,
		Title:          lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorText)),
		Subtitle:       lipgloss.NewStyle().Foreground(lipgloss.Color(colorMuted)),
		Muted:          lipgloss.NewStyle().Foreground(lipgloss.Color(colorMuted)),
		Faint:          lipgloss.NewStyle().Foreground(lipgloss.Color(colorFaint)),
		Accent:         lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)),
		Accent2:        lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent2)),
		Good:           lipgloss.NewStyle().Foreground(lipgloss.Color(colorGreen)),
		Warn:           lipgloss.NewStyle().Foreground(lipgloss.Color(colorYellow)),
		Bad:            lipgloss.NewStyle().Foreground(lipgloss.Color(colorRed)),
		Header:         lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorText)),
		Footer:         lipgloss.NewStyle().Foreground(lipgloss.Color(colorFaint)),
		Divider:        lipgloss.NewStyle().Foreground(lipgloss.Color(colorBorder)),
		Button:         lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorBg)).Background(lipgloss.Color(colorAccent)).Padding(0, 2),
		ButtonHint:     lipgloss.NewStyle().Foreground(lipgloss.Color(colorMuted)),
		Item:           lipgloss.NewStyle().Foreground(lipgloss.Color(colorText)),
		ItemDesc:       lipgloss.NewStyle().Foreground(lipgloss.Color(colorMuted)),
		Selected:       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorWhite)).Background(lipgloss.Color("#16384A")),
		SelDesc:        lipgloss.NewStyle().Foreground(lipgloss.Color("#CBD5E1")),
		Keycap:         lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorBg)).Background(lipgloss.Color(colorMuted)).Padding(0, 1),
		Key:            lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorAccent)),
		Badge:          lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorBg)).Background(lipgloss.Color(colorAccent)).Padding(0, 1),
		BadgeMuted:     lipgloss.NewStyle().Foreground(lipgloss.Color(colorMuted)).Background(lipgloss.Color("#1E293B")).Padding(0, 1),
		InfoLabel:      lipgloss.NewStyle().Foreground(lipgloss.Color(colorFaint)),
		InfoValue:      lipgloss.NewStyle().Foreground(lipgloss.Color(colorText)),
		Label:          lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorFaint)),
		Role:           lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(colorAccent2)),
		Notice:         lipgloss.NewStyle().Foreground(lipgloss.Color(colorGreen)),
		Field:          field,
		FieldFocused:   fieldFocused,
		InputBox:       inputBox,
		InputBoxActive: inputBoxActive,
	}
}

// GradientText paints each rune with a colour interpolated between two hex
// colours. Each line restarts the gradient so multi-line headings stay
// readable. It is used for static fallbacks and decorative labels.
func GradientText(text, fromHex, toHex string) string {
	from := hexRGB(fromHex)
	to := hexRGB(toHex)
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		runes := []rune(line)
		if len(runes) == 0 {
			out = append(out, "")
			continue
		}
		var b strings.Builder
		for i, r := range runes {
			t := 0.0
			if len(runes) > 1 {
				t = float64(i) / float64(len(runes)-1)
			}
			c := [3]int{
				int(float64(from[0]) + (float64(to[0])-float64(from[0]))*t),
				int(float64(from[1]) + (float64(to[1])-float64(from[1]))*t),
				int(float64(from[2]) + (float64(to[2])-float64(from[2]))*t),
			}
			style := lipgloss.NewStyle().Foreground(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])))
			b.WriteString(style.Render(string(r)))
		}
		out = append(out, b.String())
	}
	return strings.Join(out, "\n")
}

// GradientBold is GradientText with a bold weight.
func GradientBold(text, fromHex, toHex string) string {
	return lipgloss.NewStyle().Bold(true).Render(GradientText(text, fromHex, toHex))
}

func hexRGB(hex string) [3]int {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return [3]int{255, 255, 255}
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return [3]int{255, 255, 255}
	}
	return [3]int{int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff)}
}

func centerLine(width int, s string) string {
	return lipgloss.PlaceHorizontal(width, lipgloss.Center, s)
}

func repeatRune(r rune, n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(string(r), n)
}
