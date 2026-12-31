package core

import "strings"

// ReadsAs is a handle or a role label as a person reads it: without its
// letter case and what its pattern allows between words, 0 made o, and 1
// and l made i. Two that read the same can be taken for one another.
func ReadsAs(label string) string { return sameToRead.Replace(strings.ToLower(label)) }

var sameToRead = strings.NewReplacer("-", "", "_", "", ".", "", "0", "o", "1", "i", "l", "i")
