package terminal

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"terminalapp/internal/board"
	"terminalapp/internal/profile"
)

// chartPalette cycles through the accent colours for bars and chips.
var chartPalette = []string{
	"#5EEAD4", // mint
	"#FBBF24", // amber
	"#38BDF8", // sky
	"#F472B6", // pink
	"#A78BFA", // violet
	"#4ADE80", // green
}

// sparkRunes are the eight vertical block heights, bottom to top.
var sparkRunes = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

func chartColor(i int) string {
	if len(chartPalette) == 0 {
		return colorAccent
	}
	return chartPalette[wrap(i, len(chartPalette))]
}

func chartStyle(hex string, bold bool) lipgloss.Style {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(hex))
	if bold {
		style = style.Bold(true)
	}
	return style
}

// blendHex interpolates between two hex colours. t is clamped to [0, 1].
func blendHex(a, b string, t float64) string {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	ca, cb := hexRGB(a), hexRGB(b)
	c := [3]int{
		int(math.Round(float64(ca[0]) + (float64(cb[0])-float64(ca[0]))*t)),
		int(math.Round(float64(ca[1]) + (float64(cb[1])-float64(ca[1]))*t)),
		int(math.Round(float64(ca[2]) + (float64(cb[2])-float64(ca[2]))*t)),
	}
	return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
}

// dailyActivity counts messages per day for the last days days, oldest first.
// The final bucket is the day containing now, in now's location.
func dailyActivity(messages []board.Message, days int, now time.Time) []int {
	if days <= 0 {
		return nil
	}
	loc := now.Location()
	local := now.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -(days - 1))
	end := start.AddDate(0, 0, days)

	counts := make(map[string]int, len(messages))
	for _, msg := range messages {
		t := msg.CreatedAt.In(loc)
		if t.Before(start) || !t.Before(end) {
			continue
		}
		counts[t.Format("2006-01-02")]++
	}

	out := make([]int, days)
	for i := 0; i < days; i++ {
		out[i] = counts[start.AddDate(0, 0, i).Format("2006-01-02")]
	}
	return out
}

func sumInts(values []int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}

// stackCount is one technology aggregated across projects.
type stackCount struct {
	Name  string
	Count int
}

// stackFootprint counts each technology across the project stacks. Names are
// matched case-insensitively, and ties keep first-seen order.
func stackFootprint(projects []profile.Project) []stackCount {
	counts := map[string]int{}
	display := map[string]string{}
	var order []string

	for _, project := range projects {
		for _, raw := range project.Stack {
			name := strings.Join(strings.Fields(profile.Clean(raw)), " ")
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if _, seen := counts[key]; !seen {
				display[key] = name
				order = append(order, key)
			}
			counts[key]++
		}
	}

	out := make([]stackCount, 0, len(order))
	for _, key := range order {
		out = append(out, stackCount{Name: display[key], Count: counts[key]})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Count > out[j].Count
	})
	return out
}

// sparkline renders the last width values as coloured eighth-height blocks.
// Zero values sit on the baseline in a faint colour.
func sparkline(values []int, width int) string {
	if width < 1 || len(values) == 0 {
		return ""
	}
	if len(values) > width {
		values = values[len(values)-width:]
	}

	maxVal := 0
	for _, v := range values {
		if v > maxVal {
			maxVal = v
		}
	}

	var b strings.Builder
	for _, v := range values {
		level := 0
		color := colorFaint
		if maxVal > 0 && v > 0 {
			level = 1 + int(float64(v)/float64(maxVal)*6.999)
			if level > 7 {
				level = 7
			}
			t := float64(v) / float64(maxVal)
			switch {
			case t < 0.55:
				color = blendHex("#38BDF8", "#5EEAD4", t/0.55)
			default:
				color = blendHex("#5EEAD4", "#FBBF24", (t-0.55)/0.45)
			}
		}
		b.WriteString(chartStyle(color, false).Render(string(sparkRunes[level])))
	}
	return b.String()
}

