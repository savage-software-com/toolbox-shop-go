package shop

import (
	"errors"
	"fmt"
	"time"
)

// The codes of the API's errors (Error.Code).
const (
	// CodeBadKey: no key, or one that is wrong or revoked.
	CodeBadKey = "bad_key"
	// CodeOrigin: a public key used from a site not on the channel's list.
	CodeOrigin = "origin"
	// CodeSecretInBrowser: a secret key sent from a browser. Revoke it.
	CodeSecretInBrowser = "secret_in_browser"
	// CodeSecretKey: this needs the channel's secret key.
	CodeSecretKey = "secret_key"
	// CodeEnded: the team's access to Shop has ended, so it sells nothing
	// more.
	CodeEnded = "ended"
	// CodeBadJSON: Shop did not understand the request.
	CodeBadJSON = "bad_json"
	// CodeInvalid: Fields says per field what is wrong.
	CodeInvalid = "invalid"
	// CodeNotFound: no such product, order, subscription or invoice.
	CodeNotFound = "not_found"
	// CodeNotSelling: the channel takes no payments yet.
	CodeNotSelling = "not_selling"
	// CodeTooMany: too many requests; see Error.RetryAfter.
	CodeTooMany = "too_many"
	// CodeFailed: Shop could not do it now; the message holds a request ID.
	CodeFailed = "failed"
	// CodeSession: the customer is not, or no longer, signed in.
	CodeSession = "session"
	// CodeLink: the code of a sign-in link no longer works.
	CodeLink = "link"
	// CodeClosed: signing in is not possible now.
	CodeClosed = "closed"
	// CodeCannotChange: the subscription cannot be changed now.
	CodeCannotChange = "cannot_change"
	// CodeNoChange: that change is not possible.
	CodeNoChange = "no_change"
	// CodeDoesNotFit: the team uses more than the package allows; see
	// Error.Misfits.
	CodeDoesNotFit = "does_not_fit"
)

// Error is a request the API refused or could not do.
type Error struct {
	// StatusCode is the HTTP status.
	StatusCode int
	// Code is what to act on, one of the Code constants.
	Code string `json:"error"`
	// Message is a sentence for the person, in the language asked.
	Message string `json:"message"`
	// Fields says per field what is wrong, for CodeInvalid.
	Fields map[string]string `json:"fields,omitempty"`
	// Misfits say what is too much, for CodeDoesNotFit.
	Misfits []string `json:"misfits,omitempty"`
	// RetryAfter is how long to wait, for CodeTooMany.
	RetryAfter time.Duration `json:"-"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("shop: %d %s: %s", e.StatusCode, e.Code, e.Message)
}

// IsCode reports whether err is an Error of the API with code.
func IsCode(err error, code string) bool {
	var e *Error

	return errors.As(err, &e) && e.Code == code
}

// ErrSecretKey is a call that needs the channel's secret key, made with
// its public key.
var ErrSecretKey = errors.New("shop: this needs the channel's secret key (shop_sk_…)")
