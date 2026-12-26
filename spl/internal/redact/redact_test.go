package redact_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
)

// No secret here is real. Those that look like one are put together when a test runs, so that no scanner
// takes them for one.

// madeUp is a prefix with this many more characters.
func madeUp(prefix string, length int) string {
	return prefix + strings.Repeat("MADE0UP1", length/8+1)[:length]
}

// key is a private key block with this many lines.
func key(kind string, lines int) string {
	return "-----BEGIN " + kind + "-----\n" + strings.Repeat(madeUp("", 64)+"\n", lines) + "MADEUP==\n-----END " + kind + "-----"
}

const (
	private = "PRIVATE " + "KEY"
	plain   = "made-up-value-1"
	special = `made$1 up"\+/&(.*)[é]%'`
)

func expect(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n%q\nwant:\n%q", name, got, want)
	}
}

func TestTheValuesOfVariables(t *testing.T) {
	for name, hidden := range map[string]bool{
		"DEPLOY_TOKEN": true, "SECRET": true, "MY_KEY_2": true, "DB_PASSWORD": true, "npm_token": true, "ApiKey": true,
		"HOME": false, "PASS": false, "DATABASE_URL": false,
	} {
		want := "it is made-up-value-1."
		if hidden {
			want = "it is [redacted]."
		}
		expect(t, name, redact.New([]string{"A=b", name + "=" + plain}).Text("it is made-up-value-1."), want)
	}
	// What has no name or no value says nothing.
	expect(t, "strange entries", redact.New([]string{"", "KEY", "KEY=", "=KEY=x", "=" + plain}).Text("KEY=x "+plain), "KEY=x "+plain)
}

func TestAShortValueHidesOnlyWholeWords(t *testing.T) {
	for _, test := range []struct{ value, text, want string }{
		{"a", "a banana", "a banana"},
		{"abc", "abc", "abc"},
		{"   ", "a    b", "a    b"},
		{"make", "make, remake, makes, make_it and 'make'", "[redacted], remake, makes, [redacted]_it and '[redacted]'"},
		{"hunter2", `{"p":"a\nhunter2"} %3Dhunter2 hunter22 ` + "\x1b[31mhunter2\x1b[0m",
			`{"p":"a\n[redacted]"} %3D[redacted] hunter22 ` + "\x1b[31m[redacted]\x1b[0m"},
		// Settings like TOKENIZERS_PARALLELISM=false would spoil every log.
		{"false", "true or false", "true or false"},
		{"True", "True", "True"},
		{"password", "mypasswords", "my[redacted]s"},
	} {
		expect(t, test.value, redact.New([]string{"X_KEY=" + test.value}).Text(test.text), test.want)
	}
}

// Many programs take a password right after a flag with one letter.
func TestAShortValueAfterAFlag(t *testing.T) {
	hidden := redact.New([]string{"DB_PASSWORD=hunter2", "OTHER_PASSWORD=p@s s", "TINY_PASSWORD=abc"})
	for text, want := range map[string]string{
		"mysql -uroot -phunter2 db":               "mysql -uroot -p[redacted] db",
		"-Phunter2":                               "-P[redacted]",
		`["mysql","-phunter2"]`:                   `["mysql","-p[redacted]"]`,
		`"a\n-phunter2\n"`:                        `"a\n-p[redacted]\n"`,
		`-pp@s\ s`:                                "-p[redacted]",
		"--password=hunter2 --password hunter2,":  "--password=[redacted] --password [redacted],",
		"-p 'hunter2' -p=hunter2 root:hunter2@db": "-p '[redacted]' -p=[redacted] root:[redacted]@db",
		// Neither is a flag with this value.
		"-phunter22 sub-phunter2 xhunter2 -pabc": "-phunter22 sub-phunter2 xhunter2 -pabc",
	} {
		expect(t, text, hidden.Text(text), want)
	}
	expect(t, "an argument", strings.Join(hidden.Args([]string{"-uroot", "-phunter2"}), " "), "-uroot -p[redacted]")
}

