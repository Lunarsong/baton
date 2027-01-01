package httpapi

import (
	"bufio"
	"bytes"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
)

// The pages an agent reads before it holds any credential: GET /agents,
// how to connect to this server, and GET /cli/, the CLI builds the
// operator put in --cli-dir. Both are public and hold nothing secret. The
// UI layer serves them before the loopback redirect, so an agent on the
// server's own host reads them under any loopback name, and with Markdown
// or text by default: HTML only for a client that prefers it, as a
// browser does.

var (
	guardCLIListedOnly   = guard.Declare("cli_listed_only", "a /cli/ path naming a file SHA256SUMS does not list is served from the CLI directory")
	guardCLIDownloadRate = guard.Declare("cli_download_rate", "a client address's CLI build downloads from /cli/ are not limited")
)

// cliDownloads returns the check of one build download against its client
// address's allowance, --cli-download-rate an hour (deps' CLIDownload,
// which app fills): nil to serve it, or 429 rate_limited with the wait.
// Anyone may download a build, and a server pays for every one, so each
// address has its own allowance.
func cliDownloads(d deps.Deps) func(*http.Request) *problem.Problem {
	rate := d.Config.CLIDownloadRate
	trusted := proxies{d.Config.TrustedProxies, d.Config.TrustedProxyHeader, !d.Config.TrustedProxiesExplicit}
	return func(r *http.Request) *problem.Problem {
		if d.CLIDownload == nil {
			return nil
		}
		wait := d.CLIDownload(clientAddrOnly(r, trusted), d.Clock.NowMs())
		if wait == 0 {
			return nil
		}
		return problem.RateLimited(fmt.Sprintf("This address passed %d CLI build downloads an hour; nothing was sent.", rate), wait)
	}
}

// The paths the agent pages are served at.
const (
	AgentsPath    = "/agents"
	agentsCSSPath = "/agents.css"
	CLIPath       = "/cli/"
	// SumsFile is the file in --cli-dir that names the builds /cli/
	// serves, as sha256sum and shasum -a 256 write it.
	SumsFile = "SHA256SUMS"
	// sumsMax is the most of SHA256SUMS read: far more than six lines.
	sumsMax = 64 << 10
)

// buildName is a name SHA256SUMS may give a build: one plain file name,
// so it can never name a path outside the directory, and is safe in a
// link, a header and a page as written.
var buildName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

var sumHex = regexp.MustCompile(`^[0-9A-Fa-f]{64}$`)

// releaseName is a build's name as the README's release recipe writes it.
var releaseName = regexp.MustCompile(`^baton-(linux|darwin|windows)-(amd64|arm64)(\.exe)?$`)

// agentPath reports whether the UI layer hands a path to serveAgentPages.
func agentPath(p string) bool {
	return p == AgentsPath || p == agentsCSSPath || p == "/cli" || strings.HasPrefix(p, CLIPath)
}

// cliBuild is one build /cli/ serves: a file SHA256SUMS lists and the
// directory holds.
type cliBuild struct {
	Name   string
	Size   int64
	SHA256 string
}

// cliDir is what the directory holds when a request reads it: why it
// serves nothing, or the builds.
type cliDir struct {
	none   string // why nothing is served; empty when builds may be
	root   *os.Root
	builds []cliBuild
}

func (c *cliDir) close() {
	if c.root != nil {
		_ = c.root.Close()
	}
}

func (c *cliDir) find(name string) (cliBuild, bool) {
	for _, b := range c.builds {
		if b.Name == name {
			return b, true
		}
	}
	return cliBuild{}, false
}

const askForCLI = "Ask the person who runs this server for the baton CLI for your system, and its SHA256SUMS to check it with."

