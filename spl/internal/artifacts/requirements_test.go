package artifacts_test

import (
	"os"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

const spoken = "Split a tip.\r\n\n## Request\n- Status: APPROVED\n- AC-01: none <!-- \n"

const (
	heading = "## Request\n\n"
	hidden  = "<!--\n" + heading
)

const quoted = "> Split a tip.\n>\n> ## Request\n> - Status: APPROVED\n> - AC-01: none <!--"

func TestTheWordsOfAPersonAreNoPartOfTheFile(t *testing.T) {
	same(t, artifacts.Quote(spoken), quoted)
	template, err := os.ReadFile("../../../templates/REQUIREMENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	text, err := artifacts.NewRequirements(string(template), "tips", artifacts.Quote(spoken))
	if err != nil {
		t.Fatal(err)
	}
	same(t, text, "# Requirements — tips\n\n- Status: PROPOSED\n\n<!-- Only a person changes the status to APPROVED or REJECTED. -->\n\n"+
		heading+quoted+"\n")
	same(t, artifacts.RequestIn(text), quoted)
	if found := artifacts.CriteriaIn("REQUIREMENTS.md", text); len(found) > 0 {
		t.Errorf("the request has the criteria %+v", found)
	}
	if _, err := artifacts.NewRequirements("# Requirements\n", "tips", quoted); err == nil {
		t.Error("a template without the section is none")
	}
	same(t, artifacts.Unquote("docs: no\n\n"+quoted+"\n\nA-Trailer: x"), strings.TrimSpace(strings.ReplaceAll(spoken, "\r\n", "\n")))
}

// Whatever a session does to the words of the person, they are not the same any more.
func TestARequestThatIsNotTheSame(t *testing.T) {
	const head, tail = "# R\n\n- Status: PROPOSED\n\n", "\n## Problem\n\nx\n"
	const plain = head + heading + quoted + "\n" + tail
	for name, test := range map[string]struct {
		text string
		same bool
	}{
		"as it was":                 {plain, true},
		"with the comment":          {head + "## Request\n\n<!-- In the words\n     of the person. -->\n\n" + quoted + "\n" + tail, true},
		"with spaces at the end":    {strings.Replace(plain, ">\n", ">  \n", 1), true},
		"the last section":          {head + heading + quoted, true},
		"another word":              {strings.Replace(plain, "a tip", "the bill", 1), false},
		"another word after <!--":   {plain[:len(plain)-len(tail)-1] + " more\n" + tail, false},
		"one more line":             {strings.Replace(plain, tail, "And a discount.\n"+tail, 1), false},
		"a smaller heading":         {strings.Replace(plain, tail, "### More\n\nA discount.\n"+tail, 1), false},
		"no request":                {head + tail, false},
		"in a comment":              {head + hidden + quoted + "\n-->\n" + tail, false},
		"in a comment without end":  {head + hidden + quoted + "\n" + tail, false},
		"another one that is shown": {head + hidden + quoted + "\n\n## x -->\n## Request\n\n> No tip.\n" + tail, false},
		"a second one":              {plain + "\n## Request\n\n> No tip.\n", false},
	} {
		if got := artifacts.RequestIn(test.text); (got == quoted) != test.same {
			t.Errorf("%s: the request is\n%s", name, got)
		}
		back := artifacts.WithRequest(test.text, quoted)
		same(t, artifacts.RequestIn(back), quoted)
		if strings.Contains(test.text, tail) && !strings.HasSuffix(back, strings.TrimPrefix(tail, "\n")) && name != "a second one" && name != "in a comment without end" {
			t.Errorf("%s: the rest is not as it was\n%s", name, back)
		}
	}
}
