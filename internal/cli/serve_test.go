package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"baton/internal/app"
	"baton/internal/cli"
	"baton/internal/config"
	"baton/internal/store"
	"baton/internal/testenv"
)

// syncBuffer is a bytes.Buffer safe to write from the server's goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

type server struct {
	stop context.CancelFunc
	// done delivers serve's exit code once; exited closes when it returns.
	done   chan int
	exited chan struct{}
	stderr *syncBuffer
	url    string
}

// hangs is how long a test waits for what a server does in a second or two:
// past it the server hangs, where a loaded computer is only slow.
const hangs = 2 * time.Minute

// serve starts `baton serve` in this process, on args plus a free loopback
// port.
func serve(t *testing.T, args []string) *server {
	t.Helper()
	port := freePort(t)
	ctx, stop := context.WithCancel(context.Background())
	s := &server{stop: stop, done: make(chan int, 1), exited: make(chan struct{}), stderr: &syncBuffer{}, url: fmt.Sprintf("http://127.0.0.1:%d", port)}
	all := append([]string{"serve", "--listen", fmt.Sprintf("127.0.0.1:%d", port)}, args...)
	go func() {
		s.done <- cli.Main(ctx, all, io.Discard, s.stderr)
		close(s.exited)
	}()
	t.Cleanup(func() {
		stop()
		select {
		case <-s.exited:
		case <-time.After(10 * time.Second):
			t.Errorf("serve did not stop within 10 s of its signal")
		}
	})
	return s
}

func get(url string) (int, string) {
	resp, err := http.Get(url)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// `baton serve --data DIR` answers /healthz and /readyz; a second serve on
// the same data refuses to start, naming the instance lock (I22, G2); once
// the first stops on its signal, the data opens again (plan section 12, P0).
func TestServeAnswersHealthzAndRefusesASecond(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		args := []string{"--data", t.TempDir()}
		if eng == store.Postgres {
			args = append(args, "--database-url", testenv.DSN(t, eng))
		}
		first := serve(t, args)
		deadline := time.Now().Add(hangs)
		for {
			if code, _ := get(first.url + "/healthz"); code == 200 {
				break
			}
			select {
			case rc := <-first.done:
				t.Fatalf("serve exited with %d: %s", rc, first.stderr.String())
			default:
			}
			if time.Now().After(deadline) {
				t.Fatalf("/healthz never answered: %s", first.stderr.String())
			}
			time.Sleep(20 * time.Millisecond)
		}
		if code, body := get(first.url + "/readyz"); code != 200 || body != "ready\n" {
			t.Fatalf("/readyz: %d %q", code, body)
		}
		if code, body := get(first.url + "/v1/no-such-thing"); code != 404 || !strings.Contains(body, `"code":"not_found"`) {
			t.Fatalf("an unknown path: %d %s", code, body)
		}
		// On SQLite a start reads the database file into memory once (BAT-293).
		for warmed := eng != store.SQLite; !warmed; time.Sleep(20 * time.Millisecond) {
			if warmed = strings.Contains(first.stderr.String(), `msg="database file read into memory" read_bytes=`); !warmed && time.Now().After(deadline) {
				t.Fatalf("the database file was not read into memory: %s", first.stderr.String())
			}
		}

		second := serve(t, args)
		select {
		case rc := <-second.done:
			if rc == 0 || !strings.Contains(second.stderr.String(), "instance lock") {
				t.Fatalf("the second serve exited %d: %s", rc, second.stderr.String())
			}
		case <-time.After(hangs):
			t.Fatal("a second serve on the same data did not refuse to start")
		}

		first.stop()
		select {
		case rc := <-first.done:
			if rc != 0 {
				t.Fatalf("the first serve exited %d on its signal: %s", rc, first.stderr.String())
			}
		case <-time.After(10 * time.Second):
			t.Fatal("serve did not stop on its signal")
		}
		third := serve(t, args)
		deadline = time.Now().Add(hangs)
		for {
			if code, _ := get(third.url + "/healthz"); code == 200 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("serve did not start again after the first stopped: %s", third.stderr.String())
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
}

// `baton migrate --plan` lists the pending migrations without applying them;
// `baton migrate` applies them, after which none is pending.
func TestMigrate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		args := []string{"--data", t.TempDir()}
		if eng == store.Postgres {
			args = append(args, "--database-url", testenv.DSN(t, eng))
		}
		run := func(extra ...string) string {
			t.Helper()
			var out, errb bytes.Buffer
			if rc := cli.Main(context.Background(), append(append([]string{"migrate"}, args...), extra...), &out, &errb); rc != 0 {
				t.Fatalf("migrate %v: exit %d: %s", extra, rc, errb.String())
			}
			return out.String()
		}
		// Feature packages add migrations in their own number ranges, so
		// the count is read, not fixed: every one is pending on an empty
		// database, and the foundation's four are among them.
		plan := run("--plan", "--json=false")
		var pending, known int
		if m := regexp.MustCompile(`(?m)^(\d+) migrations pending; (\d+) in all$`).FindStringSubmatch(plan); m != nil {
			pending, _ = strconv.Atoi(m[1])
			known, _ = strconv.Atoi(m[2])
		}
		if !strings.Contains(plan, "00001_instance.sql") || pending < 4 || pending != known {
			t.Fatalf("migrate --plan on an empty database:\n%s", plan)
		}
		if out := run("--json=false"); !strings.Contains(out, fmt.Sprintf("%d migrations applied", known)) {
			t.Fatalf("migrate:\n%s", out)
		}
		if out := run("--plan", "--json=false"); !strings.Contains(out, "0 migrations pending") {
			t.Fatalf("migrate --plan after migrating:\n%s", out)
		}
	})
}

