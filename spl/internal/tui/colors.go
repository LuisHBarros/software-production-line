package tui

import (
	"path"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// The colors of the code are those of the terminal, so that they fit its background. Red and green are
// only for what was removed and inserted.
var (
	plain       = lipgloss.NewStyle()
	codeKeyword = lipgloss.NewStyle().Foreground(lipgloss.Magenta)
	codeText    = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	codeNumber  = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
	codeName    = lipgloss.NewStyle().Foreground(lipgloss.BrightBlue)
	removed     = lipgloss.NewStyle().Foreground(lipgloss.Red)
	inserted    = lipgloss.NewStyle().Foreground(lipgloss.Green)
	marked      = lipgloss.NewStyle().Foreground(lipgloss.Black).Background(lipgloss.Yellow)
	markedHere  = lipgloss.NewStyle().Reverse(true)
)

// part is a piece of a line with one style. It starts where the one before ends.
type part struct {
	end   int
	style lipgloss.Style
}

// largest is how many bytes of a hunk get colors, because the app stands still meanwhile.
const largest = 200_000

// colorsOf has the parts of each line of a hunk. They are found when the hunk is first on the screen.
func (d *document) colorsOf(id hunkID) [][]part {
	parts, ok := d.colors[id]
	if !ok {
		file := d.files[id.file]
		lines := file.Hunks[id.hunk].Lines
		parts = make([][]part, len(lines))
		// Each version is code of its own. An unchanged line gets the colors of the new one.
		paint(file.Old, lines, "-", parts)
		paint(file.New, lines, "+", parts)
		d.colors[id] = parts
	}
	return parts
}

// paint finds the colors in the version of a file that has this sign.
func paint(name string, lines []app.Line, sign string, parts [][]part) {
	var numbers []int
	var code strings.Builder
	for i, line := range lines {
		if line.Sign == sign || line.Sign == " " {
			numbers = append(numbers, i)
			code.WriteString(line.Text + "\n")
		}
	}
	if code.Len() > largest {
		return
	}
	lexer := lexers.Match(path.Base(name))
	if lexer == nil {
		return
	}
	for i, line := range chroma.SplitTokensIntoLines(tokensOf(lexer, code.String())) {
		if i == len(numbers) {
			return
		}
		if colored, ok := partsOf(line, lines[numbers[i]].Text); ok {
			parts[numbers[i]] = colored
		}
	}
}

// tokensOf has none if the lexer fails, which it can also do with a panic. The text without colors is
// right too.
func tokensOf(lexer chroma.Lexer, code string) (tokens []chroma.Token) {
	defer func() {
		if recover() != nil {
			tokens = nil
		}
	}()
	next, err := lexer.Tokenise(&chroma.TokeniseOptions{State: "root"}, code)
	if err != nil {
		return nil
	}
	return next.Tokens()
}

// partsOf is false if a lexer changed the text.
func partsOf(tokens []chroma.Token, text string) (parts []part, ok bool) {
	end := 0
	for _, token := range tokens {
		value := strings.TrimSuffix(token.Value, "\n")
		if !strings.HasPrefix(text[end:], value) {
			return nil, false
		}
		end += len(value)
		parts = append(parts, part{end, styleOf(token.Type)})
	}
	return parts, true
}

func styleOf(token chroma.TokenType) lipgloss.Style {
	switch {
	case token.InCategory(chroma.Keyword), token == chroma.NameTag:
		return codeKeyword
	case token.InSubCategory(chroma.LiteralString):
		return codeText
	case token.InSubCategory(chroma.LiteralNumber):
		return codeNumber
	case token.InCategory(chroma.Comment):
		return faint
	case token.InSubCategory(chroma.NameFunction), token == chroma.NameClass, token == chroma.NameAttribute:
		return codeName
	case token.InCategory(chroma.Generic): // the headings of Markdown
		return bold
	}
	return plain
}