func TestAValueInAnotherForm(t *testing.T) {
	encoded := func(value any) string {
		text, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	inner := encoded(special)
	for _, secrets := range [][]string{{"A_KEY=" + special}, {"A_KEY=" + special + "\n"}, {"A_KEY=" + plain, "B_KEY=" + special}} {
		hidden := redact.New(secrets)
		for name, form := range map[string]string{
			"as it is":                   special,
			"in JSON":                    strings.Trim(inner, `"`),
			"in JSON in JSON":            strings.Trim(encoded(inner[1:len(inner)-1]), `"`),
			"in JSON with only ASCII":    `made$1 up\"\\+/&(.*)[\u00E9]%'`,
			"in JSON of JavaScript":      `made$1 up\"\\+\/&(.*)[é]%'`,
			"in Go":                      strings.Trim(fmt.Sprintf("%q", special), `"`),
			"in a query":                 url.QueryEscape(special),
			"in a path":                  url.PathEscape(special),
			"in a query of JavaScript":   strings.NewReplacer("+", "%20", "%28", "(", "%29", ")", "%2A", "*", "%27", "'").Replace(url.QueryEscape(special)),
			"in a query with small hex":  "made%241+up%22%5c%2b%2f%26%28.%2a%29%5b%c3%a9%5d%25%27",
			"quoted by a shell":          `made\$1\ up\"\\+/\&\(.\*\)\[é\]%\'`,
			"with control sequences":     "\x1b[1m" + special + "\x1b[0m",
			"twice, the second one also": special + special,
		} {
			got := hidden.Text("x=" + form + "&y=1")
			want := "x=[redacted]&y=1"
			if name == "with control sequences" {
				want = "x=\x1b[1m[redacted]\x1b[0m&y=1"
			}
			expect(t, name, got, want)
		}
	}
	quoted := redact.New([]string{"A_KEY=it's\tmade 'up' é"})
	for name, form := range map[string]string{
		"as it is":            "it's\tmade 'up' é",
		"set -x":              `'it'\''s	made '\''up'\'' é'`,
		"set -x in JSON":      `'it'\\''s\tmade '\\''up'\\'' é'`,
		"printf %q":           `$'it\'s\tmade \'up\' é'`,
		"printf %q without é": `$'it\'s\tmade \'up\' \303\251'`,
		"shlex of Python":     `'it'"'"'s	made '"'"'up'"'"' é'`,
		"shlex in JSON":       `'it'\"'\"'s\tmade '\"'\"'up'\"'\"' é'`,
		"ascii of Python":     `"it's\tmade 'up' \xe9"`,
		"bytes of Python":     `b"it's\tmade 'up' \xc3\xa9"`,
		"SQL":                 `'it''s	made ''up'' é'`,
	} {
		got := quoted.Text("+ x " + form + " y")
		if strings.Contains(got, "made") || strings.Contains(got, "up") || !strings.HasPrefix(got, "+ x ") || !strings.HasSuffix(got, " y") {
			t.Errorf("%s: %q", name, got)
		}
	}
	expect(t, "Go beyond the first plane", redact.New([]string{"KEY=made 😀 up"}).Text(fmt.Sprintf("%+q", "made 😀 up")), `"[redacted]"`)
	expect(t, "bytes that are no text", redact.New([]string{"KEY=made\xffup\xfe 1"}).Text("a made\xffup\xfe 1 b"), "a [redacted] b")
}

// Some variables have a whole file.
func TestAVeryLongValue(t *testing.T) {
	value := strings.Repeat(`{"made":"it's up & <é>"},`, 5000)
	hidden := redact.New([]string{"A_KEY=" + value})
	inJSON, err := json.Marshal(map[string]string{"key": value})
	if err != nil {
		t.Fatal(err)
	}
	var plain strings.Builder
	encoder := json.NewEncoder(&plain)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		t.Fatal(err)
	}
	expect(t, "as it is", hidden.Text("a "+value+" b"), "a [redacted] b")
	expect(t, "in JSON", hidden.Text(string(inJSON)), `{"key":"[redacted]"}`)
	expect(t, "in JSON without HTML", hidden.Text(plain.String()), `"[redacted]"`+"\n")
	expect(t, "in a query", hidden.Text("key="+url.QueryEscape(value)+"&b=1"), "key=[redacted]&b=1")
	expect(t, "set -x", hidden.Text("+ x '"+strings.ReplaceAll(value, "'", `'\''`)+"'"), "+ x '[redacted]'")
}

