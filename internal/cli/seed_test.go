package cli_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"baton/internal/seed"
)

// baton seed dump prints the seed package's data as JSON, without opening a
// database (it takes no --data), so the names check can scan it.
func TestSeedDump(t *testing.T) {
	r := mustRun(t, "seed", "dump")
	var got, want any
	decode(t, r.stdout, &got)
	b, err := json.Marshal(seed.Dump())
	if err != nil {
		t.Fatal(err)
	}
	decode(t, string(b), &want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("seed dump printed\n%s\nwant\n%s", r.stdout, b)
	}
	var keys struct {
		Basic struct{ Key string } `json:"basic"`
		Demo  []struct {
			Key     string
			Tickets []any
		} `json:"demo"`
	}
	decode(t, r.stdout, &keys)
	if keys.Basic.Key != "BASIC" || len(keys.Demo) != 1 || keys.Demo[0].Key != "PA" || len(keys.Demo[0].Tickets) != 6 {
		t.Fatalf("seed dump: %+v", keys)
	}
}
