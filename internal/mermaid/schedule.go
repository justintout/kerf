package mermaid

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// GanttSection groups tasks under a named band in a Gantt chart.
type GanttSection struct {
	Name string
}

// GanttTask is a single scheduled task or milestone in a Gantt chart.
type GanttTask struct {
	ID      string
	Label   string
	Section string
	Status  string // "", "done", "active", "crit", "milestone"
	Start   time.Time
	End     time.Time
}

// TimelinePeriod holds a time label and its events inside a timeline section.
type TimelinePeriod struct {
	Label  string
	Events []string
}

// TimelineSection groups chronological periods in a timeline diagram.
type TimelineSection struct {
	Name    string
	Periods []TimelinePeriod
}

func parseGantt(lines []string) (*Diagram, error) {
	d := &Diagram{Kind: KindGantt}
	curSection := ""
	seenSec := make(map[string]bool)

	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	hasExplicitDate := false
	endByID := make(map[string]time.Time)
	lastEnd := baseTime
	taskSeq := 0

	for _, line := range lines {
		low := strings.ToLower(line)
		switch {
		case strings.HasPrefix(low, "title ") || strings.HasPrefix(low, "title:"):
			d.Title = sanitizeLabel(strings.TrimPrefix(line[len("title"):], ":"))
			continue
		case strings.HasPrefix(low, "dateformat ") || strings.HasPrefix(low, "axisformat ") ||
			strings.HasPrefix(low, "excludes ") || strings.HasPrefix(low, "tickinterval ") ||
			strings.HasPrefix(low, "todaymarker ") || strings.HasPrefix(low, "weekday "):
			continue
		case strings.HasPrefix(low, "section "):
			curSection = sanitizeLabel(line[len("section "):])
			if !seenSec[curSection] {
				seenSec[curSection] = true
				d.GanttSections = append(d.GanttSections, GanttSection{Name: curSection})
			}
			continue
		}

		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		label := sanitizeLabel(line[:colon])
		metaRaw := strings.TrimSpace(line[colon+1:])
		if label == "" || metaRaw == "" {
			continue
		}

		parts := strings.Split(metaRaw, ",")
		var tokens []string
		for _, p := range parts {
			if t := strings.TrimSpace(p); t != "" {
				tokens = append(tokens, t)
			}
		}

		status := ""
		var rem []string
		for _, tok := range tokens {
			tl := strings.ToLower(tok)
			switch tl {
			case "milestone":
				status = "milestone"
			case "crit":
				if status != "milestone" {
					status = "crit"
				}
			case "active":
				if status == "" {
					status = "active"
				}
			case "done":
				if status == "" {
					status = "done"
				}
			default:
				rem = append(rem, tok)
			}
		}

		taskSeq++
		id := fmt.Sprintf("t%d", taskSeq)
		start := lastEnd
		end := start.Add(24 * time.Hour)

		// Interpret remaining tokens: [id], [start|after ...], [duration|endDate].
		var startTok, durTok string
		switch len(rem) {
		case 1:
			if dur, ok := parseGanttDuration(rem[0]); ok {
				end = start.Add(dur)
			} else if t, ok := parseGanttDate(rem[0]); ok {
				hasExplicitDate = true
				start = t
				end = start.Add(24 * time.Hour)
			}
		case 2:
			if isStartSpec(rem[0]) {
				startTok = rem[0]
				durTok = rem[1]
			} else {
				id = rem[0]
				durTok = rem[1]
			}
		default:
			if len(rem) >= 3 {
				id = rem[0]
				startTok = rem[1]
				durTok = rem[2]
			}
		}

		if startTok != "" {
			lowStart := strings.ToLower(startTok)
			if strings.HasPrefix(lowStart, "after ") {
				deps := strings.Fields(startTok[len("after "):])
				var best time.Time
				for _, dep := range deps {
					if dt, ok := endByID[dep]; ok && dt.After(best) {
						best = dt
					}
				}
				if !best.IsZero() {
					start = best
				}
			} else if t, ok := parseGanttDate(startTok); ok {
				hasExplicitDate = true
				start = t
			}
		}

		if durTok != "" {
			if dur, ok := parseGanttDuration(durTok); ok {
				end = start.Add(dur)
			} else if t, ok := parseGanttDate(durTok); ok {
				hasExplicitDate = true
				end = t
			}
		} else if status == "milestone" {
			end = start
		}

		if end.Before(start) {
			end = start.Add(24 * time.Hour)
		}
		if status == "milestone" {
			end = start
		}
		if !hasExplicitDate && len(d.GanttTasks) == 0 && start.IsZero() {
			start = baseTime
		}

		endByID[id] = end
		if end.After(lastEnd) || status != "milestone" {
			lastEnd = end
		}

		d.GanttTasks = append(d.GanttTasks, GanttTask{
			ID:      id,
			Label:   label,
			Section: curSection,
			Status:  status,
			Start:   start,
			End:     end,
		})
	}

	if len(d.GanttTasks) == 0 {
		return nil, fmt.Errorf("no gantt tasks found")
	}
	return d, nil
}

