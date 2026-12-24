package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/client"
	"baton/internal/problem"
)

// soak is one run: the server, the world built on it, and what the checks
// learnt.
type soak struct {
	app     *app.App
	url     string
	hc      *http.Client
	clock   fakeClock
	startMs int64
	jobs    []job
	cancelP int

	wsKeys      []string         // the workspaces the workers write in
	allKeys     []string         // wsKeys and PW, slice 2d's races' workspace (remap.go)
	ws          map[string]int64 // workspace ids by key
	lead        *web             // lead's first web session: the admin's own calls
	follower    *web             // lead's web session for the feed followers
	connections []*connection
	slots       []*slot
	pool        []ticketRef               // the tickets updates and transitions act on
	wf          *workflowModel            // PA's workflow, whose states every workspace shares
	wfs         map[string]*workflowModel // each workspace's workflow, by key
	members     []string                  // handles that are members of every workspace in wsKeys
	specs       map[string]opSpec

	mu          sync.Mutex
	outcomes    map[string]int   // "op: status code"
	statuses    map[string]int   // "status code"
	checks      map[string]int   // case checks that ran, by name
	wins        map[string]int64 // ticket@version -> the event of the write that applied there
	unexpected  []string
	keysSeen    map[string]int64 // stream/actor/key -> its event (checkKeys)
	keysChecked map[int64]int64  // stream -> the last event checkKeys read
	fu          followup         // the slice 2b follow-up's proposals and requests
	at          attachState      // slice 4's uploads
	rm          remapPart        // slice 2d's workspace, PW
	arcs        *arcsSoak        // the arcs step's arcs in PA (arcs.go)
	docs        *docsSoak        // the design documents' document in PA (docs.go)
	requests    atomic.Int64
	busyReads   atomic.Int64 // reads answered 503 busy, retryable (record)
	retries     atomic.Int64 // feed reads a follower sent again after a busy answer
	cancelled   atomic.Int64
	stalls      atomic.Int64
	jobRuns     atomic.Int64
	revocations atomic.Int64
}

// opSpec is what the soak reads of an operation's spec.
type opSpec struct {
	write  bool
	errors map[string]bool
}

// web is a human's web session: its cookie, CSRF token and origin.
type web struct {
	handle    string
	sessionID string
	c         *client.Client
}

// connection is an agent's enrolled connection. Its slots share its token
// and its address.
type connection struct {
	mu      sync.Mutex
	agent   string
	host    string
	addr    string // the client address, sent as X-Forwarded-For
	id      string
	token   string
	install string
	c       *client.Client // no credential; its address
}

// slot is one worker's identity: a human's web session, or an agent's
// session on a connection.
type slot struct {
	human  bool
	handle string
	web    *web
	m      *connection
	roles  []string // an agent's role labels; it acts in one per session

	mu   sync.Mutex
	tok  string // the session token, while it is believed live
	sid  string
	mid  string // the connection the session runs on
	role string // the role the session acts in, in every workspace
}

func (sl *slot) session() (tok, sid, mid, role string) {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	return sl.tok, sl.sid, sl.mid, sl.role
}

// dropSession forgets the session token if it is still tok.
func (sl *slot) dropSession(tok string) {
	sl.mu.Lock()
	if sl.tok == tok {
		sl.tok, sl.sid, sl.mid, sl.role = "", "", "", ""
	}
	sl.mu.Unlock()
}

// ticketRef is one ticket of the pool.
type ticketRef struct {
	ws     string
	number int64
	key    string
}

// The cast and its workspaces.
const (
	leadHandle = "lead"
	devHandle  = "dev-1"
)

var (
	workspaceNames = map[string]string{"PA": "Project A", "PB": "Project B"}
	labels         = []string{"checkout", "docs"}
	agents         = []struct {
		handle string
		hosts  []string
	}{{"impl-1", []string{"box-a", "box-b"}}, {"impl-2", []string{"box-c", "box-d"}}}
	agentRoles = []string{"implementer", "reviewer"}
)

// newClient returns a client of the server with no retries: the soak
// records every answer itself.
func (s *soak) newClient(name string, h http.Header) *client.Client {
	c, err := client.New(client.Options{Server: s.url, Name: name, Header: h, MaxAttempts: 1, HTTP: s.hc})
	fatal(err)
	return c
}

