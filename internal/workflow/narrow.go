package workflow

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// How an answer lists changes (config.validate's and proposal.get's; R176,
// BAT-298): a change over ChangeChars characters says only what differs,
// whole while the bytes the answer keeps for long changes last,
// LongChanges in a 64 KB page; past them its before and after are cut with
// "…" and it is marked cut.
const (
	ChangeChars = 200
	LongChanges = 16 << 10
)

// List is changes as an answer lists them, in order, each as Fit gives it
// with long bytes for the long ones: at most most of them (0 for all), up
// to the first that fits refuses. more counts the rest.
func List(changes []Change, most, long int, fits func(Change) bool) (listed []Change, more int) {
	listed = []Change{}
	for i, c := range changes {
		if most > 0 && i >= most {
			break
		}
		if c = c.Fit(&long); !fits(c) {
			break
		}
		listed = append(listed, c)
	}
	return listed, len(changes) - len(listed)
}

// Fit is c as an answer lists it: whole within ChangeChars characters, its
// moves apart; over them, only what differs, whole while long, the room for
// long changes, lasts; and then cut, and marked so.
func (c Change) Fit(long *int) Change {
	n := utf8.RuneCountInString(c.Path) + utf8.RuneCountInString(c.Before) + utf8.RuneCountInString(c.After)
	for _, s := range c.With {
		n += utf8.RuneCountInString(s.Name) + utf8.RuneCountInString(s.Value)
	}
	if n <= ChangeChars {
		return c
	}
	narrow := c.Narrowed()
	if n = narrow.sent(); n <= *long {
		*long -= n
		return narrow
	}
	return c.Shortened(max(ChangeChars-utf8.RuneCountInString(c.Path), ChangeChars/2) / 2)
}

// sent is c's size in bytes as a reply sends it: JSON without HTML
// escaping.
func (c Change) sent() int {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(c); err != nil {
		return 1 << 30
	}
	return buf.Len() - 1
}

// elided marks where a narrowed value leaves out what before and after
// share.
const elided = "…"

// narrowContext is how much a narrowed text keeps on each side of what
// differs, in characters; a narrowed list keeps one entry.
const narrowContext = 30

// Narrowed is c with only what differs in before and after: a text or a
// list leaves out what both share at its start and its end, each marked
// "…", but for enough of it to find the place in the stored value; an
// object leaves out the members that are the same in both. The stored value
// and a narrowed change together still give the whole new value.
func (c Change) Narrowed() Change {
	switch {
	case c.Before == "" || c.After == "":
	case strings.HasSuffix(c.Path, ".required_fields"), strings.HasSuffix(c.Path, "states.order"):
		a, b := narrowList(strings.Split(c.Before, ", "), strings.Split(c.After, ", "), elided)
		c.Before, c.After = strings.Join(a, ", "), strings.Join(b, ", ")
	case !strings.Contains(c.Path, ".") || strings.Contains(c.Path, ".guards."):
		a, okA := parsed(c.Before)
		b, okB := parsed(c.After)
		if !okA || !okB {
			break
		}
		a, b = narrowValue(a, b)
		c.Before, c.After = compact(a), compact(b)
	default:
		c.Before, c.After = narrowText(c.Before, c.After, narrowContext, true)
	}
	return c
}

// Shortened is c with before and after starting just before they differ and
// each at most room characters, cut with "…", and what it is added or
// removed with cut alike: a change too long to show whole, marked cut.
func (c Change) Shortened(room int) Change {
	c.Before, c.After = narrowText(c.Before, c.After, narrowContext/4, false)
	c.Before, c.After = shorten(c.Before, room), shorten(c.After, room)
	with := make([]Setting, 0, len(c.With))
	for _, s := range c.With {
		s.Value = shorten(s.Value, narrowContext)
		with = append(with, s)
	}
	if len(with) > 0 {
		c.With = with
	}
	c.Cut = true
	return c
}

// shorten keeps s within n characters, the last a "…" when it cuts.
func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:max(n-1, 0)]) + elided
}

// parsed reads JSON text, its numbers as written.
func parsed(s string) (any, bool) {
	var v any
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	return v, d.Decode(&v) == nil
}

// compact is v as compact JSON.
func compact(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// narrowValue narrows two JSON values: texts and lists to what differs,
// objects to the members that do.
func narrowValue(a, b any) (any, any) {
	switch x := a.(type) {
	case string:
		if y, ok := b.(string); ok {
			return narrowText(x, y, narrowContext, true)
		}
	case []any:
		if y, ok := b.([]any); ok {
			return narrowList(x, y, any(elided))
		}
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			break
		}
		na, nb := map[string]any{}, map[string]any{}
		for k, v := range x {
			w, both := y[k]
			switch {
			case !both:
				na[k] = v
			case !reflect.DeepEqual(v, w):
				na[k], nb[k] = narrowValue(v, w)
			}
		}
		for k, w := range y {
			if _, both := x[k]; !both {
				nb[k] = w
			}
		}
		return na, nb
	}
	return a, b
}

// narrowText narrows two texts, whole words kept around what differs when
// words is set, else at the character.
func narrowText(a, b string, keep int, words bool) (string, string) {
	x, y := []rune(a), []rune(b)
	from, tail := shared(x, y, keep, words)
	if words {
		for n := 0; from > 0 && n < narrowContext && !unicode.IsSpace(x[from-1]); n++ {
			from--
		}
		for n := 0; tail > 0 && n < narrowContext && !unicode.IsSpace(x[len(x)-tail]); n++ {
			tail--
		}
	}
	cut := func(r []rune) string {
		out := string(r[from : len(r)-tail])
		if from > 0 {
			out = elided + out
		}
		if tail > 0 {
			out += elided
		}
		return out
	}
	return cut(x), cut(y)
}

// narrowList narrows two lists, one shared entry kept on each side of what
// differs.
func narrowList[T any](a, b []T, mark T) ([]T, []T) {
	key := func(list []T) []string {
		out := make([]string, len(list))
		for i, v := range list {
			out[i] = compact(v)
		}
		return out
	}
	from, tail := shared(key(a), key(b), 1, true)
	cut := func(list []T) []T {
		out := slices.Clone(list[from : len(list)-tail])
		if from > 0 {
			out = append([]T{mark}, out...)
		}
		if tail > 0 {
			out = append(out, mark)
		}
		return out
	}
	return cut(a), cut(b)
}

// shared is how much a and b share at their start and at their end, less
// keep on each side of what differs. With once, more is kept until what is
// left of a stands in it at one place only.
func shared[T comparable](a, b []T, keep int, once bool) (from, tail int) {
	n := min(len(a), len(b))
	for from < n && a[from] == b[from] {
		from++
	}
	for tail < n-from && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}
	from, tail = max(from-keep, 0), max(tail-keep, 0)
	// A text far past what a config may hold is not searched.
	for step := keep; once && len(a) < 1<<14 && (from > 0 || tail > 0) && places(a, a[from:len(a)-tail]) != 1; step *= 2 {
		from, tail = max(from-step, 0), max(tail-step, 0)
	}
	return from, tail
}

// places counts where part stands in all, up to two.
func places[T comparable](all, part []T) int {
	n := 0
	for i := 0; i+len(part) <= len(all) && n < 2; i++ {
		if slices.Equal(all[i:i+len(part)], part) {
			n++
		}
	}
	return n
}
