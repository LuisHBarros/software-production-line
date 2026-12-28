package tui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// sheet is a long text in boxes. It draws only what is on the screen, because a list or a log can have many
// thousands of lines.
type sheet struct {
	width  int
	blocks []block
	starts []int // the line where each block starts
	height int
	boxes  []int // the line with the title of each box
}

// block is some lines that belong together.
type block struct {
	height int
	draw   func(chosen bool) []string
}

func (s *sheet) add(height int, draw func(chosen bool) []string) {
	s.blocks = append(s.blocks, block{height, draw})
	s.starts = append(s.starts, s.height)
	s.height += height
}

// box draws a box around the blocks that fill adds with the other functions.
func (s *sheet) box(title string, fill func()) {
	s.boxes = append(s.boxes, s.height)
	s.add(1, func(bool) []string { return []string{topOf(title, s.width)} })
	fill()
	s.add(1, func(bool) []string { return []string{bottomOf(s.width)} })
}

// item adds a block to a box, and returns its number. The lines fit in the inner width.
func (s *sheet) item(height int, draw func(chosen bool) []string) int {
	s.add(height, func(chosen bool) []string {
		lines := slices.Clone(draw(chosen))
		for i, line := range lines {
			lines[i] = sidesOf(line, s.width)
		}
		return lines
	})
	return len(s.blocks) - 1
}

func (s *sheet) lines(lines ...string) {
	if len(lines) > 0 {
		s.item(len(lines), func(bool) []string { return lines })
	}
}

// long adds lines of any length, which are ready to be shown. They are broken where they are drawn.
func (s *sheet) long(lines []string) {
	width := inner(s.width)
	for _, line := range lines {
		s.item(len(breaks(line, width))+1, func(bool) []string { return broken(line, width) })
	}
}

func broken(line string, width int) []string {
	var parts []string
	start := 0
	for _, end := range append(breaks(line, width), len(line)) {
		parts = append(parts, line[start:end])
		start = end
	}
	return parts
}

// changes adds a diff. Each line has its sign before it, and what does not fit goes on below its text.
func (s *sheet) changes(hunks []app.Hunk) {
	width := inner(s.width) - len("+ ")
	for _, hunk := range hunks {
		s.lines(styled(faint, app.Wrap(hunk.Heading(), inner(s.width)))...)
		for _, line := range hunk.Lines {
			text := line.Text + line.End()
			s.item(len(breaks(text, width))+1, func(bool) []string {
				parts := broken(text, width)
				for i, part := range parts {
					sign := " "
					if i == 0 {
						sign = line.Sign
					}
					parts[i] = signStyle(line.Sign).Render(sign) + " " + part
				}
				return parts
			})
		}
	}
}

// at is the block that has a line.
func (s *sheet) at(line int) int {
	i, found := slices.BinarySearch(s.starts, line)
	if !found {
		i--
	}
	return max(i, 0)
}

// view has the lines on a screen of this many rows, from the line top on. One of the blocks can be chosen.
func (s *sheet) view(top, rows, chosen int) string {
	var lines []string
	first := s.at(top)
	for i := first; i < len(s.blocks) && len(lines) < rows; i++ {
		drawn := s.blocks[i].draw(i == chosen)
		if i == first {
			drawn = drawn[top-s.starts[i]:]
		}
		lines = append(lines, drawn...)
	}
	lines = lines[:min(len(lines), rows)]
	return strings.Join(lines, "\n") + strings.Repeat("\n", rows-len(lines))
}

// lastTop is the first line of the last page.
func (s *sheet) lastTop(rows int) int { return max(s.height-rows, 0) }

// scrolled is the first line on a screen of this many rows after a key.
func (s *sheet) scrolled(offset, rows int, msg tea.KeyPressMsg) int {
	last := s.lastTop(rows)
	switch {
	case key.Matches(msg, upKey):
		offset--
	case key.Matches(msg, downKey):
		offset++
	case key.Matches(msg, pageUpKey):
		offset -= rows
	case key.Matches(msg, pageDownKey):
		offset += rows
	case key.Matches(msg, startKey):
		offset = 0
	case key.Matches(msg, endKey):
		offset = last
	case key.Matches(msg, nextHunkKey):
		offset = s.nextBox(offset)
	case key.Matches(msg, lastHunkKey):
		offset = s.lastBox(offset)
	}
	return min(max(offset, 0), last)
}

// nextBox is the line of the next title after a line, or the same line if there is none.
func (s *sheet) nextBox(line int) int {
	for _, box := range s.boxes {
		if box > line {
			return box
		}
	}
	return line
}

func (s *sheet) lastBox(line int) int {
	for _, box := range slices.Backward(s.boxes) {
		if box < line {
			return box
		}
	}
	return line
}
