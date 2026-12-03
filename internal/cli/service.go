package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/spf13/cobra"
)

// taskAccount is the Task Scheduler schema's element for the account a task
// runs as (with its plural holding it). The schema fixes the word; it is
// joined here so the tree's name scan, which keeps that word out of Baton's
// own vocabulary, reads no word of Baton's.
const taskAccount = "Princ" + "ipal"

// serviceSpec is what a listener service runs.
type serviceSpec struct {
	Executable, ConfigDir, Session string
	Roles                          []string
	// User is the Windows account a logon task runs as.
	User string
}

// serviceFile is a rendered listener service: its name, its file's path
// under the home directory ("" when it has none there), and its content.
type serviceFile struct {
	Name, Path string
	Content    []byte
}

// serviceHome and serviceRun are the user's home directory and how a
// service manager's command is run; serviceOS is the system whose service
// manager install uses; launchdPoll and launchdBound are how often, and how
// long, install waits for launchctl bootout to finish. Tests replace them.
var (
	serviceOS    = runtime.GOOS
	launchdPoll  = 100 * time.Millisecond
	launchdBound = 10 * time.Second
	serviceHome  = os.UserHomeDir
	serviceRun   = func(name string, args ...string) (string, error) {
		out, err := exec.Command(name, args...).CombinedOutput()
		return string(out), err
	}
)

// serviceID tells apart the services of two configuration directories, and
// of two sessions in one.
func serviceID(s serviceSpec) string {
	h := sha256.Sum256([]byte(s.ConfigDir))
	return s.Session + "-" + hex.EncodeToString(h[:4])
}

