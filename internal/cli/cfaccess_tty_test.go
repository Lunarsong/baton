//go:build darwin || linux

package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"baton/internal/cli"
)

// screen is what a pseudo-terminal shows: everything read from its
// controlling end.
type screen struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func watch(m *os.File) *screen {
	s := &screen{}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := m.Read(buf)
			s.mu.Lock()
			s.b.Write(buf[:n])
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s
}

func (s *screen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// waitFor waits until the screen shows text.
func (s *screen) waitFor(t *testing.T, text string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(s.String(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("the terminal never showed %q; it shows %q", text, s.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// ptyPair opens a pseudo-terminal: its controlling end, and its terminal
// end, which the command reads and prompts on.
func ptyPair(t *testing.T) (master, tty *os.File) {
	t.Helper()
	m, name, err := openPTY()
	if err != nil {
		t.Skipf("no pseudo-terminal here: %v", err)
	}
	s, err := os.OpenFile(name, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		m.Close()
		t.Skipf("opening %s: %v", name, err)
	}
	t.Cleanup(func() {
		s.Close()
		m.Close()
	})
	return m, s
}

// echoOn reports whether the pseudo-terminal echoes what is typed. f may
// be either end: both read the one terminal's settings. Once a session
// leader whose controlling terminal it was exits, macOS revokes the
// terminal end's open descriptors, so the controlling end is read then.
func echoOn(t *testing.T, f *os.File) bool {
	t.Helper()
	tios, err := unix.IoctlGetTermios(int(f.Fd()), ioctlGetTermios)
	if err != nil {
		t.Fatal(err)
	}
	return tios.Lflag&unix.ECHO != 0
}

// childEnv names the configuration directory of the child process that
// TestCFAccessSetAtATerminal starts for its Ctrl-C case.
const childEnv = "BATON_TEST_CF_ACCESS_CHILD"

// TestCFAccessSetAtATerminal: at a terminal, cf-access set asks for the
// Client ID and then the Client Secret on standard error, with echo off
// from the first prompt to the last read. The dashboard's two lines pasted
// at once at the first prompt, the two bare values, or a paste whose second
// line comes between the reads, are stored, and the secret appears nowhere
// the terminal shows, nor on standard output. Ctrl-C at the first prompt
// stores nothing and leaves the terminal's echo on (plan section 2.3).
func TestCFAccessSetAtATerminal(t *testing.T) {
	if dir := os.Getenv(childEnv); dir != "" {
		os.Exit(cli.Main(context.Background(), []string{"--config-dir", dir, "cf-access", "set", "--server", "https://baton-api.example.org"}, os.Stdout, os.Stderr))
	}
	const server = "https://baton-api.example.org"
	for name, paste := range map[string]string{
		"the dashboard's two lines": "CF-Access-Client-Id: " + fakeID + "\rCF-Access-Client-Secret: " + fakeSecret + "\r",
		"the two bare values":       fakeID + "\r" + fakeSecret + "\r",
	} {
		t.Run(name, func(t *testing.T) {
			m, tty := ptyPair(t)
			scr := watch(m)
			cfg := newConfigDir(t)
			var out bytes.Buffer
			root := cli.NewRoot(&out, tty)
			root.SetIn(tty)
			root.SetArgs([]string{"--config-dir", cfg, "cf-access", "set", "--server", server})
			done := make(chan error, 1)
			go func() { done <- root.Execute() }()
			scr.waitFor(t, "Client ID (not shown): ")
			// One write, as a paste is.
			if _, err := m.Write([]byte(paste)); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("cf-access set: %v; the terminal shows %q", err, scr.String())
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("cf-access set did not finish; the terminal shows %q", scr.String())
			}
			scr.waitFor(t, "Client Secret (not shown): ")
			time.Sleep(50 * time.Millisecond)
			if shown := scr.String(); strings.Contains(shown, fakeSecret) || strings.Contains(shown, fakeID) {
				t.Fatalf("the terminal showed a value: %q", shown)
			}
			if strings.Contains(out.String(), fakeSecret) || !strings.Contains(out.String(), fakeID) {
				t.Fatalf("standard output: %q", out.String())
			}
			if got := storedAccess(t, cfg); got["client_id"] != fakeID || got["client_secret"] != fakeSecret || got["server"] != server {
				t.Fatalf("stored %v", got)
			}
			if !echoOn(t, tty) {
				t.Fatal("the terminal's echo is off after the command")
			}
		})
	}

	// A paste the terminal delivers in more than one write, as tmux's
	// paste-buffer or a slow-paste setting may: the second line arrives
	// after the Client ID is read and before the Client Secret is asked
	// for, and echo is off then too, so it is not shown.
	t.Run("a paste whose second line comes between the reads", func(t *testing.T) {
		m, tty := ptyPair(t)
		if !echoOn(t, tty) {
			t.Skip("a new pseudo-terminal here starts with echo off")
		}
		scr := watch(m)
		cfg := newConfigDir(t)
		echoBetween := make(chan bool, 1)
		cli.SetBetweenPrompts(t, func() {
			tios, err := unix.IoctlGetTermios(int(tty.Fd()), ioctlGetTermios)
			echoBetween <- err != nil || tios.Lflag&unix.ECHO != 0
			_, _ = m.Write([]byte(fakeSecret + "\r"))
			// The terminal processes the line before the next read.
			time.Sleep(100 * time.Millisecond)
		})
		var out bytes.Buffer
		root := cli.NewRoot(&out, tty)
		root.SetIn(tty)
		root.SetArgs([]string{"--config-dir", cfg, "cf-access", "set", "--server", server})
		done := make(chan error, 1)
		go func() { done <- root.Execute() }()
		scr.waitFor(t, "Client ID (not shown): ")
		if _, err := m.Write([]byte(fakeID + "\r")); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("cf-access set: %v; the terminal shows %q", err, scr.String())
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("cf-access set did not finish; the terminal shows %q", scr.String())
		}
		scr.waitFor(t, "Client Secret (not shown): ")
		time.Sleep(50 * time.Millisecond)
		if <-echoBetween {
			t.Error("echo was on between the two reads")
		}
		if shown := scr.String(); strings.Contains(shown, fakeSecret) || strings.Contains(shown, fakeID) {
			t.Fatalf("the terminal showed a value: %q", shown)
		}
		if got := storedAccess(t, cfg); got["client_id"] != fakeID || got["client_secret"] != fakeSecret {
			t.Fatalf("stored %v", got)
		}
		if !echoOn(t, tty) {
			t.Fatal("the terminal's echo is off after the command")
		}
	})

	t.Run("Ctrl-C at the first prompt", func(t *testing.T) {
		m, tty := ptyPair(t)
		scr := watch(m)
		if !echoOn(t, tty) || !echoOn(t, m) {
			t.Skip("a new pseudo-terminal here starts with echo off")
		}
		cfg := newConfigDir(t)
		cmd := exec.Command(os.Args[0], "-test.run=^TestCFAccessSetAtATerminal$")
		cmd.Env = append(os.Environ(), childEnv+"="+cfg)
		cmd.Stdin, cmd.Stderr = tty, tty
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		scr.waitFor(t, "Client ID (not shown): ")
		if _, err := m.Write([]byte{3}); err != nil {
			t.Fatal(err)
		}
		waited := make(chan error, 1)
		go func() { waited <- cmd.Wait() }()
		var err error
		select {
		case err = <-waited:
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			t.Fatalf("the command did not stop on Ctrl-C; the terminal shows %q", scr.String())
		}
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 130 {
			t.Fatalf("the command ended with %v; want exit 130. The terminal shows %q", err, scr.String())
		}
		scr.waitFor(t, "interrupted; nothing was stored")
		if _, err := os.Stat(filepath.Join(cfg, "cf-access.json")); err == nil {
			t.Fatal("an interrupted set stored a file")
		}
		if !echoOn(t, m) {
			t.Fatal("the terminal's echo is off after Ctrl-C")
		}
	})
}