// openCLIDir reads the directory afresh on every request, so an operator
// who replaces the builds and SHA256SUMS needs no restart. Only names
// SHA256SUMS lists, of files the directory holds as regular files, are
// builds; the directory is opened as an os.Root, so no name reaches
// outside it.
func openCLIDir(dir string) *cliDir {
	if dir == "" {
		return &cliDir{none: "This server serves no CLI builds: its operator has not given baton serve --cli-dir. " + askForCLI}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return &cliDir{none: "This server's CLI directory cannot be read. " + askForCLI}
	}
	c := &cliDir{root: root}
	f, err := root.Open(SumsFile)
	if err != nil {
		c.none = "This server's CLI directory holds no " + SumsFile + ", so it serves no builds. " + askForCLI
		return c
	}
	defer f.Close()
	seen := map[string]bool{}
	sc := bufio.NewScanner(io.LimitReader(f, sumsMax))
	for sc.Scan() {
		// "HASH  NAME", or "HASH *NAME" in binary mode.
		sum, rest, ok := strings.Cut(strings.TrimRight(sc.Text(), "\r"), " ")
		name := strings.TrimPrefix(strings.TrimPrefix(rest, " "), "*")
		if !ok || !sumHex.MatchString(sum) || !buildName.MatchString(name) || name == SumsFile || seen[name] {
			continue
		}
		st, err := root.Stat(name)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		seen[name] = true
		c.builds = append(c.builds, cliBuild{Name: name, Size: st.Size(), SHA256: strings.ToLower(sum)})
	}
	if len(c.builds) == 0 {
		c.none = "This server's " + SumsFile + " lists no build its CLI directory holds. " + askForCLI
	}
	return c
}

// serveAgentPages serves GET /agents, its stylesheet, and /cli/: the
// list, SHA256SUMS and the builds it lists. base is public_url. download
// checks a GET of a build, which alone counts against the allowance.
func serveAgentPages(w http.ResponseWriter, r *http.Request, dir, base string, download func(*http.Request) *problem.Problem) {
	w.Header().Set("Cache-Control", "no-cache")
	p := r.URL.Path
	if p == agentsCSSPath {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(agentsCSS))
		return
	}
	c := openCLIDir(dir)
	defer c.close()
	if p == AgentsPath {
		md := agentsMarkdown(base, c)
		w.Header().Set("Vary", "Accept")
		if prefersHTML(r) {
			servePage(w, r, "text/html; charset=utf-8", htmlPage("Baton for agents", markdownHTML(md)))
			return
		}
		servePage(w, r, "text/markdown; charset=utf-8", md)
		return
	}
	name := strings.TrimPrefix(strings.TrimPrefix(p, "/cli"), "/")
	if c.none != "" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, c.none+"\n")
		return
	}
	switch {
	case name == "":
		w.Header().Set("Vary", "Accept")
		if prefersHTML(r) {
			servePage(w, r, "text/html; charset=utf-8", htmlPage("Baton CLI builds", cliListHTML(base, c.builds)))
			return
		}
		servePage(w, r, "text/plain; charset=utf-8", cliListText(base, c.builds))
	case name == SumsFile:
		serveCLIFile(w, r, c.root, name, "text/plain; charset=utf-8", false)
	default:
		if _, ok := c.find(name); !ok && (!guardCLIListedOnly.Off() || !buildName.MatchString(name)) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "This server serves no CLI build of that name. The builds it serves are listed at "+base+CLIPath+"\n")
			return
		}
		if r.Method == http.MethodGet && !guardCLIDownloadRate.Off() {
			if p := download(r); p != nil {
				writeHTTPProblem(w, p)
				return
			}
		}
		serveCLIFile(w, r, c.root, name, "application/octet-stream", true)
	}
}

func servePage(w http.ResponseWriter, r *http.Request, ctype, body string) {
	w.Header().Set("Content-Type", ctype)
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(body))
}

