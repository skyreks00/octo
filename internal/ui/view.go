package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/swilmus/octo/internal/daily"
	"github.com/swilmus/octo/internal/engine"
	"github.com/swilmus/octo/internal/progress"
	"github.com/swilmus/octo/internal/settings"
)

// En dessous de cette largeur, l'interface passe sur une seule colonne.
const twoColumnsMin = 80

func (m *Model) twoColumns() bool { return m.width >= twoColumnsMin }

func (m *Model) leftWidth() int {
	if !m.twoColumns() {
		return m.width
	}
	return m.width * 3 / 5
}

func (m *Model) rightWidth() int { return m.width - m.leftWidth() - 3 }

// showMascot : Octo s'installe en bas à droite, sous les objectifs, si la
// place le permet.
func (m *Model) showMascot() bool {
	return m.cfg.Mascot != settings.NoMascot && !m.menu && m.twoColumns() &&
		m.rightWidth() >= MascotWidth+23 && m.bodyHeight() >= MascotHeight+5
}

// withPet installe Octo en bas à droite de la colonne lines (width × h),
// sa bulle à sa gauche.
func (m *Model) withPet(lines []string, width, h int) []string {
	lines = fit(lines, width, h)
	start := h - MascotHeight
	need := 0 // largeur du texte à côté d'Octo (indice)
	for _, l := range lines[start:] {
		need = max(need, ansi.StringWidth(strings.TrimRight(l, " ")))
	}
	mood := "open"
	if m.solved {
		mood = "happy"
	}
	art := m.pet.lines(mood)
	room := width - 1 - MascotWidth // une colonne de marge à droite
	bub := bubble(m.pet.saying(), min(room-1, max(28, room-1-min(need, width/2))), "right")
	bw := 0
	for _, b := range bub {
		bw = max(bw, ansi.StringWidth(b))
	}
	off := max(0, (MascotHeight-len(bub))/2)
	for i, a := range art {
		corner := strings.Repeat(" ", bw) + a
		if j := i - off; j >= 0 && j < len(bub) {
			corner = bub[j] + strings.Repeat(" ", bw-ansi.StringWidth(bub[j])) + a
		}
		avail := width - 1 - ansi.StringWidth(corner) - 1
		left := ansi.Truncate(strings.TrimRight(lines[start+i], " "), max(0, avail), "…")
		lines[start+i] = left + strings.Repeat(" ", max(0, width-1-ansi.StringWidth(left)-ansi.StringWidth(corner))) + corner
	}
	return lines
}

func (m *Model) bodyHeight() int {
	if h := m.height - 2; h > 0 {
		return h
	}
	return 0
}

// layout dimensionne la zone de cours défilable.
func (m *Model) layout() {
	m.vp.Width = m.leftWidth()
	h := m.bodyHeight()
	if !m.twoColumns() {
		h -= len(m.objectiveLines(m.width))
	}
	if h < 1 {
		h = 1
	}
	m.vp.Height = h
}

// View dessine l'interface.
func (m *Model) View() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	var body []string
	switch {
	case m.menu:
		body = fit(m.menuLines(), m.width, m.bodyHeight())
	case m.twoColumns():
		left := fit(strings.Split(m.vp.View(), "\n"), m.leftWidth(), m.bodyHeight())
		h := m.bodyHeight()
		rw := m.rightWidth()
		right := m.headLines(rw)
		// Octo s'installe en bas à droite, sous les objectifs, s'ils lui
		// laissent la place (une ligne vide au-dessus).
		if m.showMascot() && len(right)+1 <= h-MascotHeight {
			right = m.withPet(right, rw, h)
			m.pet.place(m.leftWidth()+3+rw-1-MascotWidth, 1+h-MascotHeight)
		} else {
			m.pet.placed = false
		}
		right = fit(right, rw, h)
		sep := sDim.Render(" │ ")
		for i := range left {
			body = append(body, left[i]+sep+right[i])
		}
	default:
		m.layout()
		lines := append(m.objectiveLines(m.width), strings.Split(m.vp.View(), "\n")...)
		body = fit(lines, m.width, m.bodyHeight())
	}
	out := append([]string{m.header()}, body...)
	out = append(out, m.footer())
	return paint(strings.Join(fit(out, m.width, m.height), "\n"))
}