func isStartSpec(s string) bool {
	if strings.HasPrefix(strings.ToLower(s), "after ") {
		return true
	}
	_, ok := parseGanttDate(s)
	return ok
}

func parseGanttDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	layouts := []string{
		"2006-01-02",
		"2006-01-02 15:04",
		"2006/01/02",
		"2006-01",
		"01-02-2006",
	}
	for _, lay := range layouts {
		if t, err := time.Parse(lay, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func parseGanttDuration(s string) (time.Duration, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if len(s) < 2 {
		return 0, false
	}
	unit := s[len(s)-1]
	numStr := s[:len(s)-1]
	n, err := strconv.ParseFloat(numStr, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	switch unit {
	case 'd':
		return time.Duration(n * float64(24*time.Hour)), true
	case 'w':
		return time.Duration(n * float64(7*24*time.Hour)), true
	case 'h':
		return time.Duration(n * float64(time.Hour)), true
	case 'm':
		return time.Duration(n * float64(time.Minute)), true
	default:
		return 0, false
	}
}

func layoutGantt(d *Diagram) *Layout {
	minT := d.GanttTasks[0].Start
	maxT := d.GanttTasks[0].End
	for _, t := range d.GanttTasks[1:] {
		if t.Start.Before(minT) {
			minT = t.Start
		}
		if t.End.After(maxT) {
			maxT = t.End
		}
	}
	span := maxT.Sub(minT)
	if span <= 0 {
		span = 24 * time.Hour
	}

	const (
		pad      float32 = 20
		headerH  float32 = 28
		rowH     float32 = 30
		barH     float32 = 18
		chartW   float32 = 440
	)

	// Measure left label column width.
	maxLbl := 12
	for _, t := range d.GanttTasks {
		if n := len([]rune(t.Label)); n > maxLbl {
			maxLbl = n
		}
	}
	labelW := float32(maxLbl)*7.2 + 24
	if labelW < 130 {
		labelW = 130
	}
	if labelW > 220 {
		labelW = 220
	}

	chartX := pad + labelW
	out := &Layout{
		Kind:         KindGantt,
		Title:        d.Title,
		GanttHeaderY: pad + headerH,
		GanttChartX:  chartX,
	}

	// Build 5 evenly spaced time ticks.
	const tickCount = 5
	for i := 0; i <= tickCount; i++ {
		frac := float64(i) / float64(tickCount)
		tx := chartX + float32(frac)*chartW
		ts := minT.Add(time.Duration(frac * float64(span)))
		fmtStr := "Jan 02"
		if span < 48*time.Hour {
			fmtStr = "15:04"
		} else if span > 365*24*time.Hour {
			fmtStr = "2006-01"
		}
		out.GanttTicks = append(out.GanttTicks, PlacedGanttTick{
			X:     tx,
			Label: ts.Format(fmtStr),
		})
	}

	y := pad + headerH + 8
	prevSec := ""
	secIdx := -1
	for i, t := range d.GanttTasks {
		firstInSec := false
		if t.Section != "" && (i == 0 || t.Section != prevSec) {
			secIdx++
			firstInSec = true
			y += 20 // Section header row
		}
		prevSec = t.Section

		startFrac := float64(t.Start.Sub(minT)) / float64(span)
		endFrac := float64(t.End.Sub(minT)) / float64(span)
		bx := chartX + float32(startFrac)*chartW
		bw := float32(endFrac-startFrac) * chartW
		if t.Status == "milestone" {
			bw = barH
		} else if bw < 10 {
			bw = 10
		}
		by := y + (rowH-barH)/2

		out.GanttRows = append(out.GanttRows, PlacedGanttRow{
			Label:      t.Label,
			Section:    t.Section,
			Bar:        Rect{X: bx, Y: by, W: bw, H: barH},
			Status:     t.Status,
			RowY:       y,
			RowH:       rowH,
			SecIndex:   max(0, secIdx),
			FirstInSec: firstInSec,
		})
		y += rowH
	}

	out.Width = chartX + chartW + pad + 24
	out.Height = y + pad
	return out
}

func parseTimeline(lines []string) (*Diagram, error) {
	d := &Diagram{Kind: KindTimeline}
	ensureSection := func(name string) *TimelineSection {
		if len(d.TimelineSections) == 0 || (name != "" && d.TimelineSections[len(d.TimelineSections)-1].Name != name) {
			d.TimelineSections = append(d.TimelineSections, TimelineSection{Name: name})
		}
		return &d.TimelineSections[len(d.TimelineSections)-1]
	}

	var curSec *TimelineSection
	for _, line := range lines {
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "title ") || strings.HasPrefix(low, "title:") {
			d.Title = sanitizeLabel(strings.TrimPrefix(line[len("title"):], ":"))
			continue
		}
		if strings.HasPrefix(low, "section ") {
			curSec = ensureSection(sanitizeLabel(line[len("section "):]))
			continue
		}
		if curSec == nil {
			curSec = ensureSection("")
		}

		// Continuation line `: Event`
		if strings.HasPrefix(line, ":") {
			ev := sanitizeLabel(strings.TrimPrefix(line, ":"))
			if ev != "" && len(curSec.Periods) > 0 {
				last := &curSec.Periods[len(curSec.Periods)-1]
				last.Events = append(last.Events, ev)
			}
			continue
		}

		parts := strings.Split(line, ":")
		periodLbl := sanitizeLabel(parts[0])
		if periodLbl == "" {
			continue
		}
		var events []string
		for _, p := range parts[1:] {
			if ev := sanitizeLabel(p); ev != "" {
				events = append(events, ev)
			}
		}
		curSec.Periods = append(curSec.Periods, TimelinePeriod{
			Label:  periodLbl,
			Events: events,
		})
	}

	totalPeriods := 0
	for _, s := range d.TimelineSections {
		totalPeriods += len(s.Periods)
	}
	if totalPeriods == 0 {
		return nil, fmt.Errorf("no timeline periods found")
	}
	return d, nil
}

func layoutTimeline(d *Diagram) *Layout {
	const (
		pad       float32 = 24
		colW      float32 = 148
		colGap    float32 = 18
		periodH   float32 = 30
		eventGap  float32 = 10
		secHeadH  float32 = 24
	)

	hasSections := false
	for _, s := range d.TimelineSections {
		if s.Name != "" {
			hasSections = true
			break
		}
	}

	topY := pad
	if hasSections {
		topY += secHeadH
	}
	axisY := topY + periodH + 18

	out := &Layout{
		Kind:          KindTimeline,
		Title:         d.Title,
		TimelineAxisY: axisY,
	}

	x := pad
	maxY := axisY + 32
	for si, sec := range d.TimelineSections {
		for _, p := range sec.Periods {
			pBox := Rect{X: x, Y: topY, W: colW, H: periodH}
			col := PlacedTimelineCol{
				Section:   sec.Name,
				SecIndex:  si,
				Period:    p.Label,
				AxisPt:    Pt{X: x + colW/2, Y: axisY},
				PeriodBox: pBox,
			}
			ey := axisY + 20
			for _, ev := range p.Events {
				lines := int(math.Ceil(float64(len([]rune(ev))) / 18.0))
				if lines < 1 {
					lines = 1
				}
				if lines > 4 {
					lines = 4
				}
				eh := float32(lines)*16 + 14
				col.Events = append(col.Events, PlacedTimelineEvent{
					Rect: Rect{X: x, Y: ey, W: colW, H: eh},
					Text: ev,
				})
				ey += eh + eventGap
			}
			if ey > maxY {
				maxY = ey
			}
			out.TimelineCols = append(out.TimelineCols, col)
			x += colW + colGap
		}
	}

	out.Width = x - colGap + pad
	out.Height = maxY + pad
	return out
}
