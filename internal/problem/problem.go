// Package problem is Baton's refusal type: an RFC 9457 problem document with
// Baton's code, fix and retryable flag (appendix B), every code of slices 1,
// 2a and 2b, and constructors.
//
// A *Problem is an error. It also implements Huma's status-error interface
// (GetStatus), so a handler can return one as is. Any error that is not a
// *Problem is an internal error: core counts it and answers 500 internal.
package problem

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
)

// Problem is one refusal.
type Problem struct {
	Status    int
	Code      string
	Detail    string
	Fix       string
	Retryable bool
	// RetryAfterMs is sent for busy and rate_limited; Retry-After carries it
	// rounded up to seconds.
	RetryAfterMs int64
	// Field names the input field a validation_failed refers to.
	Field string
	// WhoCan is required on every 403.
	WhoCan *WhoCan
	// FixCall is a corrected request.
	FixCall *FixCall
	// Current is the object as it stands now, in compact form
	// (version_conflict).
	Current any
	// EventsSince lists up to 10 events since the version sent
	// (version_conflict).
	EventsSince []EventRef
	// Violations lists every broken rule at once (stage 10, config_invalid).
	Violations []Violation
	// Extra holds any other members of the document, such as "allowed",
	// "from", "to", "waits", "withheld" or "end_reason".
	Extra map[string]any

	// counted is set once the server's internal-error count holds p.
	counted bool
}

// MarkCounted records that the server's internal-error count already holds
// p, where it was made from a raw error, so the place every refusal passes
// does not count it again. It returns p.
func (p *Problem) MarkCounted() *Problem {
	p.counted = true
	return p
}

// Counted reports whether MarkCounted was called on p.
func (p *Problem) Counted() bool { return p.counted }

// WhoCan names who could make a refused request (appendix B): the kind of
// actor, the credential, the access levels and roles, and at most five
// actors, admins first, only from workspaces the caller belongs to, and to
// an operator a workspace's admins.
type WhoCan struct {
	Kind       string   `json:"kind,omitempty"`
	Credential string   `json:"credential,omitempty"`
	Access     []string `json:"access,omitempty"`
	Roles      []string `json:"roles,omitempty"`
	Actors     []string `json:"actors"`
}

// MarshalJSON writes actors as a list even when there are none.
func (w WhoCan) MarshalJSON() ([]byte, error) {
	type plain WhoCan
	if w.Actors == nil {
		w.Actors = []string{}
	}
	return json.Marshal(plain(w))
}

// FixCall is a corrected request the caller may send as it is.
type FixCall struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Body   any    `json:"body,omitempty"`
}

// Violation is one broken rule.
type Violation struct {
	Code   string `json:"code"`
	Field  string `json:"field,omitempty"`
	Type   string `json:"type,omitempty"`
	Detail string `json:"detail,omitempty"`
	// OneOf marks a field missing from a state's required_one_of sets:
	// each set's missing fields, each named as Field is (fields.<name>; in
	// handoff.write, transition.fields.<name>), in the sets' order.
	OneOf [][]string `json:"one_of,omitempty" doc:"A field of a state's required_one_of sets: each set's missing fields, each named as field is (fields.<name>; in handoff.write, transition.fields.<name>); every field of one set is enough"`
	// Count and Limit are the two numbers of a focus's count over its
	// limit, which Detail says as well (focus.Validate).
	Count int `json:"count,omitempty" doc:"A focus's too_many_arcs, too_many_in_now or minimums_over_capacity: how many the focus has"`
	Limit int `json:"limit,omitempty" doc:"Beside count: the most it may have"`
}

// EventRef is one event in a version conflict's events_since: what changed
// the object, and who, marked yours when the caller's own session made it
// (appendix A8; slice 1 ruling R15).
type EventRef struct {
	Seq   int64          `json:"seq"`
	Type  string         `json:"type"`
	At    int64          `json:"at"`
	Actor map[string]any `json:"actor"`
	Yours bool           `json:"yours,omitempty"`
}

// Error returns "status code: detail".
func (p *Problem) Error() string { return fmt.Sprintf("%d %s: %s", p.Status, p.Code, p.Detail) }

// GetStatus returns the HTTP status (Huma's StatusError interface).
func (p *Problem) GetStatus() int { return p.Status }

