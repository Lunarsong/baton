package core

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"baton/spike/internal/guard"
)

// Validation, pipeline step 2 (design 1.1; appendix B, E): every string a
// request carries is valid UTF-8 without NUL, within its length, and every
// identifier matches its pattern; otherwise 400 validation_failed. NUL is
// valid UTF-8 and JSON "\u0000" decodes to it, but bun formats arguments into
// the SQL text and cannot quote it: it writes an error marker instead, which
// the database rejects as a syntax error, a 500.

var idPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// validID checks an identifier: a ticket or claim id, a workspace key, a role.
func validID(field, s string) error {
	if guard.Off("text_validation") {
		return nil
	}
	if !idPattern.MatchString(s) {
		return errValidation(field, field+" must match ^[A-Za-z0-9._:-]{1,128}$")
	}
	return nil
}

// validText checks free text: valid UTF-8, no NUL, min to max characters.
func validText(field, s string, min, max int) error {
	if !guard.Off("text_validation") {
		if !utf8.ValidString(s) {
			return errValidation(field, field+" is not valid UTF-8")
		}
		if strings.IndexByte(s, 0) >= 0 {
			return errValidation(field, field+" contains NUL (U+0000)")
		}
	}
	if n := utf8.RuneCountInString(s); n < min || n > max {
		return errValidation(field, fmt.Sprintf("%s is %d to %d characters", field, min, max))
	}
	return nil
}