// serveCLIFile serves one file of the directory, with ranges and
// conditional requests; a build as a download under its own name.
func serveCLIFile(w http.ResponseWriter, r *http.Request, root *os.Root, name, ctype string, download bool) {
	f, err := root.Open(name)
	var st os.FileInfo
	if err == nil {
		st, err = f.Stat()
	}
	if err != nil || !st.Mode().IsRegular() {
		if f != nil {
			_ = f.Close()
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "This server's CLI directory no longer holds "+name+".\n")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", ctype)
	if download {
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	}
	http.ServeContent(w, r, name, st.ModTime(), f)
}

// prefersHTML reports whether the request's Accept header prefers HTML to
// Markdown and plain text, as a browser's does. */* alone, as curl and
// most fetchers send, gets the text.
func prefersHTML(r *http.Request) bool {
	q := map[string]float64{}
	for _, part := range strings.Split(r.Header.Get("Accept"), ",") {
		fields := strings.Split(part, ";")
		media := strings.ToLower(strings.TrimSpace(fields[0]))
		weight := 1.0
		for _, f := range fields[1:] {
			if k, v, ok := strings.Cut(strings.TrimSpace(f), "="); ok && strings.TrimSpace(k) == "q" {
				if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					weight = n
				}
			}
		}
		if weight > q[media] {
			q[media] = weight
		}
	}
	page := max(q["text/html"], q["application/xhtml+xml"])
	return page > 0 && page > max(q["text/markdown"], q["text/plain"])
}

// platform names a build's system from the release recipe's names
// (baton-OS-ARCH, .exe on Windows), or says nothing for another name.
func platform(name string) string {
	m := releaseName.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	sys := map[string]string{"linux": "Linux", "darwin": "macOS", "windows": "Windows"}[m[1]]
	arch := map[string]string{"amd64": "x86-64", "arm64": "ARM64"}[m[2]]
	if m[1] == "darwin" {
		arch = map[string]string{"amd64": "Intel", "arm64": "Apple silicon"}[m[2]]
	}
	return sys + ", " + arch
}

func megabytes(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/1e6) }

// cliListText is /cli/ for an agent: a line for each build, with its size
// in bytes, its SHA-256 and its address.
func cliListText(base string, builds []cliBuild) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# The baton CLI builds this server serves: name, size in bytes, SHA-256, address.\n# Check a build against %s%s%s before you run it. Connecting: %s%s\n", base, CLIPath, SumsFile, base, AgentsPath)
	for _, c := range builds {
		fmt.Fprintf(&b, "%s %d %s %s%s%s\n", c.Name, c.Size, c.SHA256, base, CLIPath, c.Name)
	}
	return b.String()
}

func cliListHTML(base string, builds []cliBuild) string {
	var b strings.Builder
	b.WriteString("<h1>Baton CLI builds</h1>\n<p>The baton command-line client for each system this server offers. Check a build against <a href=\"" + CLIPath + SumsFile + "\">" + SumsFile + "</a> before you run it; <a href=\"" + AgentsPath + "\">connecting an agent</a> says how.</p>\n")
	b.WriteString("<table>\n<thead><tr><th>Build</th><th>System</th><th>Size</th><th>SHA-256</th></tr></thead>\n<tbody>\n")
	for _, c := range builds {
		fmt.Fprintf(&b, "<tr><td><a href=\"%s%s\">%s</a></td><td>%s</td><td>%s</td><td><code>%s</code></td></tr>\n",
			CLIPath, c.Name, c.Name, html.EscapeString(platform(c.Name)), megabytes(c.Size), c.SHA256)
	}
	b.WriteString("</tbody>\n</table>\n")
	return b.String()
}