// TypeURI is the problem's "type" member. Baton's codes are documented in
// appendix B; the URI names the code and is not fetched.
func (p *Problem) TypeURI() string { return "urn:baton:problem:" + p.Code }

// With returns a copy of p with an extra member set.
func (p *Problem) With(key string, v any) *Problem {
	q := *p
	q.Extra = make(map[string]any, len(p.Extra)+1)
	for k, x := range p.Extra {
		q.Extra[k] = x
	}
	q.Extra[key] = v
	return &q
}

// fixed members, in the order a document lists them.
var fixedKeys = []string{"type", "title", "status", "code", "detail", "field", "fix", "retryable", "retry_after_ms",
	"who_can", "fix_call", "current", "events_since", "violations"}

// MarshalJSON writes the problem document: the fixed members in a fixed
// order, then the extra members sorted by name.
func (p *Problem) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	n := 0
	put := func(k string, v any) error {
		enc, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("problem %s: member %s: %w", p.Code, k, err)
		}
		if n > 0 {
			b.WriteByte(',')
		}
		n++
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(enc)
		return nil
	}
	members := []struct {
		k    string
		v    any
		omit bool
	}{
		{"type", p.TypeURI(), false},
		{"title", http.StatusText(p.Status), false},
		{"status", p.Status, false},
		{"code", p.Code, false},
		{"detail", p.Detail, false},
		{"field", p.Field, p.Field == ""},
		{"fix", p.Fix, false},
		{"retryable", p.Retryable, false},
		{"retry_after_ms", p.RetryAfterMs, p.RetryAfterMs <= 0},
		{"who_can", p.WhoCan, p.WhoCan == nil},
		{"fix_call", p.FixCall, p.FixCall == nil},
		{"current", p.Current, p.Current == nil && p.Code != CodeVersionConflict},
		{"events_since", p.EventsSince, p.EventsSince == nil},
		{"violations", p.Violations, p.Violations == nil},
	}
	for _, m := range members {
		if m.omit {
			continue
		}
		if err := put(m.k, m.v); err != nil {
			return nil, err
		}
	}
	keys := make([]string, 0, len(p.Extra))
	for k := range p.Extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if isFixed(k) {
			return nil, fmt.Errorf("problem %s: extra member %q shadows a fixed one", p.Code, k)
		}
		if err := put(k, p.Extra[k]); err != nil {
			return nil, err
		}
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func isFixed(k string) bool {
	for _, f := range fixedKeys {
		if f == k {
			return true
		}
	}
	return false
}

// UnmarshalJSON reads a problem document, as a client receives one. Members
// it does not know go to Extra.
func (p *Problem) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*p = Problem{}
	for k, raw := range m {
		var err error
		switch k {
		case "type", "title":
		case "status":
			err = json.Unmarshal(raw, &p.Status)
		case "code":
			err = json.Unmarshal(raw, &p.Code)
		case "detail":
			err = json.Unmarshal(raw, &p.Detail)
		case "field":
			err = json.Unmarshal(raw, &p.Field)
		case "fix":
			err = json.Unmarshal(raw, &p.Fix)
		case "retryable":
			err = json.Unmarshal(raw, &p.Retryable)
		case "retry_after_ms":
			err = json.Unmarshal(raw, &p.RetryAfterMs)
		case "who_can":
			err = json.Unmarshal(raw, &p.WhoCan)
		case "fix_call":
			err = json.Unmarshal(raw, &p.FixCall)
		case "current":
			err = json.Unmarshal(raw, &p.Current)
		case "events_since":
			err = json.Unmarshal(raw, &p.EventsSince)
		case "violations":
			err = json.Unmarshal(raw, &p.Violations)
		default:
			var v any
			err = json.Unmarshal(raw, &v)
			if p.Extra == nil {
				p.Extra = map[string]any{}
			}
			p.Extra[k] = v
		}
		if err != nil {
			return fmt.Errorf("problem member %s: %w", k, err)
		}
	}
	return nil
}

// As returns err as a *Problem, or nil when it is not one.
func As(err error) *Problem {
	var p *Problem
	if errors.As(err, &p) {
		return p
	}
	return nil
}

// CodeOf returns err's code: "" for nil, the problem's code, or "internal"
// for any other error.
func CodeOf(err error) string {
	if err == nil {
		return ""
	}
	if p := As(err); p != nil {
		return p.Code
	}
	return CodeInternal
}
