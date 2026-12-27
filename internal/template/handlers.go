package template

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardTemplateEditors = guard.Declare("template_editors",
		"a member edits, activates or retires a template where the config's templates.editors names admins alone")
	guardTemplateValid = guard.Declare("template_valid",
		"a template version whose fields contradict the config's, repeat a name or a heading, or name an unknown type is stored")
	guardTemplateSize = guard.Declare("template_size",
		"a template version whose fields and sections pass TemplateBodyMax is stored, so template.get can pass 16 KB")
)

// fieldName is a template field's name: a field key, as the config's are.
var fieldName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// edited is template.edited's payload: the version whole.
type edited struct {
	Key        string                `json:"key"`
	Version    int                   `json:"version"`
	TargetKind string                `json:"target_kind"`
	Target     string                `json:"target,omitempty"`
	Fields     []api.TemplateField   `json:"fields"`
	Sections   []api.TemplateSection `json:"sections"`
	BodyHash   string                `json:"body_hash"`
	Proposal   string                `json:"proposal,omitempty"`
}

// activated is template.activated's payload.
type activated struct {
	Key      string `json:"key"`
	Version  int    `json:"version"`
	Previous int    `json:"previous"`
}

// retired is template.retired's payload.
type retired struct {
	Key    string `json:"key"`
	Reason string `json:"reason,omitempty"`
}

// space is the workspace a template command reads: its config.
func config(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, int64, error) {
	var raw string
	var head int64
	if err := q.QueryRowContext(ctx, "SELECT config, event_seq FROM workspace WHERE id = ?", ws).Scan(&raw, &head); err != nil {
		return nil, 0, err
	}
	cfg := &workflow.Config{}
	if err := json.Unmarshal([]byte(raw), cfg); err != nil {
		return nil, 0, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	return cfg, head, nil
}

// requireEditor refuses a member who is no admin where the config's
// templates.editors names admins alone.
func requireEditor(c *core.Cmd) error {
	cfg, _, err := config(c.Ctx, c.Q, c.WS)
	if err != nil {
		return err
	}
	if cfg.TemplateEditors() != "admins" || guardTemplateEditors.Off() {
		return nil
	}
	var access string
	err = c.Q.QueryRowContext(c.Ctx, "SELECT access FROM membership WHERE workspace_id = ? AND actor_id = ?", c.WS, c.Actor.ID).Scan(&access)
	if err != nil && !store.IsNoRows(err) {
		return err
	}
	if access == "admin" {
		return nil
	}
	who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}})
	return c.Refuse(problem.AccessRequired(fmt.Sprintf("%s's config lets admins alone change templates; %s is a %s.", c.WSKey, c.Actor.Handle, access), who))
}