func TestValuesThatOverlap(t *testing.T) {
	hidden := redact.New([]string{"A_KEY=first-second", "B_KEY=second-third", "C_KEY=second-1", "D_KEY=second-12345"})
	expect(t, "one begins in the other", hidden.Text("first-second-third."), "[redacted].")
	expect(t, "one is in the other", hidden.Text("second-12345 second-1 second-1234"), "[redacted] [redacted] [redacted]234")
}

func TestAValueWithSeveralLines(t *testing.T) {
	hidden := redact.New([]string{"A_SECRET=the first line\nab\n  the third line\n"})
	expect(t, "all of it", hidden.Text("<the first line\nab\n  the third line\n>"), "<[redacted]\n>")
	expect(t, "from a terminal", hidden.Text("<the first line\r\nab\r\n  the third line>"), "<[redacted]>")
	expect(t, "in JSON", hidden.Text(`"the first line\nab\n  the third line\n"`), `"[redacted]\n"`)
	expect(t, "with a margin", hidden.Text("> the first line\n> ab\n>   the third line"), "> [redacted]\n> ab\n>   [redacted]")
	expect(t, "one line", hidden.Text("the third line, ab"), "[redacted], ab")
}

// Some programs break a line that is too long.
func TestAValueThatIsBrokenOverLines(t *testing.T) {
	hidden := redact.New([]string{"A_KEY=" + madeUp("", 40), "B_KEY=short"})
	value := madeUp("", 40)
	expect(t, "two lines", hidden.Text("a "+value[:20]+"\n"+value[20:]+" b"), "a [redacted] b")
	expect(t, "with margins", hidden.Text("a\n  "+value[:1]+"\r\n  "+value[1:30]+" \r\n  "+value[30:]+"\nb"), "a\n  [redacted]\nb")
	expect(t, "a short one", hidden.Text("sho\nrt"), "sho\nrt")
}

func TestKeysWithAKnownPrefix(t *testing.T) {
	hidden := redact.New(nil)
	for _, one := range []string{
		madeUp("sk-", 48), madeUp("sk-proj-", 60), madeUp("sk-ant-api03-", 80) + "_-" + madeUp("", 9),
		madeUp("ghp_", 36), madeUp("gho_", 36), madeUp("ghu_", 36), madeUp("ghs_", 36), madeUp("ghr_", 36),
		madeUp("ghs_1_", 60) + "." + madeUp("", 60) + "." + madeUp("", 40), madeUp("github_pat_", 80), madeUp("glpat-", 20),
		madeUp("AKIA", 16), madeUp("ASIA", 16), madeUp("AIza", 35), madeUp("GOCSPX-", 28), madeUp("ya29.", 60),
		madeUp("xoxb-", 40), madeUp("xoxp-", 40), madeUp("xapp-", 40), madeUp("sk_live_", 24), madeUp("sk_test_", 24),
		madeUp("rk_live_", 24), madeUp("whsec_", 32), madeUp("npm_", 36), madeUp("pypi-", 60), madeUp("hf_", 34), madeUp("gsk_", 50),
		madeUp("SG.", 22) + "." + madeUp("", 43), madeUp("dop_v1_", 64), madeUp("shpat_", 32), madeUp("squ_", 40), madeUp("sqp_", 40), madeUp("sqa_", 40), madeUp("dckr_pat_", 27),
		madeUp("lin_api_", 40), madeUp("ntn_", 40), madeUp("xai-", 60), madeUp("hvs.", 24),
		madeUp("eyJ", 20) + "." + madeUp("eyJ", 40) + "." + madeUp("", 43),
	} {
		for _, around := range []string{"%s", "key=%s, and", `{"key":"%s"}`, `"a line\n%s\n"`, "https://user:%s@example.com/a", "?key%%3D%s&b=1",
			"\x1b[32m%s\x1b[0m", "\t'%s'\r"} {
			expect(t, one, hidden.Text(fmt.Sprintf(around, one)), fmt.Sprintf(around, redact.Mark))
		}
	}
}

