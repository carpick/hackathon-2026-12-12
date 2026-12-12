package twelvedata

import "strings"

// redactedError hides a secret (the API key) from an error's message while keeping
// the original error reachable through errors.Is / errors.As.
type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }

// RedactSecret returns err with every occurrence of secret replaced by "***".
// net/http errors (*url.Error) embed the full request URL, which carries apikey=.
func RedactSecret(err error, secret string) error {
	if err == nil || secret == "" {
		return err
	}
	msg := err.Error()
	if !strings.Contains(msg, secret) {
		return err
	}
	return &redactedError{msg: strings.ReplaceAll(msg, secret, "***"), err: err}
}