// validate reports what a version breaks (422 template_invalid): a field
// whose name is no field key or repeats one, a type its kind of object
// takes no field of, a checklist without items or items on another type, a
// table without columns or an enum without values, a field the config
// defines otherwise, a heading twice, or a target the config does not have.
func validate(cfg *workflow.Config, existing *tmpl, kind, target string, fields []api.TemplateField, sections []api.TemplateSection) *problem.Problem {
	if guardTemplateValid.Off() {
		return nil
	}
	var vs []problem.Violation
	add := func(field, detail string) {
		vs = append(vs, problem.Violation{Code: problem.CodeTemplateInvalid, Field: field, Detail: detail})
	}
	if existing != nil && existing.TargetKind != kind {
		add("target_kind", fmt.Sprintf("Template %s makes %s; a version of it makes one too.", existing.Key, core.Article(existing.TargetKind)))
	}
	if existing != nil && existing.State == StateRetired {
		add("key", fmt.Sprintf("Template %s is retired; nothing more is made from it, and it takes no new version.", existing.Key))
	}
	switch kind {
	case api.TemplateTicket:
		if target != "" && len(cfg.Types) > 0 && !contains(cfg.Types, target) {
			add("target", fmt.Sprintf("The config has no ticket type %q; it has %s.", target, strings.Join(cfg.Types, ", ")))
		}
	case api.TemplateEntry:
		if target == "" || target == api.EntryDecision || !contains(entryTypes, target) {
			add("target", fmt.Sprintf("An entry template names the entry type it makes: one of %s.", strings.Join(entryTypes, ", ")))
		}
	case api.TemplateDecision:
		if target != "" {
			add("target", "A decision template names no target.")
		}
	}
	if kind != api.TemplateTicket && len(fields) > 0 {
		add("fields", "Only a ticket template has fields; an entry's or a decision's text takes sections.")
	}
	seen := map[string]bool{}
	for i, f := range fields {
		at := fmt.Sprintf("fields[%d]", i)
		if !fieldName.MatchString(f.Name) {
			add(at+".name", fmt.Sprintf("%q is no field key: lower-case letters, digits and _, starting with a letter.", f.Name))
		}
		if seen[f.Name] {
			add(at+".name", fmt.Sprintf("The field %s is named twice.", f.Name))
		}
		seen[f.Name] = true
		switch f.Type {
		case api.FieldChecklist:
			if len(f.Items) == 0 {
				add(at+".items", "A checklist field lists the items it seeds.")
			}
		case workflow.FieldTable:
			if len(f.Columns) == 0 {
				add(at+".columns", "A table field names its columns.")
			}
		case workflow.FieldEnum:
			if len(f.Values) == 0 {
				add(at+".values", "An enum field lists its values.")
			}
		}
		if f.Type != api.FieldChecklist && len(f.Items) > 0 {
			add(at+".items", "Only a checklist field has items.")
		}
		if f.Type != workflow.FieldTable && len(f.Columns) > 0 {
			add(at+".columns", "Only a table field has columns.")
		}
		if f.Type != workflow.FieldEnum && len(f.Values) > 0 {
			add(at+".values", "Only an enum field has values.")
		}
		if c, ok := cfg.Fields[f.Name]; ok && f.Type != api.FieldChecklist {
			if c.Type != f.Type || (c.Type == workflow.FieldEnum && strings.Join(c.Values, "\x00") != strings.Join(f.Values, "\x00")) ||
				(c.Type == workflow.FieldTable && strings.Join(c.Columns, "\x00") != strings.Join(f.Columns, "\x00")) {
				add(at, fmt.Sprintf("The config defines %s as %s field; a template's field of that name matches it.", f.Name, core.Article(c.Type)))
			}
		}
		// A field the config makes human-only, by writable_by or by naming
		// it in human_only_fields, stays so in a template (R396).
		if f.Type != api.FieldChecklist && f.WritableBy != "human" && (cfg.Fields[f.Name].WritableBy == "human" || contains(cfg.HumanOnlyFields, f.Name)) {
			add(at+".writable_by", fmt.Sprintf("The config makes %s human-only; a template keeps it so.", f.Name))
		}
	}
	headings := map[string]bool{}
	for i, s := range sections {
		h := strings.ToLower(strings.TrimSpace(s.Heading))
		if headings[h] {
			add(fmt.Sprintf("sections[%d].heading", i), fmt.Sprintf("The heading %q is named twice.", s.Heading))
		}
		headings[h] = true
	}
	size := VersionSize(fields, sections)
	over := size > api.TemplateBodyMax && !guardTemplateSize.Off()
	if over {
		add("fields", fmt.Sprintf("The fields and sections take %d bytes as template.get sends them, each doc, item, heading and hint "+
			"counted at %d bytes at least, the room a redaction's marker needs; a version takes at most %d (14 KB).", size, markerFloor,
			api.TemplateBodyMax))
	}
	if len(vs) == 0 {
		return nil
	}
	p := problem.TemplateInvalid(fmt.Sprintf("The template version breaks %d %s.", len(vs), plural(len(vs), "rule", "rules")), vs)
	if over {
		p.Fix = fmt.Sprintf("Correct every problem listed: shorten docs, hints or values, or drop a field or a section, until the fields "+
			"and sections take at most %d bytes (14 KB) as template.get sends them.", api.TemplateBodyMax)
	}
	return p
}