func TestBearerTokens(t *testing.T) {
	hidden := redact.New(nil)
	token := madeUp("", 30) + "-._~+/x=="
	for text, want := range map[string]string{
		"Authorization: Bearer " + token:                        "Authorization: Bearer [redacted]",
		`{"authorization":"bearer ` + token + `","a":1}`:        `{"authorization":"bearer [redacted]","a":1}`,
		`-H 'AUTHORIZATION: BEARER  ` + token + `' https://a`:   `-H 'AUTHORIZATION: BEARER  [redacted]' https://a`,
		"auth=Bearer%20" + token[:30] + "&a=1":                  "auth=Bearer%20[redacted]&a=1",
		"auth=Bearer+" + token[:30] + "&a=1":                    "auth=Bearer+[redacted]&a=1",
		`"{\"Authorization\": \"Bearer ` + token + `\"}"`:       `"{\"Authorization\": \"Bearer [redacted]\"}"`,
		"Authorization: Bearer 12|" + token + " x":              "Authorization: Bearer [redacted] x",
		"Authorization: Bearer a:b!c@d#e, x":                    "Authorization: Bearer [redacted] x",
		`"authorization": "Bearer 12|made\/up\u003d\nnext"`:     `"authorization": "Bearer [redacted]\nnext"`,
		`Authorization:\ Bearer\ 12\|` + token[:20] + ` x`:      `Authorization:\ Bearer\ [redacted] x`,
		"Bearer sess:" + token + " x":                           "Bearer [redacted] x",
		"\x1b[1mBearer " + token[:30] + "\x1b[0m":               "\x1b[1mBearer [redacted]\x1b[0m",
		"the header is Bearer made0up1, then":                   "the header is Bearer [redacted], then",
		"Authorization: Bearer letters\nnext":                   "Authorization: Bearer [redacted]\nnext",
		"Bearer " + token + " and Bearer " + token:              "Bearer [redacted] and Bearer [redacted]",
		"a bearer token, Bearer authentication, bearer: a b":    "a bearer token, Bearer authentication, bearer: a b",
		"forbearer T0000001x and Bearer\n" + "T01 is the first": "forbearer T0000001x and Bearer\nT01 is the first",
	} {
		expect(t, text, hidden.Text(text), want)
	}
	args := []string{"--header", "Authorization: Bearer " + token, "--header", "Authorization:", "Bearer", "letters", "x"}
	want := []string{"--header", "Authorization: Bearer [redacted]", "--header", "Authorization:", "Bearer", "[redacted]", "x"}
	expect(t, "arguments", fmt.Sprintf("%q", hidden.Args(args)), fmt.Sprintf("%q", want))
	expect(t, "the arguments that were given", args[5], "letters")
}