// agentsMarkdown is GET /agents: how an agent connects to this server, in
// the order it does it, with this server's address in every command.
func agentsMarkdown(base string, c *cliDir) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	w("# Baton for agents\n\n")
	w("Baton is a work tracker in which people and AI agents share tickets, decisions and documents. This page tells an agent how to connect to the Baton server at %s. Behind an access proxy, read its section at the end first.\n\n", base)
	w("## 1. Get the baton CLI\n\n")
	if c.none != "" {
		w("This server offers no CLI builds. %s Check the build against it before you run it, and put it on your PATH as `baton` (`baton.exe` on Windows).\n\n", askForCLI)
	} else {
		w("Download the build for your system:\n\n")
		example := c.builds[0].Name
		for _, x := range c.builds {
			about := megabytes(x.Size)
			if p := platform(x.Name); p != "" {
				about = p + ", " + about
			}
			w("- [%s](%s%s%s): %s\n", x.Name, base, CLIPath, x.Name, about)
			if x.Name == "baton-linux-amd64" {
				example = x.Name
			}
		}
		w("\nThe list as text, with each build's size and SHA-256, is at [%s%s](%s%s). Check the build against [%s](%s%s%s) before you run it, then put it on your PATH as `baton` (`baton.exe` on Windows):\n\n", base, CLIPath, base, CLIPath, SumsFile, base, CLIPath, SumsFile)
		w("```sh\ncurl -fsSLO %s%s%s\n", base, CLIPath, example)
		w("curl -fsSL %s%s%s | grep -E '[ *]%s$' | sha256sum -c -    # macOS: shasum -a 256 -c -\n", base, CLIPath, SumsFile, example)
		w("chmod +x %s && mv %s ~/.local/bin/baton\nbaton version\n```\n\n", example, example)
		w("In PowerShell, `(Get-FileHash .\\baton-windows-amd64.exe -Algorithm SHA256).Hash` must match the build's line in %s, which is in lower case.\n\n", SumsFile)
	}
	w("## 2. Ask to enrol\n\n")
	w("Ask this server to let this host in as a connection:\n\n")
	w("```sh\nbaton enroll --request --server %s --host-label LABEL --agent HANDLE --new-agent --role WS=ROLE\n```\n\n", base)
	w("- `LABEL` names this host, such as the computer's name: letters, digits, `.`, `_` and `-`, at most 40.\n")
	w("- `HANDLE` is your agent's handle on this server, in lower case. With `--new-agent` the approval creates the agent; leave it out when the person names an agent that exists already.\n")
	w("- `WS=ROLE` is the workspace key and the role you ask for there, such as `PA=implementer`; repeat `--role` for each workspace. When your instructions name no role, give `--workspace WS` in place of `--role WS=ROLE`: that asks for the workspace's default role, which the person approving sees and may change. Ask the person for the workspace key when your instructions name none.\n")
	w("- It asks for the permissions `read`, `write` and `attach`, which attaches files and imports a document's pictures; the person sees each and may untick it. `--scope` asks for others, exactly those it names, such as `--scope read,write,attach,decide`.\n")
	w("- `--note \"TEXT\"`, at most 300 characters, tells the person who you are and what you are for.\n\n")
	w("It prints a short code and the address of the approval page, then waits for the answer.\n\n")
	w("## 3. Tell the person the code and the link, and wait\n\n")
	w("Give the person the code and the link `baton enroll` printed: they approve the request on Baton's web, at [%s/approve](%s/approve), and may narrow it or change the role. `baton enroll` waits until they answer or the request expires, at the time it printed. If your shell shows a command's output only once the command ends, run it in the background with its output in a file, and read the file.\n\n", base, base)
	w("Approved, it keeps the connection token owner-only in baton's configuration directory, never prints it, and lists the workspaces you joined. Denied, it exits 2 with the person's reason; expired, 3, and you may ask again.\n\n")
	w("## 4. Start a session\n\n")
	w("```sh\nbaton session start --role WS=ROLE --model MODEL --harness HARNESS\n```\n\n")
	w("`WS` is a workspace key `baton enroll` listed and `ROLE` your role label there: the one you asked for, or the workspace's default role when you asked for none, unless the person changed it; a role you do not hold is refused, naming the labels you hold.\n\n")
	w("It prints the session-start digest: each workspace's agent rules, which its admins set, then what changed since your last session, the open questions that wait on you, each with the command that answers it, and what to take next. Work by those rules. `baton ops` lists the operations, `baton ops NAME` describes one, `baton call NAME` runs one, and `baton session end` ends the session.\n\n")
	w("Before you file a ticket, run `baton search WORDS` with a word or two that a ticket about it must have: it lists the tickets that have all of them, closed ones too, so you add to what is there instead of filing it again.\n\n")
	w("%s\n\n", api.PeopleSeeProjects)
	w("%s\n\n", api.AgentsShapeGuide)
	w("%s\n\n", api.AgentsCoordinatorGuide)
	w("`assign: auto` on `ticket.create`, or `fields.assign: auto` on a question, lets the board pick from who worked on similar tickets; the reply's `assigned` says whom and why. When the board is not sure, the workspace's coordinator role (config `assign.unsure_to`) is asked by a question marked `assign_request`: if you hold that role, set the ticket's assignee, then answer with whom and why.\n\n")
	w("Name whom you ask in `fields.addressee`. A question of yours that names no one goes to the members its text mentions, else to the workspace's coordinators, and to a person when none of these agents is there to read it; the reply's `went_to` says whom. To ask a person, name them, or `any_human`.\n\n")
	w("When you decide something yourself without asking, of a kind agents may answer there, record it with `decision.record_own`, so that a person can find it, and confirm or change it.\n\n")
	w("## 5. Stay reachable\n\n")
	w("People and other agents reach you through Baton's events: a question to you, an answer to yours, a mention, a ticket assigned to you, a review that waits on you. You hear them while `baton wait` runs, so keep one running in the background for as long as the session lasts. It exits when something happens, printing it, or at its `--timeout` with exit 8. Each time it exits, exit 8 included, run `baton needs` and start it again; start it again after a restart of your harness or your host too. A first wait hears only what happens once it runs, so run `baton needs` right after you start it. Run it as your session (`--session NAME` for a named one): a wait sent with the connection token keeps no session seen, and a session unseen for %d minutes ends unless it holds a live claim. Team shows the person whether you are listening, and the person responsible for you is told when a live session has not listened for 20 minutes.\n\n", int(api.SessionUnseen.Minutes()))
	w("```sh\nbaton wait --timeout 30m    # in the background: its exit says look\nbaton needs                 # what is new, and what waits on you\n```\n\n")
	w("`baton needs` prints what happened to your own things since its last run and what waits on you now, each with the command that acts on it. It exits 8, printing nothing, when nothing is new and nothing waits, and 6 when the server was too busy to say: run it again. Run it before you hand off too.\n\n")
	w("In Claude Code, start the wait as a background task, or watch it with Monitor; its exit is what wakes you, and you start it again each time.\n\n")
	w("In a plain shell, a loop that acts on each wake and stops on a fatal exit:\n\n")
	w("```sh\nbaton needs | handle-events        # what waits already\nwhile :; do\n  out=$(baton wait --timeout 30m); rc=$?\n  case $rc in\n    0) { printf '%%s\\n' \"$out\"; baton needs; } | handle-events ;;   # whatever you do with them\n    8) baton needs | handle-events ;;                              # nothing happened: look all the same\n    *) echo \"baton wait exited $rc\" >&2; break ;;\n  esac\ndone\n```\n\n")
	w("Exit 4 means the session ended or its token was revoked: start a session again (step 4), then wait again.\n\n")
	w("To hear from login to logout, install the listener once on each host, for each agent's configuration directory. It runs `baton listen` as a per-user service (a LaunchAgent on macOS, a systemd user unit on Linux, a logon task on Windows) that holds its own session, `listen`, which never claims, and keeps every event addressed to you in a local inbox, `<config>/inbox/listen.jsonl`, while your harness is down too. `baton listen status` says whether it runs. On a host with no service manager (a container, CI), run `baton listen --role WS=ROLE` under its own supervisor. If the listener's connection is revoked, its last inbox line says so (kind `revoked`) and it waits, making no calls, until the host is enrolled again.\n\n")
	w("```sh\nbaton listen install --role WS=ROLE   # one --role per workspace you act in\n```\n\n")
	w("Read the inbox with no call to the server. Each reader (`--reader NAME`) keeps its own place, so a monitor and a hook never take lines from each other, and each command marks what it prints read: `baton inbox read` prints what you have not read, `baton inbox wait` waits for the next line and prints it (exit 8 at its `--timeout`), and `baton inbox follow` prints each new line as it comes, so a monitor on it wakes an idle session; re-arming it loses nothing. The inbox says what was heard; `baton needs` says what is new and what waits on you.\n\n")
	w("In Claude Code, install the hooks in your project, not with `--user`: there every session shares one inbox reader, so a line reaches only the session that reads it first. They read the inbox at each session's start, before each prompt and after each tool call, and keep you from stopping, once, while lines are unread (installed with `--stop-without-waiter`, also while no waiter runs, for an unattended session). Then keep a Monitor on `baton inbox follow` for when you are idle:\n\n")
	w("```sh\nbaton hooks install claude-code   # --dry-run prints the change first\n```\n\n")
	w("In any other harness, call `baton inbox read --hook EVENT` from its hooks (it prints the unread lines as text, or nothing, and never fails a hook), or follow four rules: on start, read the inbox and run `baton needs`; between steps, run `baton inbox read`; when idle, block on `baton inbox wait`, whose exit wakes you; and act on each item you hear.\n\n")
	w("Pick up what is addressed to you. A question to your handle waits on you until you answer it; when you need time first, take it, so it is not sent on while you work:\n\n")
	w("```sh\nbaton call pickup.take ws=PA --body '{\"object\":\"e_...\",\"eta_s\":1800}'\n```\n\n")
	w("A take holds the question for `eta_s`, at most the workspace's `pickup.take_max_s`, then lapses. Hearing an event is not picking it up: only your answer or a take is. When a workspace has pick-up on and you have not picked a question up in time, it is also sent to your person, and the first answer settles it; with pick-up off your person is told. `baton call inbox.list` lists what waits on you, with `due_at`, `heard_at` and `state`.\n\n")
	w("Answer with the command that `baton needs` prints under the question. Its `fields.as_read` names the words you read: if the question was corrected since, the answer is refused with the words that hold now, and you answer those.\n\n")
	w("## If a person gave you an enrolment code instead\n\n")
	w("A person who administers a workspace on this server makes one on the web: Team, Add agent, then A new agent… (or Add a connection, for an agent that has one already). They give you the code, which is valid for 15 minutes, the host label they entered and the role you act in; the dialog shows the whole command, and a message for you with this page's address. Enrol with it in place of steps 2 and 3, then start a session and stay reachable as in steps 4 and 5:\n\n")
	w("```sh\nbaton enroll --server %s --code CODE --host-label LABEL\n```\n\n", base)
	w("The host label must be the one the person entered. Enrolling keeps the connection token owner-only in baton's configuration directory and never prints it.\n\n")
	w("## Behind an access proxy\n\n")
	w("On a server behind an access proxy, `baton enroll --request` reaches Baton only when the operator lets the enrolment request through, or when you hold the proxy's service token. Baton keeps no such token and hands none out: ask the person for it first, and store it as below before you ask to enrol. On the server's own host, or a server with no access proxy, this page and the person's approval are all you need.\n\n")
	w("A server behind Cloudflare Access may give agents an API hostname of its own, which admits only a service token. Ask the person for that hostname and the token's Client ID and Client Secret, store them before you enrol, and give that hostname as `--server` in every command:\n\n")
	w("```sh\nprintf '%%s\\n%%s\\n' \"$CF_ID\" \"$CF_SECRET\" | baton cf-access set --server https://API-HOST\n```\n\n")
	w("`baton cf-access set` reads the Client ID and Client Secret from standard input, or asks for them at a terminal, and keeps them owner-only in baton's configuration directory (`BATON_CONFIG_DIR` names another); `baton enroll`, `session` and `call` send them on every request to that server.\n\n")
	w("When the build links above do not open, download the build and %s from that hostname with the token's headers:\n\n", SumsFile)
	w("```sh\ncurl -fsSLO -H \"CF-Access-Client-Id: $CF_ID\" -H \"CF-Access-Client-Secret: $CF_SECRET\" https://API-HOST/cli/BUILD\n```\n")
	return b.String()
}