// markerFloor is what each text a redaction may make the marker counts at
// least in a version's size: the marker's most bytes, as sent, with its
// quotes.
const markerFloor = api.RedactionMarkerMax + 2

// VersionSize is the bytes a version's fields and sections take as
// template.get sends them, each doc, checklist item's text and done_when,
// section heading and hint counted at markerFloor at least: so redacting
// any of them, its text then the marker, never takes the version past
// what VersionSize counted (TemplateBodyMax; R157).
func VersionSize(fields []api.TemplateField, sections []api.TemplateSection) int {
	if fields == nil {
		fields = []api.TemplateField{}
	}
	if sections == nil {
		sections = []api.TemplateSection{}
	}
	n := core.EncodedLen(fields) + core.EncodedLen(sections)
	text := func(s string) {
		if s == "" {
			return // absent, so no marker takes its place
		}
		if e := core.EncodedLen(s); e < markerFloor {
			n += markerFloor - e
		}
	}
	for _, f := range fields {
		text(f.Doc)
		for _, it := range f.Items {
			text(it.Text)
			text(it.DoneWhen)
		}
	}
	for _, sec := range sections {
		text(sec.Heading)
		text(sec.Hint)
	}
	return n
}

// entryTypes are the entry types an entry template may make.
var entryTypes = []string{"note", "status", "evidence", "handoff", "correction", "question", "answer", "finding"}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func ack(t *tmpl, version int) api.TemplateAck {
	return api.TemplateAck{Key: t.Key, Version: version, ActiveVersion: t.ActiveVersion, State: t.State, RowVersion: t.Version}
}

// editTarget is what template.edit's phases share.
type editTarget struct {
	t     *tmpl
	cfg   *workflow.Config
	probs []*problem.Problem
}

