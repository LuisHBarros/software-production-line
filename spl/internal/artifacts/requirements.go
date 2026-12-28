package artifacts

import "errors"

// Quote is a text of a person as the request in REQUIREMENTS.md has it.
func Quote(text string) string { return "" }

// Unquote is the text that Quote got.
func Unquote(text string) string { return "" }

// RequestIn is the feature request that a REQUIREMENTS.md has.
func RequestIn(text string) string { return "" }

// WithRequest is a REQUIREMENTS.md with this request.
func WithRequest(text, request string) string { return "" }

// NewRequirements is a REQUIREMENTS.md that has only the request yet.
func NewRequirements(template, feature, request string) (string, error) {
	return "", errors.ErrUnsupported
}
