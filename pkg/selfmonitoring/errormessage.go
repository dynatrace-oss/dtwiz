package selfmonitoring

import (
	"os"
	"regexp"
	"strings"
)

// ErrorMessageProp is the event body property that carries the failure message.
const ErrorMessageProp = "error.message"

const redacted = "[redacted]"

// secretPatterns match credentials that must never leave the machine, even inside a
// message that is otherwise sent whole. Order matters: the specific token format goes first.
var secretPatterns = []*regexp.Regexp{
	// Dynatrace tokens: dt0s16.<id>.<secret>, dt0c01.<id>.<secret>, ...
	regexp.MustCompile(`dt0[a-z][0-9]{2}\.[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)?`),
	// Authorization header values.
	regexp.MustCompile(`(?i)\b(bearer|api-token|basic)\s+[A-Za-z0-9._~+/=-]+`),
	// key=value, key: value and "key":"value" pairs with a secret-looking key.
	regexp.MustCompile(`(?i)((?:token|secret|password|passwd|api[_-]?key|authorization)["']?\s*[:=]\s*["']?)[^\s"',;]+`),
}

// SanitizeErrorMessage prepares err's message for the failure event: credentials are
// redacted and the user's home directory is shortened to "~". The length is not
// capped. Everything else is kept, so the message stays readable on the tenant. It returns ""
// for a nil error.
func SanitizeErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()

	if home, herr := os.UserHomeDir(); herr == nil && home != "" && home != string(os.PathSeparator) {
		msg = strings.ReplaceAll(msg, home, "~")
	}
	msg = secretPatterns[0].ReplaceAllString(msg, redacted)
	msg = secretPatterns[1].ReplaceAllString(msg, "$1 "+redacted)
	msg = secretPatterns[2].ReplaceAllString(msg, "${1}"+redacted)

	return strings.ToValidUTF8(strings.TrimSpace(msg), "")
}