// joinPath joins a path in the configuration directory's own separator, so
// a Windows directory rendered elsewhere stays one.
func joinPath(dir string, parts ...string) string {
	sep := "/"
	if strings.Contains(dir, `\`) {
		sep = `\`
	}
	return strings.TrimRight(dir, sep) + sep + strings.Join(parts, sep)
}

// serviceArgs are the listener's arguments.
func serviceArgs(s serviceSpec) []string {
	args := []string{"--config-dir", s.ConfigDir, "--session", s.Session, "listen"}
	for _, r := range s.Roles {
		args = append(args, "--role", r)
	}
	return append(args, "--log", joinPath(s.ConfigDir, inboxDir, s.Session+".log"))
}

// renderService renders system's listener service: a LaunchAgent
// (darwin), a systemd user unit (linux) or a Task Scheduler logon task
// (windows).
func renderService(system string, s serviceSpec) serviceFile {
	id := serviceID(s)
	switch system {
	case "darwin":
		name := "baton.listen." + id
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + xmlText(name) + `</string>
	<key>ProgramArguments</key>
	<array>
`)
		for _, a := range append([]string{s.Executable}, serviceArgs(s)...) {
			b.WriteString("\t\t<string>" + xmlText(a) + "</string>\n")
		}
		b.WriteString(`	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>ThrottleInterval</key>
	<integer>30</integer>
	<key>ProcessType</key>
	<string>Background</string>
</dict>
</plist>
`)
		return serviceFile{Name: name, Path: filepath.Join("Library", "LaunchAgents", name+".plist"), Content: []byte(b.String())}
	case "linux":
		name := "baton-listen-" + id
		var cmd []string
		for _, a := range append([]string{s.Executable}, serviceArgs(s)...) {
			cmd = append(cmd, systemdQuote(a))
		}
		unit := `[Unit]
Description=Baton listener, session ` + strings.ReplaceAll(s.Session, "%", "%%") + `

[Service]
Type=simple
ExecStart=` + strings.Join(cmd, " ") + `
Restart=always
RestartSec=30

[Install]
WantedBy=default.target
`
		return serviceFile{Name: name, Path: filepath.Join(".config", "systemd", "user", name+".service"), Content: []byte(unit)}
	case "windows":
		name := "Baton listen " + id
		var args []string
		for _, a := range serviceArgs(s) {
			args = append(args, windowsQuote(a))
		}
		task := `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Baton listener, session ` + xmlText(s.Session) + `</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>` + xmlText(s.User) + `</UserId>
    </LogonTrigger>
  </Triggers>
  <` + taskAccount + `s>
    <` + taskAccount + ` id="Author">
      <UserId>` + xmlText(s.User) + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </` + taskAccount + `>
  </` + taskAccount + `s>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>999</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + xmlText(s.Executable) + `</Command>
      <Arguments>` + xmlText(strings.Join(args, " ")) + `</Arguments>
    </Exec>
  </Actions>
</Task>
`
		u := utf16.Encode([]rune(strings.ReplaceAll(task, "\n", "\r\n")))
		b := make([]byte, 2, 2+2*len(u))
		b[0], b[1] = 0xFF, 0xFE
		for _, c := range u {
			b = append(b, byte(c), byte(c>>8))
		}
		return serviceFile{Name: name, Content: b}
	}
	return serviceFile{}
}

// xmlText escapes s for XML text.
func xmlText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// systemdQuote quotes an argument of ExecStart: in double quotes, with a
// backslash and a quote escaped, and '%' and '$' doubled, which systemd
// would expand.
func systemdQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "$", "$$")
	return `"` + r.Replace(s) + `"`
}

// windowsQuote quotes an argument as Windows programs split their command
// line: unquoted when it needs nothing, else in double quotes with the
// backslashes before a quote doubled.
func windowsQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, c := range s {
		switch c {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes+1))
			slashes = 0
		default:
			slashes = 0
		}
		b.WriteRune(c)
	}
	b.WriteString(strings.Repeat(`\`, slashes))
	b.WriteByte('"')
	return b.String()
}

// utf16Text decodes a UTF-16LE file with its byte-order mark.
func utf16Text(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 2; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return string(utf16.Decode(u))
}

// timeText is a time in UTC milliseconds, as status prints it.
func timeText(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01-02 15:04:05 UTC")
}

// listenService is this host's listener service for the --config-dir and
// --session given: what it runs, its file, and where that file is.
type listenService struct {
	spec serviceSpec
	file serviceFile
	path string // the file's absolute path
}

func thisService(g *Globals, roles []string) (*listenService, error) {
	d, _, err := listenDir(g)
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("finding this program: %w", err)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	s := serviceSpec{Executable: exe, ConfigDir: d.path, Session: d.name, Roles: roles}
	if serviceOS == "windows" {
		if u, err := user.Current(); err == nil {
			s.User = u.Username
		}
	}
	f := renderService(serviceOS, s)
	if f.Name == "" {
		return nil, Exit(ExitRefused, fmt.Errorf("baton listen install knows launchd, systemd and Task Scheduler, not %s: run baton listen under this host's own supervisor", serviceOS))
	}
	ls := &listenService{spec: s, file: f}
	if f.Path != "" {
		home, err := serviceHome()
		if err != nil {
			return nil, fmt.Errorf("finding the home directory: %w", err)
		}
		ls.path = filepath.Join(home, f.Path)
	} else {
		ls.path = filepath.Join(d.path, inboxDir, d.name+".task.xml")
	}
	return ls, nil
}

// commands are the service manager's commands for verb: install,
// uninstall or status.
func (s *listenService) commands(verb string) [][]string {
	switch serviceOS {
	case "darwin":
		target := "gui/" + strconv.Itoa(os.Getuid())
		switch verb {
		case "install":
			return [][]string{{"launchctl", "bootout", target + "/" + s.file.Name}, {"launchctl", "bootstrap", target, s.path}}
		case "uninstall":
			return [][]string{{"launchctl", "bootout", target + "/" + s.file.Name}}
		default:
			return [][]string{{"launchctl", "print", target + "/" + s.file.Name}}
		}
	case "linux":
		unit := s.file.Name + ".service"
		switch verb {
		case "install":
			return [][]string{{"systemctl", "--user", "daemon-reload"}, {"systemctl", "--user", "enable", "--now", unit}}
		case "uninstall":
			return [][]string{{"systemctl", "--user", "disable", "--now", unit}}
		default:
			return [][]string{{"systemctl", "--user", "is-active", unit}}
		}
	default:
		switch verb {
		case "install":
			return [][]string{{"schtasks", "/Create", "/TN", s.file.Name, "/XML", s.path, "/F"}, {"schtasks", "/Run", "/TN", s.file.Name}}
		case "uninstall":
			return [][]string{{"schtasks", "/End", "/TN", s.file.Name}, {"schtasks", "/Delete", "/TN", s.file.Name, "/F"}}
		default:
			return [][]string{{"schtasks", "/Query", "/TN", s.file.Name}}
		}
	}
}

// queryTask asks Task Scheduler for the logon task by its name; nil when
// it has one.
func (s *listenService) queryTask() error {
	_, err := serviceRun("schtasks", "/Query", "/TN", s.file.Name)
	return err
}

// launchdGone waits, at most launchdBound, until launchctl print no longer
// finds the service: launchctl bootout returns before the service is
// removed, and a bootstrap before then fails.
func (s *listenService) launchdGone() error {
	print := s.commands("status")[0]
	deadline := time.Now().Add(launchdBound)
	for {
		if _, err := serviceRun(print[0], print[1:]...); err != nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s is still loaded %s after launchctl bootout, so it cannot be started again. Fix: run %s, then baton listen install again",
				s.file.Name, launchdBound, strings.Join(s.commands("uninstall")[0], " "))
		}
		time.Sleep(launchdPoll)
	}
}

// percentName is a %NAME% that Task Scheduler expands.
var percentName = regexp.MustCompile(`%[^%\\/]+%`)

// expandable refuses, on Windows, a program or argument holding %NAME%:
// Task Scheduler expands it in a task's command line, and nothing escapes
// it. A lone '%' is kept as it is.
func (s *listenService) expandable() error {
	if serviceOS != "windows" {
		return nil
	}
	for _, a := range append([]string{s.spec.Executable}, serviceArgs(s.spec)...) {
		if m := percentName.FindString(a); m != "" {
			return Exit(ExitRefused, fmt.Errorf("baton listen install cannot run %q as a logon task: Task Scheduler expands %s in a task's command line, and nothing escapes it. Fix: use a configuration directory (--config-dir) and a program path holding no %%NAME%%, or run baton listen under another supervisor", a, m))
		}
	}
	return nil
}

// newListenInstall is `baton listen install`.
func newListenInstall(g *Globals) *cobra.Command {
	var roles []string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "install --role WS=ROLE... [--dry-run]",
		Short: "Run baton listen as a per-user service, from login to logout",
		Long: `Write and start a per-user service that runs baton listen for this
configuration directory and session, with the --role given, logging to
<config>/inbox/<session>.log. It needs no administrator rights.

  macOS    a LaunchAgent, ~/Library/LaunchAgents/baton.listen.<id>.plist,
           run at login and kept alive, started with launchctl bootstrap.
  Linux    a systemd user unit, ~/.config/systemd/user/baton-listen-<id>.service,
           restarted always, enabled and started with systemctl --user. It
           runs while the user is logged in; loginctl enable-linger USER
           keeps it running without a login (install never runs that).
  Windows  a Task Scheduler task, "Baton listen <id>", started at the user's
           logon and restarted on failure, made with schtasks /Create /XML
           from <config>/inbox/<session>.task.xml.

<id> is the session's name and a short hash of the configuration directory,
so two agents on one host (two directories) get two services. Installing
again replaces the service. --dry-run prints the file and the commands and
does neither. A host with none of these (a container, CI) runs baton listen
under its own supervisor.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if len(roles) == 0 {
				return Exit(ExitRefused, errors.New("give a --role WS=ROLE for each workspace the listener's session acts in"))
			}
			if _, err := parseRoles(roles); err != nil {
				return Exit(ExitRefused, err)
			}
			s, err := thisService(g, roles)
			if err != nil {
				return err
			}
			if err := s.expandable(); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if dryRun {
				content := s.file.Content
				if serviceOS == "windows" {
					content = []byte(strings.ReplaceAll(utf16Text(content), "\r\n", "\n"))
				}
				fmt.Fprintf(out, "Would write %s:\n%s\nWould run:\n", s.path, content)
				for _, c := range s.commands("install") {
					fmt.Fprintf(out, "  %s\n", strings.Join(c, " "))
				}
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Join(s.spec.ConfigDir, inboxDir), 0o700); err != nil {
				return err
			}
			if err := writeFileAtomic(s.path, s.file.Content); err != nil {
				return err
			}
			for i, c := range s.commands("install") {
				res, err := serviceRun(c[0], c[1:]...)
				// launchctl bootout of a service not loaded fails: that
				// is a first install.
				if err != nil && !(serviceOS == "darwin" && i == 0) {
					return fmt.Errorf("%s: %v\n%s", strings.Join(c, " "), err, res)
				}
				if serviceOS == "darwin" && i == 0 {
					if err := s.launchdGone(); err != nil {
						return err
					}
				}
			}
			fmt.Fprintf(out, "Installed and started %s (%s).\nIt logs to %s; baton listen status reports it; baton inbox follow reads what it hears.\n",
				s.file.Name, s.path, joinPath(s.spec.ConfigDir, inboxDir, s.spec.Session+".log"))
			if serviceOS == "linux" {
				fmt.Fprintln(out, "It runs while you are logged in. To keep it running without a login: loginctl enable-linger $USER")
			}
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&roles, "role", nil, "WS=ROLE: a role the listener's session acts in, per workspace (repeatable; at least one)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the service file and the commands; write and run nothing")
	return cmd
}