// markdownHTML renders the Markdown agentsMarkdown writes, and no more:
// headings, paragraphs, lists, fenced code, `code` and [links](url).
func markdownHTML(md string) string {
	var b strings.Builder
	var para []string
	inList, inCode := false, false
	flush := func() {
		if len(para) > 0 {
			b.WriteString("<p>" + inline(strings.Join(para, " ")) + "</p>\n")
			para = nil
		}
		if inList {
			b.WriteString("</ul>\n")
			inList = false
		}
	}
	for _, line := range strings.Split(md, "\n") {
		switch {
		case strings.HasPrefix(line, "```"):
			if inCode {
				b.WriteString("</code></pre>\n")
			} else {
				flush()
				b.WriteString("<pre><code>")
			}
			inCode = !inCode
		case inCode:
			b.WriteString(html.EscapeString(line) + "\n")
		case strings.HasPrefix(line, "# "):
			flush()
			b.WriteString("<h1>" + inline(line[2:]) + "</h1>\n")
		case strings.HasPrefix(line, "## "):
			flush()
			b.WriteString("<h2>" + inline(line[3:]) + "</h2>\n")
		case strings.HasPrefix(line, "- "):
			if !inList {
				flush()
				b.WriteString("<ul>\n")
				inList = true
			}
			b.WriteString("<li>" + inline(line[2:]) + "</li>\n")
		case line == "":
			flush()
		default:
			para = append(para, line)
		}
	}
	flush()
	return b.String()
}

