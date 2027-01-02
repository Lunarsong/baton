package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/app"
	"baton/internal/registry"
)

// SetAppOptions replaces the options the local commands start the app with,
// until the test ends.
func SetAppOptions(t testing.TB, f func(*cobra.Command) app.Options) {
	t.Helper()
	old := appOptions
	appOptions = f
	t.Cleanup(func() { appOptions = old })
}

// SetLinkFile replaces the hard link baton download puts a new file in
// place with, until the test ends, as a file system without hard links
// fails it.
func SetLinkFile(t testing.TB, f func(oldname, newname string) error) {
	t.Helper()
	old := linkFile
	linkFile = f
	t.Cleanup(func() { linkFile = old })
}

// LocalName is localName, the name baton download gives a file by default.
var LocalName = localName

// TaskAccount is the Task Scheduler element name the service file uses for its account.
const TaskAccount = taskAccount

// SetWindowsNames has LocalName keep to Windows's rules for names, or not,
// until the test ends.
func SetWindowsNames(t testing.TB, on bool) {
	t.Helper()
	old := windowsNames
	windowsNames = on
	t.Cleanup(func() { windowsNames = old })
}

// IsInstanceLocked is isInstanceLocked, for the test that pins its match
// against the store's sentinel error.
var IsInstanceLocked = isInstanceLocked

// CodeRedactionLint is the lint's code as the exit codes know it.
const CodeRedactionLint = codeRedactionLint

// CodeRequiredFieldsMissing is the code baton step ticket reads as a
// create that needs a goal.
const CodeRequiredFieldsMissing = codeRequiredFieldsMissing

// DescribeSession is describeSession, for the test of a session cut to its
// answer's budget.
var DescribeSession = describeSession

// SetDigestOS has the digest in words speak to an agent on system, until
// the test ends.
func SetDigestOS(t testing.TB, system string) {
	t.Helper()
	old := digestOS
	digestOS = system
	t.Cleanup(func() { digestOS = old })
}

// DigestText is digestText, for the test of the digest in words.
var DigestText = digestText

// CheckBody says why the --body among words, a baton call's words from the
// operation on, is no body of that operation: a field it does not have, or
// none given where it takes one. A command without a body is checked by
// baton call itself.
func CheckBody(words []string) error {
	spec, ok := operations().Spec(words[0])
	if !ok {
		return fmt.Errorf("no operation %s", words[0])
	}
	shape, err := registry.InputShape(reflect.TypeOf(spec.In))
	if err != nil || shape.Body == nil && !slices.Contains(words, "--body") {
		return err
	}
	at := slices.Index(words, "--body")
	if at < 0 || at+1 == len(words) {
		return fmt.Errorf("%s takes a body and is given none", words[0])
	}
	in := reflect.TypeOf(spec.In)
	for in.Kind() == reflect.Pointer {
		in = in.Elem()
	}
	d := json.NewDecoder(strings.NewReader(words[at+1]))
	d.DisallowUnknownFields()
	return d.Decode(reflect.New(in.FieldByIndex(shape.Body).Type).Interface())
}

// Operations is the CLI's operation registry, for the test pinning it to
// the client's table.
var Operations = operations

// SetPollUnit makes one second of a server's poll interval last d, until
// the test ends.
func SetPollUnit(t testing.TB, d time.Duration) {
	t.Helper()
	old := pollUnit
	pollUnit = d
	t.Cleanup(func() { pollUnit = old })
}

// SetLockWait makes a command wait at most d for another one using its
// configuration directory, until the test ends.
func SetLockWait(t testing.TB, d time.Duration) {
	t.Helper()
	old := lockWait
	lockWait = d
	t.Cleanup(func() { lockWait = old })
}

// WaitsUntil is waitsUntil, and RequestWaitMax the longest it waits.
var WaitsUntil = waitsUntil

const RequestWaitMax = requestWaitMax

// HoldLock holds the configuration directory's lock until the test ends, as
// a command that writes no note does.
func HoldLock(t testing.TB, dir string) {
	t.Helper()
	unlock, busy, err := tryLock(filepath.Join(dir, lockFile))
	if err != nil || busy {
		t.Fatalf("holding %s's lock: busy %v, %v", dir, busy, err)
	}
	t.Cleanup(unlock)
}

// SetEdgeDelay makes the client's first wait before retrying a proxy's
// error page d, until the test ends.
func SetEdgeDelay(t testing.TB, d time.Duration) {
	t.Helper()
	old := edgeDelay
	edgeDelay = d
	t.Cleanup(func() { edgeDelay = old })
}

// AccessFileForTest is the CLI's cf-access.json struct, for the test that
// formats it.
func AccessFileForTest(server, id, secret string) any {
	return accessFile{Server: server, ClientID: id, ClientSecret: secret}
}

