package claim_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/app"
	"baton/internal/clock"
	"baton/internal/restart"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// awayWorld is a world whose server stops and whose computer sleeps: mono
// is the monotonic clock's reading, which a sleep leaves still.
type awayWorld struct {
	*apitest.World
	up   *clock.Uptime
	mono time.Time
	made int
}

// do is one step of d: up, awake, with a tick of the reaper at its end; idle,
// awake with none; off, a stop and a start; crash, one that did not say when
// it stopped; sleep; work, a command.
func (w *awayWorld) do(t *testing.T, what string, d time.Duration) {
	t.Helper()
	switch what {
	case "up", "idle":
		w.Clock.Advance(d)
		w.mono = w.mono.Add(d)
	case "off", "crash": // as app.New does, and Serve at its start and end
		ctx := context.Background()
		save := func(stopped bool) {
			if err := app.SaveUptime(ctx, w.Store(), w.up, w.Clock.NowMs(), stopped); err != nil {
				t.Fatal(err)
			}
		}
		if what == "off" {
			save(true)
		}
		last, err := restart.CheckClock(ctx, w.Store().R, w.Clock.NowMs(), false)
		if err != nil {
			t.Fatal(err)
		}
		w.Clock.Advance(d)
		if w.up, err = app.StoredUptime(ctx, w.Store().R, last, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		save(false)
		ticket.UseUptime(w.up)
		if err := restart.Restarted(ctx, w.App.Deps.Core, w.Store(), w.Clock.NowMs(), nil); err != nil {
			t.Fatal(err)
		}
	case "sleep": // as app's job loop reads it, before each job
		w.up.Look(w.Clock.NowMs(), w.mono)
		w.Clock.Advance(d)
		w.up.Look(w.Clock.NowMs(), w.mono)
	case "work":
		w.made++
		newTicket(t, w.World, 100+w.made)
	default:
		t.Fatalf("no step %q", what)
	}
	if what != "idle" {
		w.RunJob(t, "claim.reap")
	}
}

// TestQuietAway (BAT-282): a ticket stays quiet for an hour, or its hours
// when they are shorter, after the server came back from a stop or its
// computer from a sleep; then it goes back to ready, or its person is asked
// to look at it. One whose wait was over before is left as it was: nobody
// is asked twice, and its card does not read quiet again. That holds over
// several stops, which each start knows of. Guards quiet_away, uptime_kept.
func TestQuietAway(t *testing.T) {
	const h, m = time.Hour, time.Minute
	type step struct {
		do   string
		d    time.Duration
		want string // times are from the claim's end
	}
	cases := []struct {
		what  string
		hours int
		stays bool // its workflow has no way back to ready
		held  bool // its claim is live at the first step, else it ran out a minute before
		steps []step
	}{
		{"over before a stop", 4, false, false, []step{{"up", 4 * h, "ready"}, {"off", 8 * h, "ready"}}},
		{"over during a stop", 4, false, false, []step{{"off", 8 * h, "quiet until 9h1m0s"}, {"up", 59 * m, "quiet until 9h1m0s"}, {"up", m, "ready"}}},
		{"over after a stop", 4, false, false, []step{{"off", h, "quiet until 4h0m0s"}, {"up", 2*h + 58*m, "quiet until 4h0m0s"}, {"up", m, "ready"}}},
		{"over soon after a stop", 4, false, false, []step{{"off", 3*h + 30*m, "quiet until 4h31m0s"}}},
		{"a restart soon after a lapse", 4, false, false, []step{{"off", m, "quiet until 4h0m0s"}}},
		{"two restarts an hour apart", 4, false, false, []step{{"off", 8 * h, "quiet until 9h1m0s"}, {"idle", 59 * m, "quiet until 9h1m0s"}, {"work", 0, "quiet until 9h1m0s"},
			{"off", m, "quiet until 10h1m0s"}, {"up", h, "ready"}}},
		{"no hours", 0, false, true, []step{{"sleep", 8 * h, "ready"}}},
		{"an hour", 1, false, false, []step{{"sleep", 8 * h, "quiet until 9h1m0s"}}},
		{"a week", 168, false, false, []step{{"off", 8 * h, "quiet until 168h0m0s"}, {"sleep", 200 * h, "quiet until 209h1m0s"}, {"up", h, "ready"}}},
		{"two sleeps", 4, false, false, []step{{"sleep", 8 * h, "quiet until 9h1m0s"}, {"up", 30 * m, "quiet until 9h1m0s"}, {"sleep", 10 * m, "quiet until 9h41m0s"}, {"up", h, "ready"}}},
		{"its claim ran out in a sleep", 4, false, true, []step{{"sleep", 8 * h, "quiet until 8h45m0s"}, {"up", h, "ready"}}},
		{"a sleep before the tick that moves it", 4, false, false, []step{{"idle", 4*h - 40*time.Second, "stranded"}, {"sleep", 8 * h, "quiet until 13h0m20s"}}},
		{"stays, asked before a stop", 4, true, false, []step{{"up", 5 * h, "asked at 4h0m0s"}, {"work", 0, "asked at 4h0m0s"}, {"off", 8 * h, "asked at 4h0m0s"}, {"sleep", 8 * h, "asked at 4h0m0s"}}},
		{"stays, over during a stop", 4, true, false, []step{{"off", 8 * h, "quiet until 9h1m0s"}, {"up", 59 * m, "quiet until 9h1m0s"}, {"up", m, "asked at 9h1m0s"},
			{"up", 3 * h, "asked at 9h1m0s"}, {"sleep", h, "asked at 9h1m0s"}}},
		// BAT-289: what one start gave, the next one knows.
		{"stays, a second stop within the hour", 4, true, false, []step{{"off", 8 * h, "quiet until 9h1m0s"}, {"up", 30 * m, "quiet until 9h1m0s"}, {"off", m, "quiet until 9h32m0s"},
			{"up", 59 * m, "quiet until 9h32m0s"}, {"up", m, "asked at 9h32m0s"}, {"up", 2 * h, "asked at 9h32m0s"}, {"off", 8 * h, "asked at 9h32m0s"}}},
		{"stays, asked before a stop and nothing since", 4, true, false, []step{{"up", 5 * h, "asked at 4h0m0s"}, {"off", 8 * h, "asked at 4h0m0s"}, {"up", 2 * h, "asked at 4h0m0s"}, {"off", m, "asked at 4h0m0s"}}},
		{"stays, asked after a stop and nothing since", 4, true, false, []step{{"off", 8 * h, "quiet until 9h1m0s"}, {"up", 2 * h, "asked at 9h1m0s"}, {"off", 8 * h, "asked at 9h1m0s"}}},
		{"stays, a sleep before a stop", 4, true, false, []step{{"sleep", 8 * h, "quiet until 9h1m0s"}, {"up", 2 * h, "asked at 9h1m0s"}, {"off", m, "asked at 9h1m0s"}}},
		{"stays, a crash", 4, true, false, []step{{"off", 8 * h, "quiet until 9h1m0s"}, {"up", 10 * m, "quiet until 9h1m0s"}, {"crash", m, "quiet until 9h12m0s"}, {"up", h, "asked at 9h12m0s"}}},
		{"over before a stop within the hour of another", 4, false, false, []step{{"off", 8 * h, "quiet until 9h1m0s"}, {"idle", 61 * m, "asked at 9h1m0s"}, {"off", m, "ready"}}},
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, c := range cases {
			t.Run(strings.ReplaceAll(c.what, " ", "_"), func(t *testing.T) {
				world := apitest.New(t, engine)
				w := &awayWorld{World: world, up: world.App.Deps.Uptime, mono: time.Now()}
				setQuietHours(t, w.World, c.hours)
				if c.stays {
					noWayBack(t, w.World)
				}
				key := working(t, w.World, w.Agent("impl-1", "host-1", "implementer"), 1)
				end := w.Clock.NowMs() + 15*60_000
				if !c.held {
					w.do(t, "up", 16*m)
				}
				for i, s := range c.steps {
					w.do(t, s.do, s.d)
					if got := awayState(t, w.World, key, end); got != s.want {
						t.Fatalf("step %d, %s %v: %s, want %s", i+1, s.do, s.d, got, s.want)
					}
				}
			})
		}
	})
}

