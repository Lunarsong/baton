//go:build !race

package testenv

// Race reports whether the tests run under the race detector, which slows
// the SQLite engine, Go here, up to thirty times.
const Race = false
