package cli

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/guard"
)

var (
	guardPrivateDir   = guard.Declare("cli_private_config_dir", "the client uses a configuration directory other users can read")
	guardPrivateFiles = guard.Declare("cli_private_files", "the client writes its token files readable by other users")
	guardInstallID    = guard.Declare("cli_install_id_create", "baton session start --token-file needs an install id that baton enroll made, and makes none")
	guardInstallOnce  = guard.Declare("cli_install_id_once", "the client makes a new install id each time instead of keeping the first")
)

// The files of the configuration directory (plan section 4). Each is
// owner-only: the token files hold secrets, and the install id identifies
// this install.
const (
	// credentialsFile holds the connection token and what enrolment returned.
	credentialsFile = "credentials.json"
	// sessionFile holds the current session and its token; a named session
	// is kept in session-NAME.json (configDir.sessionFile).
	sessionFile = "session.json"
	// installIDFile holds the install id, made once.
	installIDFile = "install-id"
	// lockFile is locked by the commands that change session.json or
	// credentials.json while they talk to the server.
	lockFile = ".lock"
	// lockNoteFile says why the lock's holder keeps it long, and until when
	// (lockNote), for the commands that wait: the lock file cannot be read on
	// Windows while it is held.
	lockNoteFile = ".lock-note"
	// cfAccessFile holds this host's Cloudflare Access service token, for
	// one https server: baton cf-access set writes it from standard input,
	// and every client command sends its headers to that server only. It is
	// named for Cloudflare Access, since a member's access is Baton's own.
	cfAccessFile = "cf-access.json"
)

var guardDirLock = guard.Declare("cli_dir_lock",
	"baton session start, session end and enroll take no lock on the configuration directory, so two starts at once each start a session and the token the other wrote over is left live unrecorded")

// lockWait bounds how long a command waits for another one using the same
// configuration directory: longer than the two requests a start makes. A
// rotation on a line that is down may take longer; the other command then
// fails, and says so.
var lockWait = 3 * requestTimeout

// lockNote is the note of a holder that keeps the lock until a time: that
// time, in RFC 3339, then why, one sentence, which reads as it stands too. A
// command that is killed leaves its note, which says nothing true of a
// later holder past that time.
func lockNote(until time.Time, why string) []byte {
	return fmt.Appendf(nil, "until %s, %s", until.Local().Format(time.RFC3339), why)
}

// lockWhy is what the lock's note says at now, its time as the clock here
// shows it: "" without a note, and for one past its time or with none.
func (d *configDir) lockWhy(now time.Time) string {
	b, err := os.ReadFile(d.file(lockNoteFile))
	if err != nil {
		return ""
	}
	at, why, _ := strings.Cut(strings.TrimPrefix(string(b), "until "), ", ")
	until, err := time.Parse(time.RFC3339, at)
	if err != nil || !now.Before(until) {
		return ""
	}
	return "until " + until.Local().Format("15:04:05") + ", " + why
}