// awayState is what the board and the person's Check say of ticket key,
// with times from end.
func awayState(t *testing.T, w *apitest.World, key string, end int64) string {
	t.Helper()
	from := func(at int64) string { return (time.Duration(at-end) * time.Millisecond).String() }
	state, card := quietCard(t, w, key)
	var asked []string
	var n api.NeedsGetOut
	w.Lead().Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
	for _, s := range n.Sections {
		for _, k := range s.Checks {
			if k.Source == api.CheckClaimStranded && k.Ticket == key {
				asked = append(asked, "asked at "+from(k.At))
			}
		}
	}
	stranded := slices.Contains(card.ClaimFlags, "stranded")
	switch {
	case card.Quiet != nil && !stranded && asked == nil:
		return "quiet until " + from(card.Quiet.Until)
	case stranded && len(asked) == 1:
		return asked[0]
	case stranded && asked == nil:
		return "stranded"
	case state != "in-progress" && card.Quiet == nil && asked == nil:
		return state
	}
	return fmt.Sprintf("in %s, flagged %v, quiet %+v, %v", state, card.ClaimFlags, card.Quiet, asked)
}

// TestQuietAwayTold (BAT-282): every place that names when a quiet ticket
// goes back names the same time after a sleep: the card, the ticket's page,
// its agent's needs.get, digest, notices and stream, and the payload of
// the lapse. Guard quiet_away.
func TestQuietAwayTold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		world := apitest.New(t, engine)
		w := &awayWorld{World: world, up: world.App.Deps.Uptime, mono: time.Now()}
		key := working(t, w.World, w.Agent("impl-1", "host-1", "implementer"), 1)
		w.do(t, "sleep", 8*time.Hour)
		want := w.Clock.NowMs() + 3600_000
		if _, card := quietCard(t, w.World, key); card.Quiet == nil || card.Quiet.Until != want {
			t.Errorf("the card says %+v, want until %d", card.Quiet, want)
		}
		var snap api.Snapshot
		w.Lead().CallQuery("snapshot.get", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &snap)
		if q := snap.Claim.Quiet; q == nil || q.Until != want {
			t.Errorf("the ticket's page says %+v, want until %d", q, want)
		}
		words := "goes back to ready at " + time.UnixMilli(want).UTC().Format("2 Jan 15:04")
		told := readLost(t, w.Agent("impl-1", "host-1", "implementer"), 0)
		for where, lines := range map[string][]string{"needs.get": told.check, "the digest": told.digest, "the notices": told.notices, "the stream": told.stream} {
			if len(lines) != 1 || !strings.Contains(lines[0], words) {
				t.Errorf("%s: %q, want one line with %q", where, lines, words)
			}
		}
		var payload string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE type = 'claim.expired'").Scan(&payload); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(payload, fmt.Sprintf(`"returns_at":%d`, want)) {
			t.Errorf("the lapse says %s, want returns_at %d", payload, want)
		}
	})
}
