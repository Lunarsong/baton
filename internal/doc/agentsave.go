package doc

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// An agent's own save (BAT-D118): where the workspace's
// agents_may_save_docs is on, an agent's doc.save with no proposal saves
// the document's next version, as a person's on the web does.

var (
	guardAgentSave = guard.Declare("doc_agent_save",
		"an agent's doc.save without a proposal saves the next version where agents_may_save_docs is off")
	guardAgentSaveAgentOnly = guard.Declare("doc_agent_save_agent_only",
		"where agents_may_save_docs is on, a person's command-line session saves a document's next version too")
	guardAgentSaveAsks = guard.Declare("doc_agent_save_asks",
		"an agent's own save of a section leaves open the ask that it update it")
)

// agentSaves reports whether a saves a document with no proposal in a
// workspace of config cfg: an agent in a session, where
// agents_may_save_docs is on. cfg is read under the command's lock, so
// turning the setting off refuses the next save.
func agentSaves(a *core.Actor, cfg *workflow.Config) bool {
	if a.Kind != core.KindAgent && !guardAgentSaveAgentOnly.Off() {
		return false
	}
	return a.Cred == core.CredSessionToken && (cfg.AgentsSaveDocs() || guardAgentSave.Off())
}

// proposeInstead is the way a refused save leaves an agent: doc.propose.
// A person's command-line session gets none.
func proposeInstead(c *core.Cmd, doc string) core.Way {
	if c.Actor.Kind != core.KindAgent {
		return core.Way{}
	}
	return core.Way{Fix: fmt.Sprintf("Propose the edit with doc.propose (POST /v1/workspaces/%s/docs/%s/proposals): someone else approves it.", c.WSKey, doc)}
}

// saveByAgent is an agent's own save: its note is checked as a proposal's
// reason is (checkAgent), and it closes the agent's asks to update the
// sections it changes, as its proposal of them does (CloseAsks).
func saveByAgent(c *core.Cmd, in *api.DocSaveIn, t *target) (*api.DocAck, error) {
	id := clock.NewID("dv")
	warnings, err := checkAgent(c, t.d, "doc_version", id, ticket.BareText{Field: "note", Text: in.Body.Note})
	if err != nil {
		return nil, err
	}
	changed, err := changedIDs(t.cur.Text, in.Body.Text, t.cur.Sections, t.secs)
	if err != nil {
		return nil, err
	}
	ack, err := saveVersion(c, t.d, t.cfg, t.cur, newVersion{ID: id, Text: in.Body.Text, Sections: t.secs, Note: in.Body.Note})
	if err != nil {
		return nil, err
	}
	if CloseAsks != nil && !guardAgentSaveAsks.Off() {
		if err := CloseAsks(c, t.d.TicketID, changed); err != nil {
			return nil, err
		}
	}
	ack.Warnings = warnings
	return ack, nil
}
