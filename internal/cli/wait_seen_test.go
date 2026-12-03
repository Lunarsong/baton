package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWaitSeenREADME: wait's help and the README say what keeps a session
// seen: requests and held long-polls sent with its session token, never the
// connection token's (BAT-28).
func TestWaitSeenREADME(t *testing.T) {
	r := run(t, "wait", "--help")
	if !strings.Contains(r.stdout, "With no\nsession held under that name it sends the connection token, which keeps no\nsession seen: a session unseen for 30 minutes ends unless it holds a live\nclaim.") {
		t.Fatalf("wait's help does not say a wait sent with the connection token keeps no session seen:\n%s", r.stdout)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"A session is seen at each request sent with its session token, and every minute while a long-poll sent with it is held",
		"a request with the connection token, a long-poll included, keeps no session seen and counts as no session's listening",
		"A session ends 24 hours after it starts, after 30 minutes unseen while it holds no live claim, at",
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("README.md does not say %q", want)
		}
	}
}