// loadEdit reads what template.edit checks a version against: the
// template (a seed's as version 0 when no version is stored) and the
// workspace's config.
func loadEdit(c *core.Cmd, key string) (*editTarget, error) {
	t, err := readTemplate(c.Ctx, c.Q, c.WS, key)
	if err != nil {
		return nil, err
	}
	cfg, _, err := config(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	et := &editTarget{t: t, cfg: cfg}
	if t == nil {
		if s := Seed(key); s != nil {
			et.t = &tmpl{Key: key, TargetKind: s.TargetKind, State: StateActive}
		}
	}
	return et, nil
}

// checkProposed is template.edit's rules over a proposed version, which
// proposal.create (and template.propose) runs when it is proposed (R158):
// the same 422 template_invalid, its size limit among them, that its
// approval would get.
func checkProposed(c *core.Cmd, in any) ([]*problem.Problem, error) {
	e, ok := in.(*api.TemplateEditIn)
	if !ok {
		return nil, fmt.Errorf("template.edit's proposed input is %T", in)
	}
	et, err := loadEdit(c, e.Key)
	if err != nil {
		return nil, err
	}
	b := &e.Body
	if p := validate(et.cfg, et.t, b.TargetKind, b.Target, b.Fields, b.Sections); p != nil {
		return []*problem.Problem{p}, nil
	}
	return nil, nil
}

// editHandler is template.edit: a template's next version, or a new
// template's first, optionally made active. It is proposable: an approval
// names the proposal and sends the body proposed.
func editHandler() core.Write[api.TemplateEditIn, editTarget, api.TemplateEditOut] {
	return core.Write[api.TemplateEditIn, editTarget, api.TemplateEditOut]{
		Load: func(c *core.Cmd, in *api.TemplateEditIn) (*editTarget, error) {
			c.SetTarget(ObjectType, in.Key, "Template "+in.Key)
			return loadEdit(c, in.Key)
		},
		Authorize: func(c *core.Cmd, in *api.TemplateEditIn, et *editTarget) error { return requireEditor(c) },
		Rules: func(c *core.Cmd, in *api.TemplateEditIn, et *editTarget, v *core.Violations) {
			b := &in.Body
			if p := validate(et.cfg, et.t, b.TargetKind, b.Target, b.Fields, b.Sections); p != nil {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.TemplateEditIn, et *editTarget) (*api.TemplateEditOut, error) {
			b := &in.Body
			t := et.t
			if t == nil || t.ID == "" {
				fresh := &tmpl{ID: clock.NewID(IDPrefix), Key: in.Key, TargetKind: b.TargetKind, State: StateActive, Version: 1}
				if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO template (id, workspace_id, key, target_kind, state, active_version, version,
					created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, 'active', 0, 1, ?, ?, ?, ?)`,
					fresh.ID, c.WS, fresh.Key, fresh.TargetKind, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
					return nil, err
				}
				t = fresh
			}
			var latest int
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(number), 0) FROM template_version WHERE workspace_id = ? AND key = ?",
				c.WS, in.Key).Scan(&latest); err != nil {
				return nil, err
			}
			fields, sections := b.Fields, b.Sections
			if fields == nil {
				fields = []api.TemplateField{}
			}
			if sections == nil {
				sections = []api.TemplateSection{}
			}
			v := &Version{ID: clock.NewID(VersionIDPrefix), Key: in.Key, Number: latest + 1, TargetKind: b.TargetKind, Target: b.Target,
				Fields: fields, Sections: sections}
			if p := c.Proposal(); p != nil {
				v.Proposal = p.Key
			}
			hash := BodyHash(fields, sections)
			seq, err := c.Emit(core.EventIn{Type: EventEdited, ObjectType: ObjectType, ObjectID: t.ID, VersionAfter: t.Version,
				Payload: edited{Key: in.Key, Version: v.Number, TargetKind: v.TargetKind, Target: v.Target, Fields: fields, Sections: sections,
					BodyHash: hash, Proposal: v.Proposal}})
			if err != nil {
				return nil, err
			}
			var proposal, target any
			if v.Proposal != "" {
				proposal = v.Proposal
			}
			if v.Target != "" {
				target = v.Target
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO template_version (id, workspace_id, template_id, key, number, target_kind, target,
				fields, sections, body_hash, proposal_id, created_seq, version, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
				v.ID, c.WS, t.ID, v.Key, v.Number, v.TargetKind, target, string(canon.MustMarshal(fields)), string(canon.MustMarshal(sections)),
				hash, proposal, seq, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			out := &api.TemplateEditOut{EventSeq: seq}
			if b.Activate {
				if seq, err = activate(c, t, v.Number); err != nil {
					return nil, err
				}
				out.EventSeq = seq
			}
			out.Template = ack(t, v.Number)
			return out, nil
		},
	}
}

// activate makes version number the template's active one, in command c.
func activate(c *core.Cmd, t *tmpl, number int) (int64, error) {
	prev := t.ActiveVersion
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE template SET active_version = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ? AND version = ?`, number, c.Now, c.Actor.ID, c.WS, t.ID, t.Version)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return 0, fmt.Errorf("template %s: activate changed %d rows (%v)", t.Key, n, err)
	}
	t.ActiveVersion, t.Version = number, t.Version+1
	return c.Emit(core.EventIn{Type: EventActivated, ObjectType: ObjectType, ObjectID: t.ID, VersionAfter: t.Version,
		Payload: activated{Key: t.Key, Version: number, Previous: prev}})
}

// activateHandler is template.activate.
func activateHandler() core.Write[api.TemplateActivateIn, tmpl, api.TemplateActivateOut] {
	return core.Write[api.TemplateActivateIn, tmpl, api.TemplateActivateOut]{
		Load: func(c *core.Cmd, in *api.TemplateActivateIn) (*tmpl, error) {
			return loadStored(c, in.Key)
		},
		Authorize: func(c *core.Cmd, in *api.TemplateActivateIn, t *tmpl) error { return requireEditor(c) },
		Version: func(c *core.Cmd, in *api.TemplateActivateIn, t *tmpl) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.Version, ack(t, t.ActiveVersion))
		},
		Rules: func(c *core.Cmd, in *api.TemplateActivateIn, t *tmpl, v *core.Violations) {
			n := in.Body.Version
			if t.State == StateRetired {
				v.Add(problem.Validation("key", fmt.Sprintf("Template %s is retired.", t.Key)))
			}
			exists := n == 0 && Seed(t.Key) != nil
			if n > 0 {
				x, err := readVersion(c.Ctx, c.Q, c.WS, t.Key, n)
				exists = err == nil && x != nil
			}
			if !exists {
				p := problem.InvalidReference(fmt.Sprintf("Template %s has no version %d.", t.Key, n), "Name a version template.get lists.")
				p.Field = "version"
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.TemplateActivateIn, t *tmpl) (*api.TemplateActivateOut, error) {
			seq, err := activate(c, t, in.Body.Version)
			if err != nil {
				return nil, err
			}
			return &api.TemplateActivateOut{Template: ack(t, t.ActiveVersion), EventSeq: seq}, nil
		},
	}
}

// retireHandler is template.retire.
func retireHandler() core.Write[api.TemplateRetireIn, tmpl, api.TemplateRetireOut] {
	return core.Write[api.TemplateRetireIn, tmpl, api.TemplateRetireOut]{
		Load: func(c *core.Cmd, in *api.TemplateRetireIn) (*tmpl, error) {
			return loadStored(c, in.Key)
		},
		Authorize: func(c *core.Cmd, in *api.TemplateRetireIn, t *tmpl) error { return requireEditor(c) },
		Version: func(c *core.Cmd, in *api.TemplateRetireIn, t *tmpl) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.Version, ack(t, t.ActiveVersion))
		},
		Rules: func(c *core.Cmd, in *api.TemplateRetireIn, t *tmpl, v *core.Violations) {
			if t.State == StateRetired {
				v.Add(problem.Validation("key", fmt.Sprintf("Template %s is already retired.", t.Key)))
			}
		},
		Apply: func(c *core.Cmd, in *api.TemplateRetireIn, t *tmpl) (*api.TemplateRetireOut, error) {
			var reason any
			if in.Body.Reason != "" {
				reason = in.Body.Reason
			}
			if _, err := c.Q.ExecContext(c.Ctx, `UPDATE template SET state = 'retired', retire_reason = ?, version = version + 1, updated_at = ?,
				updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`, reason, c.Now, c.Actor.ID, c.WS, t.ID, t.Version); err != nil {
				return nil, err
			}
			t.State, t.Version = StateRetired, t.Version+1
			seq, err := c.Emit(core.EventIn{Type: EventRetired, ObjectType: ObjectType, ObjectID: t.ID, VersionAfter: t.Version,
				Payload: retired{Key: t.Key, Reason: in.Body.Reason}})
			if err != nil {
				return nil, err
			}
			return &api.TemplateRetireOut{Template: ack(t, t.ActiveVersion), EventSeq: seq}, nil
		},
	}
}

