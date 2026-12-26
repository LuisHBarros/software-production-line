package redact

import (
	"regexp"
	"strings"
)

// known is a kind of key that its first characters give away.
type known struct {
	prefixes string
	after    func(byte) bool // the characters after the prefix
	length   int             // the least number of them
	alone    bool            // a word can have the prefix in the middle
	has      string          // what is also in it
}

var knownKeys = []known{
	{prefixes: "sk-", after: isWord, length: 20, alone: true}, // OpenAI, Anthropic and others
	{prefixes: "ghp_ gho_ ghu_ ghr_", after: isLetter, length: 30},
	{prefixes: "ghs_", after: isDotted, length: 30},
	{prefixes: "github_pat_", after: isWord, length: 30},
	{prefixes: "glpat-", after: isDotted, length: 20},                                          // GitLab
	{prefixes: "AKIA ASIA", after: isCapital, length: 16},                                      // AWS
	{prefixes: "AIza", after: isWord, length: 35},                                              // Google
	{prefixes: "GOCSPX-", after: isWord, length: 20},                                           // Google
	{prefixes: "ya29.", after: isDotted, length: 20},                                           // Google
	{prefixes: "xoxa- xoxb- xoxe- xoxe. xoxp- xoxr- xoxs- xapp-", after: isDotted, length: 10}, // Slack
	{prefixes: "sk_live_ sk_test_ rk_live_ rk_test_", after: isLetter, length: 16},             // Stripe
	{prefixes: "whsec_", after: isBase64, length: 24},                                          // Stripe
	{prefixes: "dckr_pat_", after: isWord, length: 20},                                         // Docker
	{prefixes: "npm_", after: isLetter, length: 30},
	{prefixes: "pypi-", after: isWord, length: 50},
	{prefixes: "hf_", after: isLetter, length: 30, alone: true},              // Hugging Face
	{prefixes: "gsk_ xai-", after: isLetter, length: 40},                     // Groq, xAI
	{prefixes: "SG.", after: isDotted, length: 60},                           // SendGrid
	{prefixes: "dop_v1_", after: isLetter, length: 60},                       // DigitalOcean
	{prefixes: "shpat_", after: isLetter, length: 30},                        // Shopify
	{prefixes: "hvs.", after: isWord, length: 20},                            // Vault
	{prefixes: "squ_ sqp_ sqa_", after: isLetter, length: 40},                // Sonar
	{prefixes: "lin_api_", after: isLetter, length: 30},                      // Linear
	{prefixes: "ntn_", after: isLetter, length: 40},                          // Notion
	{prefixes: "eyJ", after: isDotted, length: 30, alone: true, has: ".eyJ"}, // JSON Web Tokens
}

func isLetter(b byte) bool  { return b >= 'a' && b <= 'z' || isCapital(b) }
func isCapital(b byte) bool { return b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' }
func isWord(b byte) bool    { return isLetter(b) || b == '_' || b == '-' }
func isDotted(b byte) bool  { return isWord(b) || b == '.' }
func isBase64(b byte) bool  { return isLetter(b) || b == '+' || b == '/' || b == '=' }

// start is a prefix, and what finds the secret that comes with it.
type start struct {
	prefix string
	find   func(text string, at, after int) (found span, ok bool)
}

// starts are all prefixes by their first character, to look for them in one go.
var starts = func() (all [256][]start) {
	add := func(prefix string, find func(string, int, int) (span, bool)) {
		all[prefix[0]] = append(all[prefix[0]], start{prefix, find})
	}
	for _, kind := range knownKeys {
		for prefix := range strings.FieldsSeq(kind.prefixes) {
			add(prefix, kind.key)
		}
	}
	for _, word := range []string{"bearer", "Bearer", "BEARER"} {
		add(word, bearerToken)
	}
	return all
}()

// tokens finds the keys with a known prefix, and the bearer tokens.
func tokens(text string) (found spans) {
	for at := 0; at < len(text); at++ {
		if secret, ok := tokenAt(text, at); ok {
			found = append(found, secret)
			at = secret.end - 1
		}
	}
	return found
}

func tokenAt(text string, at int) (found span, ok bool) {
	for _, one := range starts[text[at]] {
		if strings.HasPrefix(text[at:], one.prefix) {
			if found, ok = one.find(text, at, at+len(one.prefix)); ok {
				return found, true
			}
		}
	}
	return span{}, false
}

// key finds the key that may begin at a place.
func (k known) key(text string, at, after int) (found span, ok bool) {
	if k.alone && !startsWord(text, at) {
		return span{}, false
	}
	end := after
	for end < len(text) && k.after(text[end]) {
		end++
	}
	return span{at, end}, end-after >= k.length && strings.Contains(text[at:end], k.has)
}

const (
	// between is what separates the word bearer from the token.
	between = `^(?i:[ \t"'\\:=+]|%(?:09|20|22|3a|3d))+`
	// escaped is a character of a token with a backslash before it, but no quote or line break.
	escaped = `\\+(?:[^\w\s"'\x60\\]|u[0-9a-fA-F]{4})`
)

var (
	authorization = regexp.MustCompile(`(?i)authorization(?:[^a-z0-9\n]|%[0-9a-f]{2}|\\u[0-9a-f]{4})*$`)
	// In a header the token goes up to a space or a quote. In a sentence other signs can end it too.
	inHeader   = regexp.MustCompile(between + "((?:" + escaped + `|[^\s"'\x60\\[:cntrl:]])+)`)
	inSentence = regexp.MustCompile(between + "((?:" + escaped + `|[^\s"'\x60\\[:cntrl:],;&<>(){}\[\]])+)`)
)

// widestToken is how much of a text is searched for the token after a word.
const widestToken = 64 << 10

// bearerToken finds the token after the word bearer. Text about such tokens has the word too. So without
// a header, what follows has to be long, or to have a digit.
func bearerToken(text string, at, after int) (found span, ok bool) {
	if !startsWord(text, at) {
		return span{}, false
	}
	pattern, header := inSentence, authorization.MatchString(text[max(0, at-64):at])
	if header {
		pattern = inHeader
	}
	match := pattern.FindStringSubmatchIndex(text[after:min(len(text), after+widestToken)])
	if match == nil {
		return span{}, false
	}
	found = span{after + match[2], after + match[3]}
	token := text[found.start:found.end]
	return found, header || len(token) >= 20 || len(token) >= long && strings.ContainsAny(token, "0123456789")
}

// beforeWord is what can come before a word: no letter, or one that belongs to an escaped character or to a
// color.
var beforeWord = regexp.MustCompile(`(?:[^A-Za-z0-9]|\\[abefnrtv0]|(?i:\\u[0-9a-f]{4}|\\x[0-9a-f]{2}|%[0-9a-f]{2})|\x1b\[[0-9;]*[A-Za-z])$`)

// startsWord says if a word begins here.
func startsWord(text string, at int) bool {
	return at == 0 || !isLetter(text[at-1]) || beforeWord.MatchString(text[max(0, at-24):at])
}