// lock takes the configuration directory's lock, waiting up to lockWait
// while another baton command holds it, so that two commands never both
// find no session held and each start one, the second's token written over
// the first's and left live with no local record (finding
// cli-concurrent-starts-orphan). session start, session end and enroll
// hold it from reading what the directory holds until they have written
// what the server answered. A wait is said on standard error: at once with
// the holder's note (lockWhy), and without one after a second.
func (d *configDir) lock() (unlock func(), err error) {
	if guardDirLock.Off() {
		return func() {}, nil
	}
	began, said := time.Now(), ""
	for {
		unlock, busy, err := tryLock(d.file(lockFile))
		if err != nil {
			return nil, fmt.Errorf("locking %s: %w", d.path, err)
		}
		if !busy {
			// A note left by a command that was killed.
			_ = d.remove(lockNoteFile)
			return unlock, nil
		}
		why := d.lockWhy(time.Now())
		if why == "" && said == "" && time.Since(began) > time.Second {
			why = "another baton command is using it."
		}
		if why != "" && why != said && d.stderr != nil {
			fmt.Fprintf(d.stderr, "Waiting up to %s for %s: %s\n", lockWait, d.path, why)
			said = why
		}
		if time.Since(began) > lockWait {
			return nil, fmt.Errorf("another baton command has been using %s for over %s (it holds %s): wait for it to finish, then run this again",
				d.path, lockWait, d.file(lockFile))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// installIDPattern is api.PatternInstallID.
var installIDPattern = regexp.MustCompile(api.PatternInstallID)

// credentials is what credentials.json holds: the enrolled connection and
// its token.
type credentials struct {
	Server          string                 `json:"server"`
	CAFile          string                 `json:"ca_file,omitempty"`
	InstallID       string                 `json:"install_id"`
	Connection      api.ConnectionEnrolled `json:"connection"`
	ConnectionToken string                 `json:"connection_token"`
}

// sessionState is what session.json holds: the current session and its
// token, and the server and credential kind that started it.
type sessionState struct {
	Server string `json:"server"`
	CAFile string `json:"ca_file,omitempty"`
	// Credential is the kind that started it: connection_token (an agent run)
	// or personal_token (a human CLI session).
	Credential   string          `json:"credential"`
	Session      api.SessionView `json:"session"`
	SessionToken string          `json:"session_token"`
	// Before are the sessions that baton session start --rotate replaced
	// with this one and that may still be live, each with its token, until
	// it has ended; Left the tickets whose claims there got no answer;
	// Unread those that one of this agent's other sessions held, which one
	// not read yet; and RotatedAt when this session started, by this host's
	// clock. A CLI that does not know them leaves them out of what it writes.
	Before    []sessionState `json:"before,omitempty"`
	Left      []string       `json:"left,omitempty"`
	Unread    []string       `json:"unread,omitempty"`
	RotatedAt int64          `json:"rotated_at,omitempty"`
}

// configDir is the client's configuration directory, and the name of the
// session a command acts as: "" for session.json.
type configDir struct {
	path, name string
	stderr     io.Writer
}

// sessionName is a session's name: lower-case letters, digits and '-'.
var sessionName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// sessionFile is the file that holds the session d acts as.
func (d *configDir) sessionFile() string {
	if d.name == "" {
		return sessionFile
	}
	return "session-" + d.name + ".json"
}

// configDir resolves --config-dir, BATON_CONFIG_DIR, or the operating
// system's per-user configuration directory plus baton/, and --session.
func (g *Globals) configDir() (*configDir, error) {
	if g.Session != "" && !sessionName.MatchString(g.Session) {
		return nil, fmt.Errorf("--session (or --name) %q is not a session name: use lower-case letters, digits and '-', at most 32", g.Session)
	}
	p := g.ConfigDir
	if p == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, fmt.Errorf("no per-user configuration directory (%v): pass --config-dir", err)
		}
		p = filepath.Join(base, "baton")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return nil, err
	}
	return &configDir{path: abs, name: g.Session, stderr: g.stderr}, nil
}

// errNoConfig is a configuration directory that does not exist.
var errNoConfig = errors.New("no configuration directory")

// open checks the directory: when create is set and it is missing, it is
// made owner-only; a directory other users can read, write or enter is
// refused, since it holds tokens (plan section 4).
func (d *configDir) open(create bool) error {
	st, err := os.Stat(d.path)
	if errors.Is(err, fs.ErrNotExist) {
		if !create {
			return fmt.Errorf("%w at %s: run baton enroll, or baton session start --token-file", errNoConfig, d.path)
		}
		if err := os.MkdirAll(d.path, 0o700); err != nil {
			return fmt.Errorf("configuration directory: %w", err)
		}
		if err := os.Chmod(d.path, 0o700); err != nil {
			return fmt.Errorf("configuration directory: %w", err)
		}
		st, err = os.Stat(d.path)
	}
	if err != nil {
		return fmt.Errorf("configuration directory: %w", err)
	}
	if !st.IsDir() {
		return fmt.Errorf("configuration directory %s is not a directory", d.path)
	}
	if !guardPrivateDir.Off() {
		if err := checkPrivate(d.path, st.Mode(), "chmod 700"); err != nil {
			return err
		}
	}
	return nil
}

// checkPrivate refuses a file or directory that other users may read,
// write or enter. Windows keeps permissions elsewhere, so nothing is
// checked there.
func checkPrivate(path string, mode fs.FileMode, fix string) error {
	if runtime.GOOS == "windows" || mode.Perm()&0o077 == 0 {
		return nil
	}
	return Exit(ExitRefused, fmt.Errorf("%s is open to other users (mode %04o) and Baton keeps tokens there, so it refuses to use it: run %s %s",
		path, mode.Perm(), fix, path))
}

func (d *configDir) file(name string) string { return filepath.Join(d.path, name) }

// readJSON reads name into v; found is false when the file does not exist.
// A file other users may read is refused.
func (d *configDir) readJSON(name string, v any) (found bool, err error) {
	p := d.file(name)
	st, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := checkPrivate(p, st.Mode(), "chmod 600"); err != nil {
		return false, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, v); err != nil {
		fix := "remove it and enrol or start a session again"
		if name == cursorsFile || name == needsCursorsFile {
			// It holds places alone, no credential.
			fix = "remove it and run this again, and baton needs for what came before"
		}
		return false, fmt.Errorf("%s is damaged (%v): %s", p, err, fix)
	}
	return true, nil
}

// writeJSON replaces name with v, owner-only, through a temporary file and
// a rename, so a reader never sees half a file.
func (d *configDir) writeJSON(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return d.writeFile(name, append(b, '\n'))
}

func (d *configDir) writeFile(name string, b []byte) error {
	f, err := os.CreateTemp(d.path, "."+name+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	mode := fs.FileMode(0o600)
	if guardPrivateFiles.Off() {
		mode = 0o644
	}
	if err := f.Chmod(mode); err != nil && runtime.GOOS != "windows" {
		f.Close()
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, d.file(name))
}

func (d *configDir) remove(name string) error {
	err := os.Remove(d.file(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (d *configDir) credentials() (*credentials, bool, error) {
	var c credentials
	found, err := d.readJSON(credentialsFile, &c)
	if err != nil || !found {
		return nil, found, err
	}
	if c.Server == "" || c.ConnectionToken == "" {
		return nil, false, fmt.Errorf("%s holds no server or connection token", d.file(credentialsFile))
	}
	return &c, true, nil
}

func (d *configDir) session() (*sessionState, bool, error) {
	var s sessionState
	found, err := d.readJSON(d.sessionFile(), &s)
	if err != nil || !found {
		return nil, found, err
	}
	if s.Server == "" || s.SessionToken == "" || s.Session.ID == "" {
		return nil, false, fmt.Errorf("%s holds no server, session or token: remove it, and start a session again", d.file(d.sessionFile()))
	}
	return &s, true, nil
}

// installID returns the install id, making it once when create is set and
// there is none: 26 random characters of Crockford's base32 (plan section
// 4). created says whether this call made it.
func (d *configDir) installID(create bool) (id string, created bool, err error) {
	p := d.file(installIDFile)
	b, err := os.ReadFile(p)
	switch {
	case err == nil && !guardInstallOnce.Off():
		id = strings.TrimSpace(string(b))
		if !installIDPattern.MatchString(id) {
			return "", false, fmt.Errorf("%s does not hold an install id: remove it, and enrol this host again", p)
		}
		return id, false, nil
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return "", false, err
	case !create:
		return "", false, fmt.Errorf("no install id in %s: run baton enroll first", d.path)
	}
	id, err = newInstallID()
	if err != nil {
		return "", false, err
	}
	if err := d.writeFile(installIDFile, []byte(id+"\n")); err != nil {
		return "", false, err
	}
	return id, true, nil
}

// crockford is Crockford's base32 alphabet, as the server's ids use.
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// newInstallID returns 26 random characters of Crockford's base32: 130
// bits. Each byte's low five bits pick one, which is uniform since 256 is a
// multiple of 32.
func newInstallID() (string, error) {
	var b [26]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = crockford[b[i]&31]
	}
	return string(b[:]), nil
}

// readTokenFile reads a personal token from path: one line, refused when
// other users may read the file.
func readTokenFile(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("--token-file: %w", err)
	}
	if err := checkPrivate(path, st.Mode(), "chmod 600"); err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("--token-file: %w", err)
	}
	tok := string(bytes.TrimSpace(b))
	if tok == "" || strings.ContainsAny(tok, " \t\r\n") {
		return "", fmt.Errorf("--token-file %s must hold one token on one line", path)
	}
	return tok, nil
}

// installIDForTokenSession returns the install id for a personal-token
// session, making it when there is none: such a session reports its
// install id, and this host may never have been enrolled (plan section 7).
func (d *configDir) installIDForTokenSession() (string, bool, error) {
	return d.installID(!guardInstallID.Off())
}