// loadStored reads a template with a row, by key: a seed no one has edited
// has none to activate or retire.
func loadStored(c *core.Cmd, key string) (*tmpl, error) {
	c.SetTarget(ObjectType, key, "Template "+key)
	t, err := readTemplate(c.Ctx, c.Q, c.WS, key)
	if err != nil {
		return nil, err
	}
	if t == nil {
		if Seed(key) != nil {
			return nil, problem.InvalidReference(fmt.Sprintf("Template %s is Baton's seed, version 0, with no other version: it is active as it is.", key),
				"Edit it first (template.edit) to write a version of the workspace's own.")
		}
		return nil, problem.NotFound("Template " + key)
	}
	return t, nil
}

// view is a version as template.get shows it.
func view(ctx context.Context, q store.Queryer, ws int64, t *tmpl, v *Version) (api.TemplateView, error) {
	out := api.TemplateView{ID: v.ID, Key: v.Key, Version: v.Number, TargetKind: v.TargetKind, Target: v.Target, Fields: v.Fields,
		Sections: v.Sections, BodyHash: v.BodyHash, Proposal: v.Proposal, Seed: v.ID == "", State: StateActive}
	if out.BodyHash == "" {
		out.BodyHash = BodyHash(v.Fields, v.Sections)
	}
	if out.Fields == nil {
		out.Fields = []api.TemplateField{}
	}
	if out.Sections == nil {
		out.Sections = []api.TemplateSection{}
	}
	out.Versions = 1
	if t == nil {
		return out, nil
	}
	out.ActiveVersion, out.RowVersion = t.ActiveVersion, t.Version
	var n int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM template_version WHERE workspace_id = ? AND key = ?", ws, t.Key).Scan(&n); err != nil {
		return out, err
	}
	if Seed(t.Key) != nil {
		n++
	}
	out.Versions = n
	switch {
	case t.State == StateRetired:
		out.State = StateRetired
	case v.Number == t.ActiveVersion:
		out.State = StateActive
	case v.Number < t.ActiveVersion:
		out.State = "superseded"
	default:
		out.State = "proposed"
	}
	if v.CreatedSeq > 0 {
		c, err := changedAt(ctx, q, ws, v.CreatedSeq)
		if err != nil {
			return out, err
		}
		out.Created = c
	}
	if t.ActiveVersion == v.Number && v.Number > 0 {
		var seq int64
		err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND object_type = 'template' AND object_id = ?
			AND type || '' = 'template.activated'`, ws, t.ID).Scan(&seq)
		if err != nil {
			return out, err
		}
		if seq > 0 {
			if out.Activated, err = changedAt(ctx, q, ws, seq); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

// changedAt is an event's time, sequence number and compact actor.
func changedAt(ctx context.Context, q store.Queryer, ws, seq int64) (*api.Changed, error) {
	var at int64
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT at, actor FROM event WHERE workspace_id = ? AND seq = ?", ws, seq).Scan(&at, &raw); err != nil {
		return nil, err
	}
	var a api.Actor
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return nil, fmt.Errorf("event %d actor: %w", seq, err)
	}
	a = api.Actor{Handle: a.Handle, Kind: a.Kind, Credential: a.Credential, Role: a.Role, HostLabel: a.HostLabel,
		HostLabelReported: a.HostLabelReported, Session: a.Session}
	return &api.Changed{At: at, Seq: seq, By: a}, nil
}

// getTemplate is template.get: the active version, or the one named.
func getTemplate(ctx context.Context, c *core.ReadCmd, in *api.TemplateGetIn) (*api.TemplateGetOut, error) {
	var out *api.TemplateGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		_, head, err := config(ctx, q, c.WS)
		if err != nil {
			return err
		}
		t, err := readTemplate(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		number := -1
		if in.Version != "" {
			if number, err = strconv.Atoi(in.Version); err != nil {
				return problem.Validation("version", "A version is a whole number.")
			}
		} else if t != nil {
			number = t.ActiveVersion
		} else {
			number = 0
		}
		var v *Version
		if number == 0 {
			v = Seed(in.Key)
		} else {
			if v, err = readVersion(ctx, q, c.WS, in.Key, number); err != nil {
				return err
			}
		}
		if v == nil {
			return problem.NotFound(fmt.Sprintf("Template %s version %d", in.Key, number))
		}
		tv, err := view(ctx, q, c.WS, t, v)
		if err != nil {
			return err
		}
		out = &api.TemplateGetOut{Template: tv, AsOfSeq: head}
		return nil
	})
	return out, err
}

// listTemplates is template.list: the workspace's templates and the seeds
// it has not edited, by key, each with its last change, in pages of limit
// rows or 8 KB.
func listTemplates(ctx context.Context, c *core.ReadCmd, in *api.TemplateListIn) (*api.TemplateListOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	var out *api.TemplateListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		_, head, err := config(ctx, q, c.WS)
		if err != nil {
			return err
		}
		rows, err := q.QueryContext(ctx, `SELECT id, key, target_kind, state, active_version, COALESCE(retire_reason, ''), version
			FROM template WHERE workspace_id = ? ORDER BY key`, c.WS)
		if err != nil {
			return err
		}
		stored := map[string]*tmpl{}
		for rows.Next() {
			t := &tmpl{}
			if err := rows.Scan(&t.ID, &t.Key, &t.TargetKind, &t.State, &t.ActiveVersion, &t.RetireReason, &t.Version); err != nil {
				rows.Close()
				return err
			}
			stored[t.Key] = t
		}
		if err := rows.Close(); err != nil {
			return err
		}
		keys := SeedKeys()
		for k := range stored {
			if Seed(k) == nil {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		var all []api.TemplateRow
		for _, k := range keys {
			t := stored[k]
			r := api.TemplateRow{Key: k, State: StateActive, Seed: Seed(k) != nil}
			var v *Version
			if t == nil {
				v = Seed(k)
			} else {
				r.State, r.ActiveVersion = t.State, t.ActiveVersion
				if t.ActiveVersion == 0 {
					v = Seed(k)
				} else if v, err = readVersion(ctx, q, c.WS, k, t.ActiveVersion); err != nil {
					return err
				}
				if err := q.QueryRowContext(ctx, "SELECT COALESCE(MAX(number), 0) FROM template_version WHERE workspace_id = ? AND key = ?",
					c.WS, k).Scan(&r.Latest); err != nil {
					return err
				}
				// Its last change: the template's newest event, who and
				// when (templates.md's list).
				var seq int64
				if err := q.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND object_id = ?", c.WS, t.ID).
					Scan(&seq); err != nil {
					return err
				}
				if seq > 0 {
					ch, err := changedAt(ctx, q, c.WS, seq)
					if err != nil {
						return err
					}
					ch.By = api.Actor{Handle: ch.By.Handle, Kind: ch.By.Kind}
					r.Changed = ch
				}
			}
			if v != nil {
				r.TargetKind, r.Target, r.Fields, r.Sections = v.TargetKind, v.Target, len(v.Fields), len(v.Sections)
			} else if t != nil {
				r.TargetKind = t.TargetKind
			}
			if in.TargetKind != "" && r.TargetKind != in.TargetKind {
				continue
			}
			if in.State != "all" && r.State != StateActive && (in.State == "" || in.State == StateActive) {
				continue
			}
			if in.State == StateRetired && r.State != StateRetired {
				continue
			}
			if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM proposal WHERE workspace_id = ? AND operation = 'template.edit'
				AND state = 'pending' AND params LIKE ?`, c.WS, `%"key":"`+k+`"%`).Scan(&r.Proposed); err != nil {
				return err
			}
			all = append(all, fitRow(r))
		}
		out = &api.TemplateListOut{Templates: []api.TemplateRow{}, Total: len(all), AsOfSeq: head}
		start := 0
		if in.Cursor != "" {
			for start < len(all) && all[start].Key <= in.Cursor {
				start++
			}
		}
		page := all[start:]
		if len(page) > limit {
			page = page[:limit]
		}
		n := core.FitPage(len(page), core.PageBudget, func(k int) int {
			p := *out
			p.Templates = page[:k]
			p.NextCursor = "x"
			return core.EncodedLen(&p)
		})
		out.Templates = page[:n]
		if start+n < len(all) && n > 0 {
			out.NextCursor = out.Templates[n-1].Key
		}
		return nil
	})
	return out, err
}

// fitRow keeps a list row within its budget: a target cut first.
func fitRow(r api.TemplateRow) api.TemplateRow {
	for core.EncodedLen(r) > api.TemplateRowMax && r.Target != "" {
		r.Target, r.Truncated = "", true
	}
	return r
}