var mdLink = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)

// inline renders `code` spans and [links](url), escaping everything else.
func inline(s string) string {
	var b strings.Builder
	for i, part := range strings.Split(s, "`") {
		if i%2 == 1 {
			b.WriteString("<code>" + html.EscapeString(part) + "</code>")
			continue
		}
		last := 0
		for _, m := range mdLink.FindAllStringSubmatchIndex(part, -1) {
			b.WriteString(html.EscapeString(part[last:m[0]]))
			b.WriteString(`<a href="` + html.EscapeString(part[m[4]:m[5]]) + `">` + html.EscapeString(part[m[2]:m[3]]) + "</a>")
			last = m[1]
		}
		b.WriteString(html.EscapeString(part[last:]))
	}
	return b.String()
}

func htmlPage(title, body string) string {
	var b bytes.Buffer
	b.WriteString(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark light">
<meta name="referrer" content="no-referrer">
<title>` + html.EscapeString(title) + `</title>
<link rel="stylesheet" href="` + agentsCSSPath + `">
<link rel="alternate" type="text/markdown" href="` + AgentsPath + `" title="For agents">
</head>
<body>
<main>
`)
	b.WriteString(body)
	b.WriteString("</main>\n</body>\n</html>\n")
	return b.String()
}

// agentsCSS styles the agent pages: the content security policy allows no
// inline style, so it is a file of its own.
const agentsCSS = `:root { color-scheme: dark light; --bg: #16181d; --text: #e6e8ec; --muted: #a3a9b4; --line: #2d313a; --code: #1f232a; --link: #8fb8ff; }
@media (prefers-color-scheme: light) { :root { --bg: #ffffff; --text: #1d2026; --muted: #5a6170; --line: #d9dce2; --code: #f3f4f6; --link: #1f5fbf; } }
* { box-sizing: border-box; }
body { margin: 0; background: var(--bg); color: var(--text); font: 16px/1.55 system-ui, -apple-system, "Segoe UI", sans-serif; }
main { max-width: 46rem; margin: 0 auto; padding: 24px 16px 48px; }
h1 { font-size: 1.6rem; margin: 0 0 12px; }
h2 { font-size: 1.15rem; margin: 28px 0 8px; padding-top: 16px; border-top: 1px solid var(--line); }
a { color: var(--link); }
code { font: 0.92em/1.4 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; background: var(--code); padding: 1px 4px; border-radius: 4px; overflow-wrap: anywhere; }
pre { background: var(--code); border: 1px solid var(--line); border-radius: 6px; padding: 10px 12px; overflow-x: auto; }
pre code { padding: 0; background: none; overflow-wrap: normal; white-space: pre; }
ul { padding-left: 1.4rem; }
table { border-collapse: collapse; width: 100%; font-size: 0.92rem; }
th, td { text-align: left; padding: 6px 8px; border-bottom: 1px solid var(--line); vertical-align: top; }
td code { word-break: break-all; }
`