// call sends one operation during set-up and fails the run unless it
// answers want. A busy answer, which changed nothing, is asked again for
// some seconds: a loaded host's, and no part of what the rounds judge.
func (s *soak) call(c *client.Client, op string, params map[string]string, body any, want int) *client.Response {
	res, err := c.Call(context.Background(), op, params, body)
	for try := 1; try < 20 && err == nil && res.Problem != nil && res.Problem.Code == problem.CodeBusy; try++ {
		time.Sleep(250 * time.Millisecond)
		res, err = c.Call(context.Background(), op, params, body)
	}
	if err != nil {
		fatal(fmt.Errorf("set-up: %s: %w", op, err))
	}
	if res.Status != want {
		fatal(fmt.Errorf("set-up: %s: %d %s, want %d", op, res.Status, res.Body, want))
	}
	return res
}

func decode[T any](res *client.Response) T {
	var v T
	if err := json.Unmarshal(res.Body, &v); err != nil {
		fatal(fmt.Errorf("set-up: decoding %s: %w", res.Body, err))
	}
	return v
}

// signedIn returns the web session of a sign-in's answer.
func (s *soak) signedIn(handle string, res *client.Response) *web {
	in := decode[api.SignedIn](res)
	var cookie string
	for _, ck := range (&http.Response{Header: res.Header}).Cookies() {
		if ck.Name == "baton_session" || ck.Name == "__Host-baton_session" {
			cookie = ck.Name + "=" + ck.Value
		}
	}
	if cookie == "" || in.CSRFToken == "" {
		fatal(fmt.Errorf("set-up: %s's sign-in set no cookie or CSRF token", handle))
	}
	h := http.Header{}
	h.Set("Cookie", cookie)
	h.Set("X-CSRF-Token", in.CSRFToken)
	h.Set("Origin", s.url)
	return &web{handle: handle, sessionID: in.Session.ID, c: s.newClient("web", h)}
}

// login signs a human in again: another web session.
func (s *soak) login(handle, password string) *web {
	h := http.Header{}
	h.Set("Origin", s.url)
	res := s.call(s.newClient("web", h), "auth.login", nil, map[string]any{"handle": handle, "password": password}, http.StatusOK)
	return s.signedIn(handle, res)
}