func TestPrivateKeyBlocks(t *testing.T) {
	hidden := redact.New(nil)
	block := key(private, 20)
	cut := strings.Join(strings.Split(block, "\n")[:6], "\n")
	each := func(prefix string) string { return prefix + strings.ReplaceAll(block, "\n", "\n"+prefix) }
	numbered := ""
	for i, line := range strings.Split(block, "\n") {
		numbered += fmt.Sprintf("%6d\t%s\n", i+1, line)
	}
	inJSON, err := json.Marshal(block)
	if err != nil {
		t.Fatal(err)
	}
	other := "commit 0123456789abcdef0123456789abcdef01234567\nok  \tgithub.com/example/spl/internal/redact\t0.1s\n" +
		"spl/internal/redact/anotherverylongnameofadirectory/values.go\nT01 3-build: PASS\n"
	for name, test := range map[string][2]string{
		"PKCS #8":         {"a\n" + block + "\nb", "a\n[redacted]\nb"},
		"RSA":             {key("RSA "+private, 3), "[redacted]"},
		"OpenSSH":         {key("OPENSSH "+private, 3), "[redacted]"},
		"PGP":             {key("PGP "+private+" BLOCK", 3), "[redacted]"},
		"from a terminal": {strings.ReplaceAll(block, "\n", "\r\n") + "\r\nb", "[redacted]\r\nb"},
		"in JSON":         {`{"key":` + string(inJSON) + `,"b":1}`, `{"key":"[redacted]","b":1}`},
		"in a query":      {"key=" + url.QueryEscape(block) + "&b=1", "key=[redacted]&b=1"},
		"two":             {block + "\nb\n" + block, "[redacted]\nb\n[redacted]"},
		"in a diff":       {each("+") + "\n b", "+[redacted]\n b"},
		"with numbers":    {numbered + "b", "     1\t[redacted]\nb"},
		// Another stream can print in between.
		"with a line in between": {strings.Replace(block, "\n", "\nthe checks start now\n", 1) + "\nb", "[redacted]\nb"},
		"without its end":        {cut + "\nthe checks start now\nb", "[redacted]\nthe checks start now\nb"},
		"cut in JSON":            {strings.ReplaceAll(cut, "\n", `\n`) + ` and "more"`, `[redacted] and "more"`},
		"encrypted, without its end": {"-----BEGIN RSA " + private + "-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-128-CBC,0\n\n" +
			madeUp("", 64) + "\n" + madeUp("", 20) + "\n\nthe checks start now", "[redacted]\n\nthe checks start now"},
		"with colors, without its end": {"\x1b[32m" + strings.ReplaceAll(cut, "\n", "\x1b[0m\n\x1b[32m") + "\x1b[0m\nb",
			"\x1b[32m[redacted]\x1b[0m\n" + strings.Repeat("\x1b[32m[redacted]\x1b[0m\n", 5) + "b"},
		"removed in a diff, without its end": {"-" + strings.ReplaceAll(cut, "\n", "\n-") + "\n b", strings.Repeat("-[redacted]\n", 6) + " b"},
		"with a name and numbers, cut in a line": {"k.pem:9:" + strings.Join([]string{strings.Split(cut, "\n")[0], madeUp("", 64), madeUp("", 9)}, "\nk.pem:10:") + "\nb",
			"k.pem:9:[redacted]\nk.pem:10:[redacted]\nk.pem:10:[redacted]\nb"},
		"with ends of lines": {strings.ReplaceAll(cut, "\n", "$\n") + "$\nb", strings.Repeat("[redacted]$\n", 6) + "b"},
		"in a program": {`"` + strings.ReplaceAll(cut, "\n", "\\n\" +\n\"") + `\n"` + "\nb",
			strings.Repeat(`"[redacted]\n" +`+"\n", 5) + `"[redacted]\n"` + "\nb"},
		"cut in a line":               {cut + "\n" + madeUp("", 9) + "\nthe checks start now", "[redacted]\nthe checks start now"},
		"cut before the loop goes on": {cut + "\n" + madeUp("", 20) + "ralph: FAILED T01 2-test: a b", "[redacted]: FAILED T01 2-test: a b"},
		"cut in its first line":       {"-----BEGIN " + private + "-----\n" + madeUp("", 20) + "\nb c", "[redacted]\nb c"},
		"cut in JSON in a line":       {strings.ReplaceAll(cut, "\n", `\n`) + `\n` + madeUp("", 9) + `","b":1`, `[redacted]","b":1`},
		"with other lines in between, without its end": {strings.Replace(cut, "\nMADE", "\nthe checks start now\nand go on\nMADE", 1),
			"[redacted]\nthe checks start now\nand go on\n[redacted]"},
		// The lines after a name are those of any log.
		"a name in a log": {"-----BEGIN " + private + "-----\n" + other, "[redacted]\n" + other},
		"only its name":   {"it begins with -----BEGIN " + private + "----- and more\nthe next line", "it begins with [redacted] and more\nthe next line"},
		"a public key":    {key("PUBLIC KEY", 2), key("PUBLIC KEY", 2)},
	} {
		expect(t, name, hidden.Text(test[0]), test[1])
	}
}

func TestOtherTextStaysAsItIs(t *testing.T) {
	hidden := redact.New([]string{"A_KEY=" + plain, "B_KEY=x"})
	for _, text := range []string{
		"", "\n", "no end", "== T01 2-test", "ralph: T01: red is valid: .git/production-line-red/tips-T01",
		"a task-force-that-has-a-long-name-of-2026 and risk-1234567890123456789012345", "sk-1 ghp_x AKIA npm_config_cache eyJ.eyJ.",
		"commit 0123456789abcdef0123456789abcdef01234567", "a\x00b\xff\r\n\x1b[1mc", strings.Repeat("0123456789 ", 1000),
	} {
		expect(t, "the text", hidden.Text(text), text)
	}
}

// parts are texts in which a secret can be split at any place.
func parts() (hidden *redact.Secrets, text string) {
	hidden = redact.New([]string{"A_KEY=" + plain, "B_KEY=" + special, "C_KEY=line one of it\nline two of it", "D_KEY=hunter2"})
	return hidden, strings.Join([]string{"start " + plain, url.QueryEscape(special), "line one of it", "line two of it", "a hunter2",
		plain[:6], plain[6:], madeUp("sk-", 40) + " Bearer " + madeUp("", 24), key(private, 2), "in between", madeUp("ghp_", 36),
		"-----BEGIN " + private + "-----", madeUp("", 64), "the end of a " + private, special, "no end"}, "\n")
}

