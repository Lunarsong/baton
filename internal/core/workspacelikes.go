package core

import (
	"context"
	"strings"
	"unicode"

	"baton/internal/api"
	"baton/internal/store"
)

// likeKeyLen is the length from which two keys one character apart are
// alike: every pair of shorter keys nearly is.
const likeKeyLen = 4

// WorkspaceLikes compares a new workspace's key and name with every
// workspace's, archived ones included: whether the key is used, and one it
// could be taken for. It tells which keys exist: its caller answers for who
// reads that.
func WorkspaceLikes(ctx context.Context, q store.Queryer, key, name string) (*api.WorkspaceFacts, error) {
	rows, err := q.QueryContext(ctx, "SELECT key, name FROM workspace ORDER BY key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []api.WorkspaceLike
	for rows.Next() {
		var w api.WorkspaceLike
		if err := rows.Scan(&w.Key, &w.Name); err != nil {
			return nil, err
		}
		all = append(all, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return factsOf(key, name, all), nil
}

// factsOf compares a proposed key and name with every workspace: the key
// first, then a key that reads the same, the same name, and a key one
// character away.
func factsOf(key, name string, all []api.WorkspaceLike) *api.WorkspaceFacts {
	like := [3]*api.WorkspaceLike{}
	for _, w := range all {
		if w.Key == key {
			return &api.WorkspaceFacts{KeyInUse: true}
		}
		w.SameName = plainName(w.Name) == plainName(name)
		for i, hit := range []bool{readsAs(w.Key) == readsAs(key), w.SameName,
			len(w.Key) >= likeKeyLen && len(key) >= likeKeyLen && oneApart(w.Key, key)} {
			if hit && like[i] == nil {
				like[i] = &w
			}
		}
	}
	for _, w := range like {
		if w != nil {
			return &api.WorkspaceFacts{LooksLike: w}
		}
	}
	return &api.WorkspaceFacts{}
}

// readsAs is a key with each letter that reads as a digit made that digit.
var readsAs = strings.NewReplacer("O", "0", "I", "1", "S", "5", "B", "8", "Z", "2").Replace

// plainName is a name without its letter case, its spacing and what no
// reader sees in it: joiners, which a new name may hold, and blank letters.
func plainName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point) {
			return -1
		}
		return r
	}, s)
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// oneApart reports whether one character changed, added or left out makes
// a of b. Keys are ASCII.
func oneApart(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return i < len(a) && a[i+1:] == b[i+1:]
	}
	return a[i:] == b[i+1:]
}
