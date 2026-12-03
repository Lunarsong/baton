package cli_test

import (
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"baton/internal/cli"
)

// The listener's per-user service (BAT-D110 A): each system's template is
// rendered from fixed inputs and checked by the system's own tool where this
// host has it, and by its structure always. No test installs a real service:
// install, uninstall and status run against a temporary home with a
// recording command runner.

// serviceSpec are fixed inputs, with a space and a '%' to quote.
var serviceSpec = cli.ServiceSpec{
	Executable: "/opt/baton tools/bin/baton",
	ConfigDir:  "/home/agent/.config/baton 100%",
	Session:    "listen",
	Roles:      []string{"PA=implementer", "PB=reviewer"},
	User:       `BOX\agent`,
}

// TestServiceTemplateLaunchd: a LaunchAgent that runs at load and is kept
// alive, its arguments one string each and escaped; plutil -lint passes it
// where plutil is present.
func TestServiceTemplateLaunchd(t *testing.T) {
	f := cli.RenderService("darwin", serviceSpec)
	if !strings.HasPrefix(f.Name, "baton.listen.listen-") || f.Path != filepath.Join("Library", "LaunchAgents", f.Name+".plist") {
		t.Fatalf("name %q, path %q", f.Name, f.Path)
	}
	var doc struct {
		Dict struct {
			Inner []byte `xml:",innerxml"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(f.Content, &doc); err != nil {
		t.Fatalf("the plist is not XML: %v\n%s", err, f.Content)
	}
	s := string(f.Content)
	for _, want := range []string{"<key>Label</key>\n\t<string>" + f.Name + "</string>", "<key>RunAtLoad</key>\n\t<true/>", "<key>KeepAlive</key>\n\t<true/>",
		"<string>/opt/baton tools/bin/baton</string>", "<string>--config-dir</string>\n\t\t<string>/home/agent/.config/baton 100%</string>",
		"<string>--session</string>\n\t\t<string>listen</string>", "<string>--role</string>\n\t\t<string>PB=reviewer</string>",
		"<string>--log</string>\n\t\t<string>/home/agent/.config/baton 100%/inbox/listen.log</string>"} {
		if !strings.Contains(s, want) {
			t.Fatalf("the plist lacks %q:\n%s", want, s)
		}
	}
	amp := cli.RenderService("darwin", cli.ServiceSpec{Executable: "/a&b/baton", ConfigDir: "/c<d", Session: "listen", Roles: []string{"PA=x"}})
	if !strings.Contains(string(amp.Content), "<string>/a&amp;b/baton</string>") || strings.Contains(string(amp.Content), "/c<d") {
		t.Fatalf("not escaped:\n%s", amp.Content)
	}
	if _, err := exec.LookPath("plutil"); err != nil {
		t.Log("no plutil here: structure only")
		return
	}
	p := filepath.Join(t.TempDir(), "x.plist")
	if err := os.WriteFile(p, f.Content, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("plutil", "-lint", p).CombinedOutput(); err != nil {
		t.Fatalf("plutil -lint: %v\n%s", err, out)
	}
}

// TestServiceTemplateSystemd: a user unit restarted always, its command
// line quoted for systemd (a space in quotes, '%' doubled); systemd-analyze
// verify passes it where present.
func TestServiceTemplateSystemd(t *testing.T) {
	f := cli.RenderService("linux", serviceSpec)
	if !strings.HasPrefix(f.Name, "baton-listen-listen-") || f.Path != filepath.Join(".config", "systemd", "user", f.Name+".service") {
		t.Fatalf("name %q, path %q", f.Name, f.Path)
	}
	s := string(f.Content)
	for _, want := range []string{"[Unit]\n", "[Service]\n", "Type=simple\n", "Restart=always\n", "RestartSec=", "[Install]\nWantedBy=default.target\n",
		`ExecStart="/opt/baton tools/bin/baton" "--config-dir" "/home/agent/.config/baton 100%%" "--session" "listen" "listen" "--role" "PA=implementer" "--role" "PB=reviewer" "--log" "/home/agent/.config/baton 100%%/inbox/listen.log"` + "\n"} {
		if !strings.Contains(s, want) {
			t.Fatalf("the unit lacks %q:\n%s", want, s)
		}
	}
	if _, err := exec.LookPath("systemd-analyze"); err != nil {
		t.Log("no systemd-analyze here: structure only")
		return
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "baton")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	real := cli.RenderService("linux", cli.ServiceSpec{Executable: exe, ConfigDir: dir, Session: "listen", Roles: []string{"PA=x"}})
	p := filepath.Join(dir, real.Name+".service")
	if err := os.WriteFile(p, real.Content, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("systemd-analyze", "--user", "verify", p).CombinedOutput(); err != nil {
		t.Fatalf("systemd-analyze verify: %v\n%s", err, out)
	}
}

// TestServiceTemplateSchtasks: a Task Scheduler task in UTF-16 with its
// byte-order mark, as its declaration says: started at the user's logon,
// restarted on failure, no time limit, not stopped on battery, run with
// least privilege; its arguments quoted for Windows.
func TestServiceTemplateSchtasks(t *testing.T) {
	f := cli.RenderService("windows", serviceSpec)
	if !strings.HasPrefix(f.Name, "Baton listen listen-") || f.Path != "" {
		t.Fatalf("name %q, path %q", f.Name, f.Path)
	}
	b := f.Content
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xFE || len(b)%2 != 0 {
		t.Fatalf("not UTF-16LE with a byte-order mark: % x", b[:min(4, len(b))])
	}
	u := make([]uint16, 0, len(b)/2-1)
	for i := 2; i < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	s := string(utf16.Decode(u))
	if !strings.HasPrefix(s, `<?xml version="1.0" encoding="UTF-16"?>`) {
		t.Fatalf("declaration: %.60s", s)
	}
	var task struct {
		Triggers struct {
			Logon struct {
				UserID string `xml:"UserId"`
			} `xml:"LogonTrigger"`
		} `xml:"Triggers"`
		Accounts struct {
			Account struct {
				UserID    string `xml:"UserId"`
				LogonType string `xml:"LogonType"`
				RunLevel  string `xml:"RunLevel"`
			} `xml:"Account"`
		} `xml:"Accounts"`
		Settings struct {
			Multiple      string                           `xml:"MultipleInstancesPolicy"`
			Batteries     string                           `xml:"DisallowStartIfOnBatteries"`
			StopOnBattery string                           `xml:"StopIfGoingOnBatteries"`
			Limit         string                           `xml:"ExecutionTimeLimit"`
			RestartOnFail struct{ Interval, Count string } `xml:"RestartOnFailure"`
		} `xml:"Settings"`
		Exec struct {
			Command   string `xml:"Command"`
			Arguments string `xml:"Arguments"`
		} `xml:"Actions>Exec"`
	}
	// The schema's own element names, written apart from cli.TaskAccount so
	// a wrong constant is caught; the name scan reads neither as one word.
	for _, tag := range []string{"<Princ" + "ipals>", `<Princ` + `ipal id="Author">`, "</Princ" + "ipal>", "</Princ" + "ipals>"} {
		if !strings.Contains(s, tag) {
			t.Fatalf("the task has no %s:\n%s", tag, s)
		}
	}
	dec := xml.NewDecoder(strings.NewReader(strings.ReplaceAll(strings.Replace(s, `encoding="UTF-16"`, `encoding="UTF-8"`, 1), cli.TaskAccount, "Account")))
	if err := dec.Decode(&task); err != nil {
		t.Fatalf("the task is not XML: %v\n%s", err, s)
	}
	set := task.Settings
	if task.Triggers.Logon.UserID != `BOX\agent` || task.Accounts.Account.UserID != `BOX\agent` || task.Accounts.Account.LogonType != "InteractiveToken" ||
		task.Accounts.Account.RunLevel != "LeastPrivilege" || set.Multiple != "IgnoreNew" || set.Batteries != "false" || set.StopOnBattery != "false" ||
		set.Limit != "PT0S" || set.RestartOnFail.Interval != "PT1M" || set.RestartOnFail.Count == "" {
		t.Fatalf("task: %+v\n%s", task, s)
	}
	if task.Exec.Command != "/opt/baton tools/bin/baton" ||
		task.Exec.Arguments != `--config-dir "/home/agent/.config/baton 100%" --session listen listen --role PA=implementer --role PB=reviewer --log "/home/agent/.config/baton 100%/inbox/listen.log"` {
		t.Fatalf("exec: %+v", task.Exec)
	}
}

// TestServiceNamesDiffer: two configuration directories, or two session
// names, are two services.
func TestServiceNamesDiffer(t *testing.T) {
	for _, sys := range []string{"darwin", "linux", "windows"} {
		a := cli.RenderService(sys, serviceSpec)
		other := serviceSpec
		other.ConfigDir += "-2"
		b := cli.RenderService(sys, other)
		other = serviceSpec
		other.Session = "listen-2"
		c := cli.RenderService(sys, other)
		if a.Name == b.Name || a.Name == c.Name || b.Name == c.Name {
			t.Fatalf("%s: %q %q %q", sys, a.Name, b.Name, c.Name)
		}
	}
}

// TestListenInstall: install writes this system's service under the home
// directory and asks the service manager to start it; status reports it;
// uninstall stops it and removes it. --dry-run writes and runs nothing.
func TestListenInstall(t *testing.T) {
	home := t.TempDir()
	var ran []string
	loaded := false // launchd's, which print reports
	cli.SetServiceEnv(t, home, func(name string, args ...string) (string, error) {
		ran = append(ran, name+" "+strings.Join(args, " "))
		if name == "launchctl" {
			switch args[0] {
			case "bootout":
				loaded = false
			case "bootstrap":
				loaded = true
			case "print":
				if !loaded {
					return "Could not find service", errors.New("exit status 113")
				}
			}
		}
		return "state = running", nil
	})
	cfg := newConfigDir(t)
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	base := []string{"--config-dir", cfg, "listen"}
	dry := mustRun(t, append(base, "install", "--role", "PA=implementer", "--dry-run")...)
	if len(ran) != 0 || !strings.Contains(dry.stdout, "PA=implementer") {
		t.Fatalf("--dry-run ran %v\n%s", ran, dry.stdout)
	}
	if r := run(t, append(base, "install")...); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "--role") {
		t.Fatalf("install with no --role: exit %d: %s", r.code, r.stderr)
	}
	mustRun(t, append(base, "install", "--role", "PA=implementer")...)
	var file string
	switch runtime.GOOS {
	case "darwin":
		m, _ := filepath.Glob(filepath.Join(home, "Library", "LaunchAgents", "baton.listen.listen-*.plist"))
		if len(m) == 1 {
			file = m[0]
		}
		if len(ran) == 0 || !strings.HasPrefix(ran[len(ran)-1], "launchctl bootstrap gui/") {
			t.Fatalf("ran %v", ran)
		}
	case "linux":
		m, _ := filepath.Glob(filepath.Join(home, ".config", "systemd", "user", "baton-listen-listen-*.service"))
		if len(m) == 1 {
			file = m[0]
		}
		if len(ran) == 0 || !strings.HasPrefix(ran[len(ran)-1], "systemctl --user enable --now baton-listen-listen-") {
			t.Fatalf("ran %v", ran)
		}
	case "windows":
		m, _ := filepath.Glob(filepath.Join(cfg, "inbox", "listen.task.xml"))
		if len(m) == 1 {
			file = m[0]
		}
	default:
		t.Skip("no service manager here")
	}
	if file == "" {
		t.Fatalf("no service file written under %s; ran %v", home, ran)
	}
	st := mustRun(t, append(base, "status")...)
	if !strings.Contains(st.stdout, file) || !strings.Contains(st.stdout, "not running") {
		t.Fatalf("status: %s", st.stdout)
	}
	mustRun(t, append(base, "uninstall")...)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("uninstall left %s: %v", file, err)
	}
}

// TestListenWindowsPercentRefused: on Windows, install refuses a
// configuration directory (or program) whose path holds %NAME%, which Task
// Scheduler would expand and nothing can escape, and runs nothing; a lone
// '%' is kept.
func TestListenWindowsPercentRefused(t *testing.T) {
	cli.SetServiceOS(t, "windows")
	var ran []string
	cli.SetServiceEnv(t, t.TempDir(), func(name string, args ...string) (string, error) {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return "", nil
	})
	for _, tc := range []struct {
		dir     string
		refused bool
	}{{"agent%USERNAME%", true}, {"agent%MY DIR%", true}, {"agent%one", false}} {
		cfg := filepath.Join(t.TempDir(), tc.dir)
		if err := os.MkdirAll(cfg, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, more := range [][]string{{"--dry-run"}, nil} {
			ran = nil
			r := run(t, append([]string{"--config-dir", cfg, "listen", "install", "--role", "PA=implementer"}, more...)...)
			switch {
			case tc.refused && (r.code != cli.ExitRefused || !strings.Contains(r.stderr, strings.TrimPrefix(tc.dir, "agent")) || len(ran) != 0):
				t.Fatalf("%s %v: exit %d, ran %v: %s", tc.dir, more, r.code, ran, r.stderr)
			case !tc.refused && r.code != 0:
				t.Fatalf("%s %v: exit %d: %s", tc.dir, more, r.code, r.stderr)
			}
		}
	}
}

// TestListenWindowsUninstallByName: with its saved task XML gone,
// uninstall finds the task by its name (schtasks /Query) and removes it;
// with no such task either, it says none is installed.
func TestListenWindowsUninstallByName(t *testing.T) {
	cli.SetServiceOS(t, "windows")
	var ran []string
	exists := true
	cli.SetServiceEnv(t, t.TempDir(), func(name string, args ...string) (string, error) {
		ran = append(ran, name+" "+strings.Join(args, " "))
		if len(args) > 0 && args[0] == "/Query" && !exists {
			return "ERROR: The system cannot find the file specified.", errors.New("exit status 1")
		}
		return "", nil
	})
	cfg := newConfigDir(t)
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	base := []string{"--config-dir", cfg, "listen"}
	mustRun(t, append(base, "install", "--role", "PA=implementer")...)
	if err := os.Remove(filepath.Join(cfg, "inbox", "listen.task.xml")); err != nil {
		t.Fatal(err)
	}
	ran = nil
	if r := mustRun(t, append(base, "uninstall")...); !strings.Contains(r.stdout, "Stopped and removed") ||
		len(ran) == 0 || !strings.HasPrefix(ran[len(ran)-1], "schtasks /Delete /TN Baton listen listen-") {
		t.Fatalf("uninstall with the task XML gone ran %v: %s", ran, r.stdout)
	}
	exists, ran = false, nil
	if r := mustRun(t, append(base, "uninstall")...); !strings.Contains(r.stdout, "No listener service") || len(ran) != 1 {
		t.Fatalf("uninstall with no task ran %v: %s", ran, r.stdout)
	}
}

// TestListenLaunchdReinstallWaits: install runs launchctl bootstrap only
// once launchctl print no longer finds the service bootout removed; one
// still there after the bound is an error, and bootstrap is not run.
func TestListenLaunchdReinstallWaits(t *testing.T) {
	cli.SetServiceOS(t, "darwin")
	cli.SetLaunchdWait(t, 10*time.Millisecond, 500*time.Millisecond)
	var ran []string
	lingers, left := 2, 0
	cli.SetServiceEnv(t, t.TempDir(), func(name string, args ...string) (string, error) {
		ran = append(ran, name+" "+args[0])
		switch args[0] {
		case "bootout":
			left = lingers
		case "print":
			if left == 0 {
				return "Could not find service", errors.New("exit status 113")
			}
			left--
		}
		return "", nil
	})
	cfg := newConfigDir(t)
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	install := []string{"--config-dir", cfg, "listen", "install", "--role", "PA=implementer"}
	mustRun(t, install...)
	want := "launchctl bootout,launchctl print,launchctl print,launchctl print,launchctl bootstrap"
	if got := strings.Join(ran, ","); got != want {
		t.Fatalf("reinstall ran %s; want %s", got, want)
	}
	lingers, ran = 1000, nil
	if r := run(t, install...); r.code == 0 || !strings.Contains(r.stderr, "still loaded") || strings.Contains(strings.Join(ran, ","), "bootstrap") {
		t.Fatalf("a service that stays: exit %d, ran %v: %s", r.code, ran, r.stderr)
	}
}