// bytewise splits also inside a character.
func bytewise(text string) (pieces []string) {
	for i := range len(text) {
		pieces = append(pieces, text[i:i+1])
	}
	return pieces
}

func written(t *testing.T, hidden *redact.Secrets, pieces ...string) string {
	t.Helper()
	var out strings.Builder
	writer := hidden.NewWriter(&out)
	for _, piece := range pieces {
		if n, err := writer.Write([]byte(piece)); n != len(piece) || err != nil {
			t.Fatalf("Write of %d bytes returns %d, %v", len(piece), n, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestASecretInSeveralWrites(t *testing.T) {
	hidden, text := parts()
	want := hidden.Text(text)
	for _, secret := range []string{plain, "line one", "hunter2", "MADE0UP1", "up%22"} {
		if strings.Contains(want, secret) || want == "" {
			t.Fatalf("%s is in\n%s", secret, want)
		}
	}
	for i := range len(text) + 1 {
		if got := written(t, hidden, text[:i], text[i:]); got != want {
			t.Fatalf("split after %q:\n%s\nwant:\n%s", text[:i], got, want)
		}
	}
	expect(t, "byte by byte", written(t, hidden, bytewise(text)...), want)
	filler := strings.Repeat("nothing to hide here\n", 5000)
	long := filler + text + "\n" + filler + text + "\n" + filler
	var lines []string
	for line := range strings.Lines(long) {
		lines = append(lines, line)
	}
	expect(t, "many lines", written(t, hidden, lines...), filler+want+"\n"+filler+want+"\n"+filler)
}

// The end of the block does not come, and the text goes on for longer than the writer waits for it.
func TestAnOpenKeyInSeveralWrites(t *testing.T) {
	hidden := redact.New([]string{"A_KEY=" + plain})
	filler := strings.Repeat("the checks go on and on\n", 1000) // 24 KB
	begin := "-----BEGIN " + private + "-----\n"
	text := strings.Join([]string{begin, begin, "", begin, ""}, filler+madeUp("", 64)+"\n"+plain+"\n") + strings.Repeat(filler, 8)
	want := hidden.Text(text)
	if strings.Contains(want, "MADE") || strings.Count(want, "checks") != 12*1000 {
		t.Fatalf("a part of the key is left, or a line is gone")
	}
	for _, size := range []int{700, 5000, 33000} {
		var pieces []string
		for from := 0; from < len(text); from += size {
			pieces = append(pieces, text[from:min(len(text), from+size)])
		}
		if got := written(t, hidden, pieces...); got != want {
			t.Errorf("in pieces of %d bytes it is not the same: %d bytes, want %d", size, len(got), len(want))
		}
	}
}

// refuses is a file that can take no more.
type refuses struct{ err error }

func (r refuses) Write([]byte) (int, error) { return 0, r.err }

func TestAWriterThatFails(t *testing.T) {
	full := errors.New("the disk is full")
	hidden, text := parts()
	writer := hidden.NewWriter(refuses{full})
	_, err := writer.Write([]byte(strings.Repeat(text+"\n", 1000)))
	if !errors.Is(err, full) {
		t.Errorf("Write returns %v, want %v", err, full)
	}
	writer = hidden.NewWriter(refuses{full})
	writer.Write([]byte("a"))
	if err := writer.Close(); !errors.Is(err, full) {
		t.Errorf("Close returns %v, want %v", err, full)
	}
}

// A log is of use while it grows, and spl can be killed.
func TestTheWriterHoldsBackOnlyTheEnd(t *testing.T) {
	hidden, _ := parts()
	var out strings.Builder
	writer := hidden.NewWriter(&out)
	for i := range 10_000 {
		fmt.Fprintf(writer, "line %d\n", i)
	}
	if !strings.Contains(out.String(), "line 9900\n") {
		t.Errorf("only %d bytes are written", out.Len())
	}

	// Also if the text is one secret after the other.
	writer = redact.New([]string{"A_KEY=--------"}).NewWriter(&out)
	out.Reset()
	for range 10_000 {
		fmt.Fprintln(writer, strings.Repeat("-", 80))
	}
	if out.Len() == 0 || strings.Contains(out.String(), "--------") {
		t.Errorf("%.100q is written", out.String())
	}
}