// `baton serve --max-poll-wait SECONDS` caps every long-poll (G5): 600 by
// default, event.read's own maximum; 90 behind Cloudflare is accepted, and
// a value outside 1 to 600 is refused before anything starts, exit 2.
func TestMaxPollWaitFlag(t *testing.T) {
	var serveCmd *cobra.Command
	for _, c := range cli.NewRoot(io.Discard, io.Discard).Commands() {
		if c.Name() == "serve" {
			serveCmd = c
		}
	}
	if serveCmd == nil {
		t.Fatal("no serve command")
	}
	f := serveCmd.Flags().Lookup("max-poll-wait")
	if f == nil || f.DefValue != "600" {
		t.Fatalf("--max-poll-wait: %+v; want a flag whose default is 600", f)
	}
	if !strings.Contains(serveCmd.Use, "[--max-poll-wait SECONDS]") {
		t.Errorf("serve's usage does not name --max-poll-wait: %s", serveCmd.Use)
	}
	for _, n := range []string{"0", "601", "-1"} {
		var errb bytes.Buffer
		rc := cli.Main(context.Background(), []string{"serve", "--data", t.TempDir(), "--listen", "127.0.0.1:1", "--max-poll-wait", n}, io.Discard, &errb)
		want := "--max-poll-wait " + n + " must be 1 to 600 seconds: event.read's and event.list's wait is at most 600"
		if rc != cli.ExitRefused || !strings.Contains(errb.String(), want) {
			t.Errorf("--max-poll-wait %s: exit %d, %q; want 2 and %q", n, rc, errb.String(), want)
		}
	}
	s := serve(t, []string{"--data", t.TempDir(), "--max-poll-wait", "90"})
	deadline := time.Now().Add(hangs)
	for {
		if code, _ := get(s.url + "/healthz"); code == 200 {
			break
		}
		select {
		case rc := <-s.done:
			t.Fatalf("serve --max-poll-wait 90 exited with %d: %s", rc, s.stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve --max-poll-wait 90 never answered /healthz: %s", s.stderr.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// `baton serve --read-timeout SECONDS` is the read limit (R225): 5 by
// default, and a value outside 1 to 60, or not a whole number, is refused
// before anything starts, exit 2, as --max-poll-wait's are.
func TestReadTimeoutFlag(t *testing.T) {
	var serveCmd *cobra.Command
	for _, c := range cli.NewRoot(io.Discard, io.Discard).Commands() {
		if c.Name() == "serve" {
			serveCmd = c
		}
	}
	if serveCmd == nil {
		t.Fatal("no serve command")
	}
	if f := serveCmd.Flags().Lookup("read-timeout"); f == nil || f.DefValue != "5" {
		t.Fatalf("--read-timeout: %+v; want a flag whose default is 5", f)
	}
	if !strings.Contains(serveCmd.Use, "[--read-timeout SECONDS]") {
		t.Errorf("serve's usage does not name --read-timeout: %s", serveCmd.Use)
	}
	for n, want := range map[string]string{
		"0":   "--read-timeout 0 must be 1 to 60 seconds: one read's limit is 5 by default",
		"61":  "--read-timeout 61 must be 1 to 60 seconds: one read's limit is 5 by default",
		"-1":  "--read-timeout -1 must be 1 to 60 seconds: one read's limit is 5 by default",
		"2.5": `"2.5" is not a whole number of seconds`,
	} {
		var errb bytes.Buffer
		rc := cli.Main(context.Background(), []string{"serve", "--data", t.TempDir(), "--listen", "127.0.0.1:1", "--read-timeout", n}, io.Discard, &errb)
		code := cli.ExitRefused
		if n == "2.5" {
			code = cli.ExitFailure // a flag that does not parse, as any other
		}
		if rc != code || !strings.Contains(errb.String(), want) {
			t.Errorf("--read-timeout %s: exit %d, %q; want %d and %q", n, rc, errb.String(), code, want)
		}
	}
	// 1 and 60 are taken: what refuses them is the next check, --listen's.
	for _, n := range []string{"1", "60"} {
		var errb bytes.Buffer
		rc := cli.Main(context.Background(), []string{"serve", "--data", t.TempDir(), "--listen", "nowhere", "--read-timeout", n}, io.Discard, &errb)
		if rc != cli.ExitRefused || !strings.Contains(errb.String(), `--listen "nowhere"`) || strings.Contains(errb.String(), "--read-timeout") {
			t.Errorf("--read-timeout %s: exit %d, %q; want it taken, and --listen refused", n, rc, errb.String())
		}
	}
}

// `baton serve --sqlite-map MB` is how much of the SQLite database file the
// reads map into memory (BAT-293): the server's readers have it, its writer
// maps none, and a value outside 0 to 2047 is refused before anything starts.
func TestSQLiteMapFlag(t *testing.T) {
	c := config.Default()
	fs := pflag.NewFlagSet("serve", pflag.ContinueOnError)
	c.BindServe(fs)
	def := 0
	if runtime.GOOS == "darwin" {
		def = 1024
	}
	if c.SQLiteMap != def {
		t.Fatalf("%d MB by default, want %d", c.SQLiteMap, def)
	}
	var help bytes.Buffer
	if rc := cli.Main(context.Background(), []string{"serve", "--help"}, &help, io.Discard); rc != 0 || !strings.Contains(help.String(), "[--sqlite-map MB]") {
		t.Errorf("serve's usage does not name --sqlite-map (exit %d)", rc)
	}
	for _, mb := range []int{0, 1, 1024, 2047} {
		if err := fs.Parse([]string{"--sqlite-map", strconv.Itoa(mb)}); err != nil {
			t.Fatal(err)
		}
		c.Data = t.TempDir()
		a, err := app.New(context.Background(), c, app.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
		if err != nil {
			t.Fatal(err)
		}
		var r, w int64
		errR := a.Deps.Store.R.QueryRowContext(context.Background(), "PRAGMA mmap_size").Scan(&r)
		errW := a.Deps.Store.W.QueryRowContext(context.Background(), "PRAGMA mmap_size").Scan(&w)
		a.Close()
		if errR != nil || errW != nil || r != int64(mb)<<20 || w != 0 {
			t.Errorf("--sqlite-map %d: the readers map %d bytes (%v) and the writer %d (%v)", mb, r, errR, w, errW)
		}
	}
	for _, mb := range []string{"-1", "2048"} {
		var errb bytes.Buffer
		rc := cli.Main(context.Background(), []string{"serve", "--data", t.TempDir(), "--listen", "127.0.0.1:1", "--sqlite-map", mb}, io.Discard, &errb)
		if want := "--sqlite-map " + mb + " must be 0 to 2047"; rc != cli.ExitRefused || !strings.Contains(errb.String(), want) {
			t.Errorf("--sqlite-map %s: exit %d, %q; want %d and %q", mb, rc, errb.String(), cli.ExitRefused, want)
		}
	}
	// 0 and 2047 are taken: what refuses them is the next check, --listen's.
	for _, mb := range []string{"0", "2047"} {
		var errb bytes.Buffer
		rc := cli.Main(context.Background(), []string{"serve", "--data", t.TempDir(), "--listen", "nowhere", "--sqlite-map", mb}, io.Discard, &errb)
		if rc != cli.ExitRefused || !strings.Contains(errb.String(), `--listen "nowhere"`) || strings.Contains(errb.String(), "--sqlite-map") {
			t.Errorf("--sqlite-map %s: exit %d, %q; want it taken, and --listen refused", mb, rc, errb.String())
		}
	}
}

// `baton serve --write-rate N` and `--request-rate N` are A13's limits, a
// credential's writes and requests a minute (R242): 120 and 600 by default,
// set into the limiter's settings, and a value outside 1 to 1,000,000 is
// refused before anything starts, exit 2, as --max-poll-wait's are.
func TestRateFlags(t *testing.T) {
	var serveCmd *cobra.Command
	for _, c := range cli.NewRoot(io.Discard, io.Discard).Commands() {
		if c.Name() == "serve" {
			serveCmd = c
		}
	}
	if serveCmd == nil {
		t.Fatal("no serve command")
	}
	for flag, def := range map[string]string{"write-rate": "120", "request-rate": "600"} {
		if f := serveCmd.Flags().Lookup(flag); f == nil || f.DefValue != def {
			t.Fatalf("--%s: %+v; want a flag whose default is %s", flag, f, def)
		}
		if !strings.Contains(serveCmd.Use, "[--"+flag+" N]") {
			t.Errorf("serve's usage does not name --%s: %s", flag, serveCmd.Use)
		}
	}
	c := config.Default()
	fs := pflag.NewFlagSet("serve", pflag.ContinueOnError)
	c.BindServe(fs)
	if err := fs.Parse([]string{"--write-rate", "7", "--request-rate", "9"}); err != nil || c.RateWrites != 7 || c.RateRequests != 9 {
		t.Errorf("--write-rate 7 --request-rate 9: %v, writes %d, requests %d; want 7 and 9", err, c.RateWrites, c.RateRequests)
	}
	for _, tc := range []struct{ flag, n, want string }{
		{"write-rate", "0", "--write-rate 0 must be 1 to 1000000: a credential's writes a minute, 120 by default"},
		{"write-rate", "-1", "--write-rate -1 must be 1 to 1000000: a credential's writes a minute, 120 by default"},
		{"write-rate", "1000001", "--write-rate 1000001 must be 1 to 1000000: a credential's writes a minute, 120 by default"},
		{"request-rate", "0", "--request-rate 0 must be 1 to 1000000: a credential's requests a minute, 600 by default"},
		{"request-rate", "1000001", "--request-rate 1000001 must be 1 to 1000000: a credential's requests a minute, 600 by default"},
	} {
		var errb bytes.Buffer
		rc := cli.Main(context.Background(), []string{"serve", "--data", t.TempDir(), "--listen", "127.0.0.1:1", "--" + tc.flag, tc.n}, io.Discard, &errb)
		if rc != cli.ExitRefused || !strings.Contains(errb.String(), tc.want) {
			t.Errorf("--%s %s: exit %d, %q; want %d and %q", tc.flag, tc.n, rc, errb.String(), cli.ExitRefused, tc.want)
		}
	}
	// 1 and 1,000,000 are taken: what refuses them is the next check, --listen's.
	for _, flag := range []string{"write-rate", "request-rate"} {
		for _, n := range []string{"1", "1000000"} {
			var errb bytes.Buffer
			rc := cli.Main(context.Background(), []string{"serve", "--data", t.TempDir(), "--listen", "nowhere", "--" + flag, n}, io.Discard, &errb)
			if rc != cli.ExitRefused || !strings.Contains(errb.String(), `--listen "nowhere"`) || strings.Contains(errb.String(), "--"+flag) {
				t.Errorf("--%s %s: exit %d, %q; want it taken, and --listen refused", flag, n, rc, errb.String())
			}
		}
	}
}
