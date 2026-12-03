package seed

import "baton/internal/workflow"

// The seeded workspaces' keys and names: neutral, and editable like any
// other workspace's.
const (
	BasicKey  = "BASIC"
	BasicName = workflow.BasicName
	DemoKey   = "PA"
	DemoName  = "Project A"
)

// DemoLabels are the labels Project A declares (plan section 5).
var DemoLabels = []string{"checkout", "docs"}

// Ticket is one --demo ticket: what ticket.create sends, its summary's
// goal (slice 2a: a ticket enters ready only with one), and the state the
// seed then moves it to along the workflow's ordinary edges, with the
// fields entering that state needs.
type Ticket struct {
	Title    string         `json:"title"`
	Type     string         `json:"type"`
	Priority string         `json:"priority"`
	Labels   []string       `json:"labels"`
	Goal     string         `json:"goal,omitempty"`
	State    string         `json:"state"`
	Fields   map[string]any `json:"fields,omitempty"`
}

// Workspace is one seeded workspace.
type Workspace struct {
	Key     string          `json:"key"`
	Name    string          `json:"name"`
	Config  workflow.Config `json:"config"`
	Tickets []Ticket        `json:"tickets"`
}

// Data is the seed's data: the Basic workflow, under the key BASIC, which
// every new workspace starts with, and what --demo adds.
type Data struct {
	Basic Workspace   `json:"basic"`
	Demo  []Workspace `json:"demo"`
}

// Dump returns the seed's data without opening a database, for `baton seed
// dump`, whose output the names check scans.
func Dump() Data {
	return Data{Basic: basic(), Demo: []Workspace{demo()}}
}

func basic() Workspace {
	return Workspace{Key: BasicKey, Name: BasicName, Config: workflow.Normalise(workflow.Basic()), Tickets: []Ticket{}}
}

// demoConfig is Project A's config: Basic, declaring the demo's labels.
func demoConfig() workflow.Config {
	cfg := workflow.Basic()
	cfg.Labels = append([]string(nil), DemoLabels...)
	return workflow.Normalise(cfg)
}

// verified is a verification table the in-review tickets carry.
func verified(evidence string) []any {
	return []any{map[string]any{"check": "unit tests", "result": "pass", "evidence": evidence}}
}

// demo is Project A: six neutral tickets across the states an agent or the
// system may reach without a human's approval. The demo's own ticket is
// therefore PA-7.
func demo() Workspace {
	return Workspace{Key: DemoKey, Name: DemoName, Config: demoConfig(), Tickets: []Ticket{
		{Title: "Checkout flow: show the order total before the payment step", Type: "task", Priority: "normal",
			Labels: []string{"checkout"}, Goal: "The order total, with tax and discounts, shows before the payment step.", State: "backlog"},
		{Title: "Docs: list the board's keyboard shortcuts", Type: "task", Priority: "low",
			Labels: []string{"docs"}, Goal: "Every board shortcut is listed in one table, with what it does.", State: "backlog"},
		{Title: "Checkout flow: keep the basket when a session times out", Type: "bug", Priority: "high",
			Labels: []string{"checkout"}, Goal: "A basket survives a timed-out session and is there after signing in again.", State: "ready"},
		{Title: "Docs: write a quick start for enrolling an agent", Type: "task", Priority: "normal",
			Labels: []string{"docs"}, Goal: "A new agent connection is enrolled and starts a session by following one page.", State: "in-progress"},
		{Title: "Checkout flow: apply the tax after discounts, not before", Type: "bug", Priority: "urgent",
			Labels: []string{"checkout"}, Goal: "Tax is worked out on the discounted total, and the receipt shows it so.", State: "in-review",
			Fields: map[string]any{"head_revision": "4f2a9c1e", "verification": verified("48 of 48 passed")}},
		{Title: "Checkout flow: fit the payment step on small screens", Type: "task", Priority: "high",
			Labels: []string{"checkout"}, Goal: "The payment step fits a 390-pixel-wide screen with no sideways scrolling.", State: "awaiting-approval",
			Fields: map[string]any{"head_revision": "7b3d0e52", "verification": verified("12 of 12 passed")}},
	}}
}