// verticalBars renders values as coloured columns of the requested height. It
// returns the chart rows and an axis caption; every returned line fits within
// width cells. When there are more values than fit, the newest values are kept.
func verticalBars(values []int, width, height int) (rows []string, axis string) {
	if height < 1 {
		height = 1
	}
	if width < 1 {
		width = 1
	}
	if len(values) == 0 {
		values = []int{0}
	}

	barW, gap := 2, 1
	if len(values)*(barW+gap)-gap > width {
		barW = 1
	}
	for len(values) > 1 && len(values)*(barW+gap)-gap > width {
		values = values[1:]
	}
	days := len(values)
	chartW := days*(barW+gap) - gap

	maxVal, total := 0, 0
	for _, v := range values {
		total += v
		if v > maxVal {
			maxVal = v
		}
	}

	rows = make([]string, height)
	for r := 0; r < height; r++ {
		var b strings.Builder
		for i, v := range values {
			if i > 0 {
				b.WriteString(strings.Repeat(" ", gap))
			}
			level := 0
			if v > 0 && maxVal > 0 {
				eighths := int(float64(v)/float64(maxVal)*float64(height)*8 + 0.5)
				if eighths < 1 {
					eighths = 1
				}
				if eighths > height*8 {
					eighths = height * 8
				}
				fromBottom := height - 1 - r
				level = clamp(eighths-fromBottom*8, 0, 8)
			}
			if level == 0 {
				b.WriteString(strings.Repeat(" ", barW))
				continue
			}
			t := float64(v) / float64(maxVal)
			var color string
			switch {
			case t < 0.55:
				color = blendHex("#38BDF8", "#5EEAD4", t/0.55)
			default:
				color = blendHex("#5EEAD4", "#FBBF24", (t-0.55)/0.45)
			}
			cell := string(sparkRunes[level-1])
			b.WriteString(chartStyle(color, true).Render(strings.Repeat(cell, barW)))
		}
		rows[r] = b.String()
	}

	if total == 0 {
		// A quiet baseline keeps an empty chart readable as a chart.
		rows[height-1] = chartStyle(colorFaint, false).Render(strings.Repeat("·", chartW))
	}

	left := fmt.Sprintf("%dd ago", days)
	axisPlain := left
	if gapW := chartW - len(left) - len("today"); gapW >= 2 {
		axisPlain = left + strings.Repeat(" ", gapW) + "today"
	}
	axis = chartStyle(colorFaint, false).Render(truncateWidth(axisPlain, chartW))
	return rows, axis
}

// activityStrip renders a one-line "label  sparkline  N this week" summary.
func (m Model) activityStrip(width int, label string, labelStyle lipgloss.Style, messages []board.Message, days int) string {
	now := time.Now()
	week := sumInts(dailyActivity(messages, 7, now))
	labelStr := labelStyle.Render(label)
	labelW := displayWidth(labelStr)

	suffixPlain := fmt.Sprintf("%d this week", week)
	avail := width - labelW - 4 - len(suffixPlain)
	if avail >= 4 {
		d := min(days, avail)
		spark := sparkline(dailyActivity(messages, d, now), d)
		return labelStr + "  " + spark + "  " + m.styles.Faint.Render(suffixPlain)
	}

	avail = width - labelW - 2
	if avail >= 4 {
		d := min(days, avail)
		return labelStr + "  " + sparkline(dailyActivity(messages, d, now), d)
	}
	return labelStr
}

// boardActivityLabelRow is the full-width chart heading for the home screen.
func (m Model) boardActivityLabelRow(width int) string {
	messages := m.opts.Board.List()
	week := sumInts(dailyActivity(messages, 7, time.Now()))
	left := m.styles.Label.Render("BOARD ACTIVITY")
	right := m.styles.Faint.Render(fmt.Sprintf("%d %s this week", week, plural(week, "note", "notes")))
	return joinRow(left, right, width)
}

// boardChartLines returns the 14-day activity chart rows plus its axis line.
func (m Model) boardChartLines(width int, messages []board.Message, height int) []string {
	rows, axis := verticalBars(dailyActivity(messages, 14, time.Now()), width, height)
	out := make([]string, 0, len(rows)+1)
	out = append(out, rows...)
	out = append(out, axis)
	return out
}

// stackHeaderRow is the full-width heading for the stack footprint panel.
func (m Model) stackHeaderRow(width int, total int) string {
	left := m.styles.Label.Render("STACK FOOTPRINT")
	right := m.styles.Faint.Render(fmt.Sprintf("%d technologies", total))
	return joinRow(left, right, width)
}

func (m Model) stackBarRow(sc stackCount, idx, maxCount, labelW, barW int) string {
	label := m.styles.Item.Render(padRight(truncateWidth(sc.Name, labelW), labelW))
	filled := 1
	if maxCount > 0 {
		filled = int(math.Round(float64(sc.Count) / float64(maxCount) * float64(barW)))
	}
	if filled < 1 {
		filled = 1
	}
	if filled > barW {
		filled = barW
	}
	bar := chartStyle(chartColor(idx), false).Render(strings.Repeat("█", filled)) +
		m.styles.Faint.Render(strings.Repeat("░", barW-filled))
	count := m.styles.Faint.Render(fmt.Sprintf("%2d", sc.Count))
	return label + "  " + bar + " " + count
}

