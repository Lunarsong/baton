// Package namescan holds the name scans that keep Baton's vocabulary one word
// per concept (R113a): the tree scan over every
// tracked file in the product, the residue scan over stored data, in
// fixtures and in databases, and the scans of the built UI bundle and of
// what the pages sent and showed in a recorded browser run. Their tests are
// the scans.
//
// The scans name no word. Each forbidden word is held as a fingerprint: its
// length, a rolling hash of its lowercase bytes, and the SHA-256 of those
// bytes. A matcher lowercases its input (ASCII), finds candidate windows of
// each fingerprint's length whose rolling hash matches in one linear pass,
// and reports a window only once its SHA-256 matches too. So a match is a
// case-insensitive substring at any position, inside longer names and words
// included, and a report gives a position and a fingerprint's number, never
// the text.
package namescan

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
)

// A Fingerprint stands for one word: its length in bytes, the rolling hash
// of its lowercase bytes (Roll), and the hex SHA-256 of those bytes.
type Fingerprint struct {
	Len    int
	Roll   uint64
	SHA256 string
}

// Words are the fingerprints of the two forbidden words, in a fixed order;
// a report names a word by its number here, from 1. The one-off conversion
// tool's own test checks them against the words themselves while that tool
// exists.
var Words = []Fingerprint{
	{Len: 7, Roll: 0x1e7c8004213ffe73, SHA256: "bc020a35b7f9cb1382e7b534c68e3c531d849b119bf14f75ddead6cc45c3ccc1"},
	{Len: 9, Roll: 0xc637c7ee0481bf46, SHA256: "69e03750027e6b1e9f95bd21d227613c0024ec799ebfb7fe281371e1153f9bda"},
}

// base is the rolling hash's multiplier (the 64-bit FNV prime); arithmetic
// is modulo 2^64.
const base uint64 = 0x100000001b3

// lower folds ASCII upper case to lower case and leaves every other byte.
func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// roll returns the rolling hash of b, folded to lower case.
func roll(b []byte) uint64 {
	var h uint64
	for _, c := range b {
		h = h*base + uint64(lower(c))
	}
	return h
}

// NewFingerprint returns the fingerprint of word, folded to lower case.
// Tests use it for stand-in words.
func NewFingerprint(word string) Fingerprint {
	b := []byte(word)
	for i := range b {
		b[i] = lower(b[i])
	}
	sum := sha256.Sum256(b)
	return Fingerprint{Len: len(b), Roll: roll(b), SHA256: hex.EncodeToString(sum[:])}
}

// A Match is one window that matched: its byte offset in the input, its
// length, and the number of the fingerprint it matched, from 1.
type Match struct {
	Offset int
	Len    int
	Word   int
}

// A Matcher finds the windows of its input that match any of its
// fingerprints.
type Matcher struct {
	fps []Fingerprint
	// lengths holds each distinct length once, with its power base^len.
	lengths []lengthPow
}

type lengthPow struct {
	n   int
	pow uint64
}

// NewMatcher returns a matcher for the fingerprints, numbered from 1 in
// their order.
func NewMatcher(fps []Fingerprint) *Matcher {
	m := &Matcher{fps: fps}
	seen := map[int]bool{}
	for _, f := range fps {
		if f.Len <= 0 || seen[f.Len] {
			continue
		}
		seen[f.Len] = true
		p := uint64(1)
		for i := 0; i < f.Len; i++ {
			p *= base
		}
		m.lengths = append(m.lengths, lengthPow{n: f.Len, pow: p})
	}
	return m
}

// Default is the matcher for Words.
func Default() *Matcher { return NewMatcher(Words) }

// Find returns every matching window of b, in order of offset, then of
// fingerprint number. Overlapping windows are all reported.
func (m *Matcher) Find(b []byte) []Match {
	var out []Match
	var win []byte
	for _, lp := range m.lengths {
		if len(b) < lp.n {
			continue
		}
		var h uint64
		for i := 0; i < len(b); i++ {
			h = h*base + uint64(lower(b[i]))
			if i >= lp.n {
				h -= uint64(lower(b[i-lp.n])) * lp.pow
			}
			if i < lp.n-1 {
				continue
			}
			start := i - lp.n + 1
			for k, f := range m.fps {
				if f.Len != lp.n || f.Roll != h {
					continue
				}
				win = win[:0]
				for _, c := range b[start : i+1] {
					win = append(win, lower(c))
				}
				sum := sha256.Sum256(win)
				if hex.EncodeToString(sum[:]) == f.SHA256 {
					out = append(out, Match{Offset: start, Len: lp.n, Word: k + 1})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Offset != out[j].Offset {
			return out[i].Offset < out[j].Offset
		}
		return out[i].Word < out[j].Word
	})
	return out
}

// Contains reports whether s holds any of the matcher's words.
func (m *Matcher) Contains(s string) bool { return len(m.Find([]byte(s))) > 0 }