func (m *Model) header() string {
	if m.cfg.Daily != nil {
		return m.dailyHeader()
	}
	l := m.lesson()
	if c := m.cfg.Community; c != nil {
		left := sTitle.Render(" Octo ") + sDim.Render(tr(m.lang, "community")+" │ ") + sTitle.Render(l.Title)
		right := ""
		if c.Challenge.Author != "" {
			right = sDim.Render("@"+c.Challenge.Author) + " "
		}
		return spread(left, right, m.width)
	}
	mod := ""
	if mm := m.cfg.Course.Module(l.Module); mm != nil {
		mod = fmt.Sprintf(tr(m.lang, "module"), mm.Number, mm.Title)
	}
	left := sTitle.Render(" Octo ") + sDim.Render(mod+" │ ") +
		sTitle.Render(fmt.Sprintf(tr(m.lang, "lesson"), m.idx+1, len(m.ids), l.Title))
	xp := m.cfg.Progress.TotalXP()
	level, into, need := progress.Level(xp)
	streak := m.cfg.Progress.CurrentStreak(time.Now())
	flame := sDim.Render(fmt.Sprintf("🔥%d", streak))
	if streak > 0 {
		flame = sWarn.Render(fmt.Sprintf("🔥%d", streak))
	}
	right := flame + sDim.Render(" · ") + sTitle.Render(fmt.Sprintf(tr(m.lang, "level"), level)) + " " +
		bar(into, need, 8) + sDim.Render(fmt.Sprintf(" %d XP ", xp))
	return spread(left, right, m.width)
}

// dailyHeader : numéro du défi, chrono et série de défis réussis.
func (m *Model) dailyHeader() string {
	c, d := m.cfg.Daily.Challenge, m.daily()
	left := sTitle.Render(" Octo ") + sDim.Render(fmt.Sprintf(tr(m.lang, "daily"), c.Number)+" │ ") + sTitle.Render(c.Lesson.Title)
	clock := sWarn.Render(daily.Duration(d.Elapsed(time.Now())))
	if d.Solved() {
		clock = sOKBold.Render(daily.Duration(d.Secs)) + " " + starsStyled(d.Stars)
	}
	streak := m.cfg.Progress.DailyStreak(c.Number)
	flame := sDim.Render(fmt.Sprintf("🔥%d", streak))
	if streak > 0 {
		flame = sWarn.Render(fmt.Sprintf("🔥%d", streak))
	}
	ranked := sDim.Render(tr(m.lang, "unranked"))
	if d.Ranked() {
		ranked = sOK.Render(tr(m.lang, "ranked"))
	}
	return spread(left, clock+sDim.Render(" · ")+ranked+sDim.Render(" · ")+flame+" ", m.width)
}

func (m *Model) footer() string {
	if m.flash != "" {
		style := sWarn
		if strings.HasPrefix(m.flash, "✔") {
			style = sOKBold
		}
		return " " + style.Render(m.flash)
	}
	k := func(key, label string) string { return sKey.Render(key) + " " + sDim.Render(tr(m.lang, label)) }
	parts := []string{k("F1", "key_hint"), k("F2", "key_next"), k("F3", "key_menu"), k("F4", "key_reset"),
		k("⇧↑↓", "key_scroll"), k("F10", "key_quit")}
	if m.single() {
		parts = []string{k("F1", "key_hint"), k("F4", "key_reset"), k("⇧↑↓", "key_scroll"), k("F10", "key_quit")}
	}
	if m.focused && m.cfg.Tmux != nil {
		parts = append(parts, k("Échap", "key_back"))
	}
	left := " " + strings.Join(parts, sDim.Render("  "))
	if m.solved {
		bar := tr(m.lang, "solved_bar")
		if m.cfg.Daily != nil {
			bar = tr(m.lang, "daily_bar")
		}
		return spread(left, sOKBold.Render(bar)+" ", m.width)
	}
	if !m.menu && m.vp.TotalLineCount() > m.vp.Height && !m.vp.AtBottom() {
		return spread(left, sWarn.Render(fmt.Sprintf(tr(m.lang, "more"), int(m.vp.ScrollPercent()*100)))+" ", m.width)
	}
	return left
}