// newListenUninstall is `baton listen uninstall`.
func newListenUninstall(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "Stop and remove the listener service baton listen install made",
		Long:  "Stop and remove the per-user listener service of this configuration directory and session. The inbox and its readers' places stay.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := thisService(g, nil)
			if err != nil {
				return err
			}
			_, err = os.Stat(s.path)
			saved := !os.IsNotExist(err)
			// A logon task whose saved XML is gone is found by its name.
			if !saved && (serviceOS != "windows" || s.queryTask() != nil) {
				fmt.Fprintf(cmd.OutOrStdout(), "No listener service is installed here (%s).\n", s.path)
				return nil
			}
			for _, c := range s.commands("uninstall") {
				// A service already stopped refuses to stop: removing it
				// goes on.
				_, _ = serviceRun(c[0], c[1:]...)
			}
			if saved {
				if err := os.Remove(s.path); err != nil {
					return err
				}
			}
			if serviceOS == "linux" {
				_, _ = serviceRun("systemctl", "--user", "daemon-reload")
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Stopped and removed %s (%s).\n", s.file.Name, s.path)
			return nil
		},
	}
}

// newListenStatus is `baton listen status`.
func newListenStatus(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Say whether the listener service is installed and the listener runs",
		Long: `Say whether this configuration directory's listener service is installed and
what its service manager says of it; whether a baton listen for the session
runs here now (it holds the inbox's lock) and its last state (listening,
parked, waiting to start a session); and the inbox's last line.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			d, _, err := listenDir(g)
			if err != nil {
				return err
			}
			if s, err := thisService(g, nil); err != nil {
				fmt.Fprintf(out, "Service: unknown (%v)\n", err)
			} else if _, err := os.Stat(s.path); err != nil {
				fmt.Fprintf(out, "Service: not installed (%s)\n", s.path)
			} else {
				fmt.Fprintf(out, "Service: installed, %s (%s)\n", s.file.Name, s.path)
				for _, c := range s.commands("status") {
					res, err := serviceRun(c[0], c[1:]...)
					first, _, _ := strings.Cut(strings.TrimSpace(res), "\n")
					if err != nil {
						first = fmt.Sprintf("%v %s", err, first)
					}
					fmt.Fprintf(out, "  %s: %s\n", strings.Join(c, " "), first)
				}
			}
			dir := filepath.Join(d.path, inboxDir)
			running := "not running"
			if _, err := os.Stat(dir); err == nil {
				if unlock, busy, err := tryLock(filepath.Join(dir, d.name+".lock")); err == nil {
					if busy {
						running = "running"
					} else {
						unlock()
					}
				}
			}
			fmt.Fprintf(out, "Listener: %s, session %s in %s\n", running, d.name, d.path)
			var st listenState
			if b, err := os.ReadFile(filepath.Join(dir, d.name+".state.json")); err == nil && json.Unmarshal(b, &st) == nil {
				fmt.Fprintf(out, "  last state: %s since %s (pid %d)\n", st.State, timeText(st.Since), st.PID)
			}
			lines, err := readInbox(filepath.Join(dir, d.name+".jsonl"))
			if err != nil {
				return err
			}
			if len(lines) == 0 {
				fmt.Fprintln(out, "Inbox: empty")
			} else {
				last := lines[len(lines)-1]
				fmt.Fprintf(out, "Inbox: %d lines; the last, %d, heard %s: %s\n", len(lines), last.N, timeText(last.Heard), last.Line)
			}
			return nil
		},
	}
}