// SetWaitBackoff makes baton wait's back-off start at base and double to
// most, until the test ends.
func SetWaitBackoff(t testing.TB, base, most time.Duration) {
	t.Helper()
	oldBase, oldMax := waitBackoffBase, waitBackoffMax
	waitBackoffBase, waitBackoffMax = base, most
	t.Cleanup(func() { waitBackoffBase, waitBackoffMax = oldBase, oldMax })
}

// WaitCallMax is the longest wait one of baton wait's calls asks for.
const WaitCallMax = waitCallMax

// SetAccessWaitHint makes cf-access set say what it waits for after d of
// standard input that has not ended, until the test ends.
func SetAccessWaitHint(t testing.TB, d time.Duration) {
	t.Helper()
	old := accessWaitHint
	accessWaitHint = d
	t.Cleanup(func() { accessWaitHint = old })
}

// SetBetweenPrompts makes cf-access set run f between its two prompts at a
// terminal, until the test ends.
func SetBetweenPrompts(t testing.TB, f func()) {
	old := betweenPrompts
	betweenPrompts = f
	t.Cleanup(func() { betweenPrompts = old })
}

// ImportPictures is the pictures baton doc import reads for file's body,
// and what it names as not sent.
var ImportPictures = importPictures

// RepoOf is the repo_path and repo_commit baton doc import names for file.
var RepoOf = repoOf

// ServiceSpec is what a listener service runs.
type ServiceSpec = serviceSpec

// ServiceFile is a rendered listener service.
type ServiceFile = serviceFile

// RenderService renders system's listener service for spec.
var RenderService = renderService

func init() {
	// No test reaches a real service manager or the user's home: each
	// that installs sets its own with SetServiceEnv.
	serviceHome = func() (string, error) { return "", errors.New("tests use SetServiceEnv") }
	serviceRun = func(name string, args ...string) (string, error) {
		return "", errors.New("tests use SetServiceEnv, not " + name)
	}
	// Nor a real settings file: baton hooks tests set theirs with
	// SetHooksEnv, or pass --project.
	hooksHome = func() (string, error) { return "", errors.New("tests use SetHooksEnv") }
	hooksCwd = func() (string, error) { return "", errors.New("tests use SetHooksEnv or --project") }
}

// SetHooksEnv has baton hooks use home as the user's home directory and
// cwd as the directory it runs in, until the test ends.
func SetHooksEnv(t testing.TB, home, cwd string) {
	t.Helper()
	oldHome, oldCwd := hooksHome, hooksCwd
	hooksHome = func() (string, error) { return home, nil }
	hooksCwd = func() (string, error) { return cwd, nil }
	t.Cleanup(func() { hooksHome, hooksCwd = oldHome, oldCwd })
}

// SetServiceEnv has baton listen install, uninstall and status use home and
// run, until the test ends.
func SetServiceEnv(t testing.TB, home string, run func(name string, args ...string) (string, error)) {
	t.Helper()
	oldHome, oldRun := serviceHome, serviceRun
	serviceHome = func() (string, error) { return home, nil }
	serviceRun = run
	t.Cleanup(func() { serviceHome, serviceRun = oldHome, oldRun })
}

// SetServiceOS has baton listen install, uninstall and status act as on
// system (darwin, linux or windows), until the test ends.
func SetServiceOS(t testing.TB, system string) {
	t.Helper()
	old := serviceOS
	serviceOS = system
	t.Cleanup(func() { serviceOS = old })
}

// SetLaunchdWait sets how often, and how long, install waits for launchctl
// bootout to finish, until the test ends.
func SetLaunchdWait(t testing.TB, poll, bound time.Duration) {
	t.Helper()
	oldPoll, oldBound := launchdPoll, launchdBound
	launchdPoll, launchdBound = poll, bound
	t.Cleanup(func() { launchdPoll, launchdBound = oldPoll, oldBound })
}

// UploadTimeout is how long baton attach and baton doc import wait, and
// SetUploadTimeout changes it until the test ends.
func UploadTimeout() time.Duration { return uploadTimeout }

func SetUploadTimeout(t testing.TB, d time.Duration) {
	t.Helper()
	old := uploadTimeout
	uploadTimeout = d
	t.Cleanup(func() { uploadTimeout = old })
}

// OwedWords is what baton needs says of a row that waits on its reader.
var OwedWords = owedWords

// SetLook has a wait look every d for what comes by time.
func SetLook(t testing.TB, d time.Duration) {
	old := lookEvery
	lookEvery = d
	t.Cleanup(func() { lookEvery = old })
}

// SetRotateWait replaces the limit of each request of a rotation, until the
// test ends.
func SetRotateWait(t testing.TB, d time.Duration) {
	t.Helper()
	old := rotateWait
	rotateWait = d
	t.Cleanup(func() { rotateWait = old })
}
