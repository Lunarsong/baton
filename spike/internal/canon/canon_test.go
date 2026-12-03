package canon

import (
	"encoding/json"
	"testing"
)

func TestMarshal(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`{"b":1,"a":[true,null,"x"]}`, `{"a":[true,null,"x"],"b":1}`},
		{`{"s":"line\nquote\" slash\\ tab\t ctl\u0001 é <>&"}`, `{"s":"line\nquote\" slash\\ tab\t ctl\u0001 é <>&"}`},
		{`{"n":1.0e2,"m":-0,"k":10}`, `{"k":10,"m":0,"n":100}`},
		// UTF-16 ordering: U+FB33 sorts after U+1F600 (a surrogate pair, 0xD83D...).
		{"{\"\\ufb33\":1,\"\\ud83d\\ude00\":2}", "{\"\U0001F600\":2,\"\uFB33\":1}"},
		{`{"u":"\u2028"}`, "{\"u\":\"\u2028\"}"},
	}
	for _, c := range cases {
		v, err := Decode([]byte(c.in))
		if err != nil {
			t.Fatalf("decode %s: %v", c.in, err)
		}
		got, err := Marshal(v)
		if err != nil {
			t.Fatalf("marshal %s: %v", c.in, err)
		}
		if string(got) != c.want {
			t.Errorf("Marshal(%s) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestRefusesNonIntegers(t *testing.T) {
	if _, err := Marshal(map[string]any{"x": json.Number("1.5")}); err == nil {
		t.Fatal("1.5 accepted")
	}
	if _, err := Marshal(map[string]any{"x": string([]byte{0xff})}); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
}

func TestStructsUseJSONTags(t *testing.T) {
	type in struct {
		Title string `json:"title"`
		Key   string `json:"idempotency_key,omitempty"`
		N     int    `json:"n"`
	}
	got := string(MustMarshal(in{Title: "t", N: 3}))
	if got != `{"n":3,"title":"t"}` {
		t.Fatalf("got %s", got)
	}
}