// secret returns n random characters of Crockford base32.
func secret(n int) string {
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		fatal(err)
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// build makes the world through the real operations: lead completes setup
// with the server's setup link; lead creates PA and PB, declares their
// labels and the drill decision kind (decisions.go), creates PW (remap.go),
// invites dev-1, and
// adds the agents, their connections (with the decide scope; enrolled
// from each host's own address and confirmed by lead) and dev-1; then the
// slots: a quarter are web sessions, alternately lead's and dev-1's, the
// rest agent slots spread over the four connections. Lead then creates the
// pool of tickets.
func (s *soak) build(workers int, seed uint64) {
	s.startMs = s.clock.NowMs()
	s.specs = map[string]opSpec{}
	for _, sp := range api.Specs() {
		e := map[string]bool{}
		for _, c := range sp.Errors {
			e[c] = true
		}
		s.specs[sp.Name] = opSpec{write: sp.Method != http.MethodGet, errors: e}
	}
	link, err := os.ReadFile(filepath.Join(s.app.Deps.Config.Data, "setup-link"))
	fatal(err)
	_, token, _ := strings.Cut(strings.TrimSpace(string(link)), "#")
	passwords := map[string]string{leadHandle: "soak-" + secret(20), devHandle: "soak-" + secret(20)}
	res := s.call(s.newClient("web", nil).WithToken(token), "setup.complete", nil,
		map[string]any{"handle": leadHandle, "password": passwords[leadHandle], "workspace_key": "BASIC", "workspace_name": "Basic"}, http.StatusCreated)
	s.lead = s.signedIn(leadHandle, res)
	lead := s.lead.c

	s.ws = map[string]int64{}
	s.wsKeys = []string{"PA", "PB"}
	for _, key := range s.wsKeys {
		s.call(lead, "workspace.create", nil, map[string]any{"key": key, "name": workspaceNames[key], "admin": leadHandle}, http.StatusCreated)
		got := decode[struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}](s.call(lead, "config.get", map[string]string{"ws": key}, nil, http.StatusOK))
		got.Config["labels"] = labels
		withAuthority(got.Config)
		withClaims(got.Config)
		if key == "PB" {
			guardReview(got.Config)
		}
		s.call(lead, "config.change", map[string]string{"ws": key}, map[string]any{"expected_version": got.ConfigVersion, "config": got.Config}, http.StatusOK)
		if s.wfs == nil {
			s.wfs = map[string]*workflowModel{}
		}
		s.wfs[key] = newWorkflowModel(got.Config)
		if s.wf == nil {
			s.wf = s.wfs[key]
		}
		var id int64
		fatal(s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT id FROM workspace WHERE key = ?", key).Scan(&id))
		s.ws[key] = id
	}
	s.remapCreate()
	s.allKeys = append(append([]string(nil), s.wsKeys...), remapWS)

	created := decode[api.PersonCreateOut](s.call(lead, "person.create", nil, map[string]any{"handle": devHandle}, http.StatusCreated))
	_, invite, _ := strings.Cut(created.InvitationLink, "#")
	invite, _, _ = strings.Cut(invite, "&") // the handle follows the token
	res = s.call(s.newClient("web", nil).WithToken(invite), "password.link_accept", nil, map[string]any{"password": passwords[devHandle]}, http.StatusOK)
	dev := s.signedIn(devHandle, res)
	for _, key := range s.allKeys {
		s.call(lead, "member.add", map[string]string{"ws": key}, map[string]any{"handle": devHandle, "access": "member"}, http.StatusCreated)
	}
	s.members = []string{leadHandle, devHandle}

	for i, ag := range agents {
		s.call(lead, "agent.create", nil, map[string]any{"handle": ag.handle}, http.StatusCreated)
		for _, key := range s.allKeys {
			s.call(lead, "member.add", map[string]string{"ws": key}, map[string]any{"handle": ag.handle, "access": "agent", "roles": agentRoles}, http.StatusCreated)
		}
		s.members = append(s.members, ag.handle)
		for j, host := range ag.hosts {
			h := http.Header{}
			addr := fmt.Sprintf("10.%d.%d.11", i+1, j+1)
			h.Set("X-Forwarded-For", addr)
			m := &connection{agent: ag.handle, host: host, addr: addr, c: s.newClient("cli/soak", h)}
			if !s.enrol(m) {
				fatal(fmt.Errorf("set-up: enrolling %s: %v", host, s.unexpectedSnapshot()))
			}
			s.connections = append(s.connections, m)
		}
	}

	// The slots: web sessions first, each a sign-in of its own (the first
	// two reuse the sessions set-up made), then the agent slots.
	humans := max(2, workers/4)
	for i := 0; i < humans; i++ {
		var w *web
		switch {
		case i == 0:
			w = s.lead
		case i == 1:
			w = dev
		case i%2 == 0:
			w = s.login(leadHandle, passwords[leadHandle])
		default:
			w = s.login(devHandle, passwords[devHandle])
		}
		s.slots = append(s.slots, &slot{human: true, handle: w.handle, web: w})
	}
	for i := humans; i < workers; i++ {
		m := s.connections[(i-humans)%len(s.connections)]
		s.slots = append(s.slots, &slot{handle: m.agent, m: m, roles: agentRoles})
	}
	s.follower = s.login(leadHandle, passwords[leadHandle])

	// The pool: twelve tickets in each workspace, by lead, half of them
	// with a goal.
	for _, key := range s.wsKeys {
		for i := 0; i < 12; i++ {
			body := map[string]any{"idempotency_key": fmt.Sprintf("pool:%s:%d", key, i), "title": fmt.Sprintf("Checkout flow case %d", i+1)}
			if i%2 == 0 {
				body["summary"] = map[string]any{"goal": fmt.Sprintf("Case %d totals correctly with every discount.", i+1)}
			}
			ack := decode[api.TicketCreateOut](s.call(lead, "ticket.create", map[string]string{"ws": key}, body, http.StatusCreated))
			_, num, _ := strings.Cut(ack.Ticket.Key, "-")
			var n int64
			fmt.Sscan(num, &n)
			s.pool = append(s.pool, ticketRef{ws: key, number: n, key: ack.Ticket.Key})
		}
	}
	s.remapPool()
	s.followupBuild()
	s.arcsBuild(passwords[leadHandle])
	s.docsBuild()
	fmt.Fprintf(os.Stderr, "soak: world built through the real operations in %s of fake time: %d web and %d agent slots on %d connections, %d pool tickets (seed %d)\n",
		time.Duration(s.clock.NowMs()-s.startMs)*time.Millisecond, humans, workers-humans, len(s.connections), len(s.pool), seed)
}

// guardReview gives PB's move from in-review to awaiting-approval the two
// slice 2a guards Basic does not use: requires_handoff and no_open
// questions, so the soak races them too.
func guardReview(cfg map[string]any) {
	wf, _ := cfg["workflow"].(map[string]any)
	trans, _ := wf["transitions"].([]any)
	for _, x := range trans {
		tr, _ := x.(map[string]any)
		from, _ := tr["from"].([]any)
		if tr["to"] != "awaiting-approval" || len(from) != 1 || from[0] != "in-review" {
			continue
		}
		guards, _ := tr["guards"].(map[string]any)
		if guards == nil {
			guards = map[string]any{}
			tr["guards"] = guards
		}
		guards["requires_handoff"] = true
		no, _ := guards["no_open"].(map[string]any)
		if no == nil {
			no = map[string]any{}
			guards["no_open"] = no
		}
		no["questions"] = true
		return
	}
	fatal(fmt.Errorf("set-up: PB's config has no move from in-review to awaiting-approval"))
}

// model returns a workspace's workflow.
func (s *soak) model(ws string) *workflowModel { return s.wfs[ws] }

// enrol adds a connection for m's agent with connection.add, confirming
// the powers its scopes give, enrols it from m's own address with a new
// install id (connection.enroll), and confirms it as lead, its responsible
// human (connection.confirm). It is called with m.mu held, or before the
// workers start. A keyed connection.add answered by a replay, which
// withholds the code, gets a new code from connection.reissue_code. It
// reports whether every step succeeded; a failure is recorded as
// unexpected.
func (s *soak) enrol(m *connection) bool {
	key := "connection:" + m.host + ":" + secret(8)
	body := map[string]any{"idempotency_key": key, "host_label": m.host, "workspaces": s.allKeys,
		"scopes": []string{"read", "write", "decide", "propose", "provision", "attach"}, "confirm": []string{"decide", "propose", "provision"},
		"address_binding": "subnet", "responsible": leadHandle}
	res := s.until(s.lead.c, "connection.add", map[string]string{"handle": m.agent}, body, http.StatusCreated, http.StatusOK)
	if res == nil {
		return false
	}
	added := decode[api.ConnectionAddOut](res)
	code := added.EnrolmentCode
	if code == "" { // a replay: the code was shown once, to an answer that was lost
		if res = s.until(s.lead.c, "connection.reissue_code", map[string]string{"handle": m.agent, "id": added.Connection.ID}, nil, http.StatusCreated, http.StatusOK); res == nil {
			return false
		}
		code = decode[api.ConnectionReissueCodeOut](res).EnrolmentCode
	}
	install := secret(26)
	if res = s.until(m.c.WithToken(code), "connection.enroll", nil, map[string]any{"install_id": install, "host_label": m.host, "client_version": "1.0.0"},
		http.StatusCreated); res == nil {
		return false
	}
	enrolled := decode[api.ConnectionEnrollOut](res)
	if s.until(s.lead.c, "connection.confirm", map[string]string{"handle": m.agent, "id": added.Connection.ID},
		map[string]any{"expected_version": enrolled.Connection.Version}, http.StatusOK) == nil {
		return false
	}
	m.id, m.token, m.install = added.Connection.ID, enrolled.ConnectionToken, install
	return true
}

// until sends an admin's request on its own, uncancelled, resending it
// while the server answers busy, and returns its answer if it is one of
// want; any other answer is recorded as unexpected, and it returns nil.
// The requests it sends are keyed or harmless to repeat.
func (s *soak) until(c *client.Client, op string, params map[string]string, body any, want ...int) *client.Response {
	for attempt := 0; ; attempt++ {
		res, err := c.Call(context.Background(), op, params, body)
		if err != nil {
			s.bad("%s: transport: %v", op, err)
			return nil
		}
		code := s.record(op, "admin", res, nil)
		for _, w := range want {
			if res.Status == w {
				return res
			}
		}
		if code == "busy" && attempt < 50 {
			time.Sleep(time.Duration(1+attempt) * 5 * time.Millisecond)
			continue
		}
		s.bad("%s: %d %s, want %v", op, res.Status, res.Body, want)
		return nil
	}
}