// objectiveLines liste les objectifs avec leur case.
func (m *Model) objectiveLines(width int) []string {
	lines := []string{sTitle.Render(tr(m.lang, "objectives"))}
	shown := map[string]bool{}
	for i, o := range m.lesson().Objectives {
		mark, text := sDim.Render("○"), wrapText(o.Text, width-2, lipgloss.NewStyle(), sCode)
		if i < len(m.results) && m.results[i].OK {
			mark, text = sOK.Render("✔"), wrapText(o.Text, width-2, sOK, sOK)
		}
		for j, l := range text {
			if j == 0 {
				lines = append(lines, mark+" "+l)
			} else {
				lines = append(lines, "  "+l)
			}
		}
		if i < len(m.results) && m.results[i].Near != nil && !shown[m.nearText(m.results[i].Near)] {
			shown[m.nearText(m.results[i].Near)] = true // un même conseil, une seule fois
			for j, l := range wrapText(m.nearText(m.results[i].Near), width-4, sWarn, sWarn) {
				prefix := "    "
				if j == 0 {
					prefix = sWarn.Render("  ↳ ")
				}
				lines = append(lines, prefix+l)
			}
		}
	}
	return lines
}

// nearText explique un objectif presque atteint.
func (m *Model) nearText(n *engine.NearMiss) string {
	args := make([]any, len(n.Args))
	for i, a := range n.Args {
		args[i] = a
	}
	return fmt.Sprintf(tr(m.lang, "near_"+n.Code), args...)
}

// headLines : le haut de la colonne de droite, objectifs et indice.
func (m *Model) headLines(width int) []string {
	lines := m.objectiveLines(width)
	if m.busy {
		lines = append(lines, "", sDim.Render(tr(m.lang, "preparing")))
	}
	l := m.lesson()
	if m.hints > 0 && !l.NoHints {
		lines = append(lines, "", sWarn.Render(fmt.Sprintf(tr(m.lang, "hint"), m.hints, len(l.Hints))))
		lines = append(lines, wrapText(l.Hints[m.hints-1], width, lipgloss.NewStyle(), sCode)...)
	}
	return lines
}

// menuLines liste les modules et leçons, avec le curseur.
func (m *Model) menuLines() []string {
	lines := []string{sTitle.Render(" " + tr(m.lang, "menu_title"))}
	cursorLine := 0
	for _, mod := range m.cfg.Course.Modules {
		done := 0
		for _, l := range mod.Lessons {
			if m.cfg.Progress.Done(l.ID) {
				done++
			}
		}
		lines = append(lines, sDim.Render(fmt.Sprintf(" "+tr(m.lang, "module")+"  %d/%d", mod.Number, mod.Title, done, len(mod.Lessons))))
		for _, l := range mod.Lessons {
			i := m.cfg.Course.Index(l.ID)
			var mark string
			switch {
			case m.cfg.Progress.Done(l.ID):
				mark = starsStyled(m.cfg.Progress.Stars(l.ID))
			case i == m.idx:
				mark = sTitle.Render(" ▸ ")
			default:
				mark = sDim.Render(" ○ ")
			}
			text := fmt.Sprintf("%d. %s", l.Number, l.Title)
			line := "   " + mark + " " + text
			if i == m.menuCursor {
				line = "   " + mark + " " + sCursor.Render(ansi.Strip(text))
				cursorLine = len(lines)
			}
			lines = append(lines, line)
		}
	}
	// Fait défiler la liste pour garder le curseur visible.
	if h := m.bodyHeight(); len(lines) > h && cursorLine >= h-1 {
		start := cursorLine - h + 2
		lines = append(lines[:1], lines[start:]...)
	}
	return lines
}