// stackBarLines renders up to maxBars horizontal bars sized to width.
func (m Model) stackBarLines(stacks []stackCount, maxBars, width int) []string {
	if len(stacks) == 0 || maxBars <= 0 || width < 12 {
		return nil
	}
	labelW := 8
	for _, sc := range stacks {
		if l := displayWidth(sc.Name); l > labelW {
			labelW = l
		}
	}
	labelW = clamp(labelW, 8, 14)
	barW := clamp(width-labelW-5, 6, 28)
	if labelW+barW+5 > width {
		labelW = max(4, width-barW-5)
	}
	if labelW < 1 {
		return nil
	}

	maxCount := stacks[0].Count
	n := min(maxBars, len(stacks))
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, m.stackBarRow(stacks[i], i, maxCount, labelW, barW))
	}
	return out
}

// stackMiniRow is the compact one-line stack summary for small terminals.
func (m Model) stackMiniRow(width int) string {
	stacks := stackFootprint(m.profile().Projects)
	label := m.styles.Accent2.Render("STACK")
	if len(stacks) == 0 {
		if width >= 24 {
			return label + "  " + m.styles.Faint.Render("no projects yet")
		}
		return label
	}

	var b strings.Builder
	b.WriteString(label)
	used := displayWidth(label)
	maxCount := stacks[0].Count
	const barW = 3

	for i, sc := range stacks {
		if i >= 4 {
			break
		}
		name := truncateWidth(sc.Name, 12)
		filled := int(math.Round(float64(sc.Count) / float64(maxCount) * float64(barW)))
		if filled < 1 {
			filled = 1
		}
		if filled > barW {
			filled = barW
		}
		bar := chartStyle(chartColor(i), false).Render(strings.Repeat("█", filled)) +
			m.styles.Faint.Render(strings.Repeat("░", barW-filled))
		count := fmt.Sprintf("%d", sc.Count)
		pieceW := displayWidth(name) + 1 + barW + 1 + len(count)
		if used+2+pieceW > width {
			break
		}
		b.WriteString("  ")
		b.WriteString(m.styles.Item.Render(name))
		b.WriteString(" ")
		b.WriteString(bar)
		b.WriteString(" ")
		b.WriteString(m.styles.Faint.Render(count))
		used += 2 + pieceW
	}
	return b.String()
}

// chipsRow renders coloured metric chips for the dashboard header.
func (m Model) chipsRow(width int) string {
	projects := len(m.profile().Projects)
	notes := m.opts.Board.Count()
	week := sumInts(dailyActivity(m.opts.Board.List(), 7, time.Now()))

	parts := []string{
		m.styles.Badge.Render(fmt.Sprintf("%d %s", projects, strings.ToUpper(plural(projects, "PROJECT", "PROJECTS")))),
		m.styles.BadgeWarm.Render(fmt.Sprintf("%d %s", notes, strings.ToUpper(plural(notes, "NOTE", "NOTES")))),
		m.styles.BadgeSky.Render(fmt.Sprintf("%d THIS WEEK", week)),
	}
	for len(parts) > 1 && displayWidth(strings.Join(parts, " ")) > width {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, " ")
}

// pulseDot returns the availability indicator, breathing through mint shades
// when motion is enabled and static otherwise.
func (m Model) pulseDot() string {
	if !m.motion {
		return m.styles.Good.Render("●")
	}
	shades := []string{"#5EEAD4", "#2DD4BF", "#14B8A6", "#2DD4BF"}
	return chartStyle(shades[wrap(m.pulsePhase, len(shades))], true).Render("●")
}

// skillBarRow renders one proficiency bar. width is the space available after
// the four-space indent; labelW is the fixed width of the skill column.
func (m Model) skillBarRow(skill string, level, labelW, width int) string {
	label := padRight(truncateWidth(skill, labelW), labelW)
	barW := width - labelW - 7
	if barW > 24 {
		barW = 24
	}
	if barW < 4 {
		barW = max(1, width-labelW-5)
	}
	filled := int(math.Round(float64(level) / 100 * float64(barW)))
	if filled < 1 && level > 0 {
		filled = 1
	}
	if filled > barW {
		filled = barW
	}

	var color string
	switch {
	case level >= 80:
		color = "#5EEAD4"
	case level >= 60:
		color = "#38BDF8"
	case level >= 40:
		color = "#FBBF24"
	default:
		color = "#F472B6"
	}
	bar := chartStyle(color, false).Render(strings.Repeat("█", filled)) +
		m.styles.Faint.Render(strings.Repeat("░", barW-filled))
	return "    " + m.styles.Item.Render(label) + " " + bar + " " + m.styles.Faint.Render(fmt.Sprintf("%3d", level))
}
