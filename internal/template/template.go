// Package template holds versioned templates (design 5; appendix E7; slice
// 4 plan, section 2 and rulings 11, 12 and 29): a key with an active
// version, versions insert-only, Baton's seeds built in as version 0. A
// ticket, entry or decision made from a template has its required fields
// and sections checked and the version recorded, and a ticket from a
// template with a checklist field gets its items, each with what done
// means (F7). Human members edit, activate and retire templates on the web
// (admins alone where the config's templates.editors says so); an agent
// proposes a version through the follow-up's proposals (template.propose,
// which internal/proposal serves as proposal.create of template.edit).
//
// ticket, entry and decision import it to check a create; it imports none
// of them.
package template

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
	"baton/internal/store"
)

// The events and object types of templates.
const (
	EventEdited     = "template.edited"
	EventActivated  = "template.activated"
	EventRetired    = "template.retired"
	ObjectType      = "template"
	IDPrefix        = "tm"
	VersionIDPrefix = "tv"
	StateActive     = "active"
	StateRetired    = "retired"
)

// Module returns the package's plug-in for internal/app: its Bind binds
// the template operations; its checks hold each template's rows to its
// events.
func Module() deps.Module {
	return deps.Module{Name: "template", Bind: bind, Checks: Checks()}
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindRead(r, "template.list", listTemplates)
	core.BindRead(r, "template.get", getTemplate)
	core.BindWrite(r, "template.edit", editHandler())
	core.BindWrite(r, "template.activate", activateHandler())
	core.BindWrite(r, "template.retire", retireHandler())
	core.UseProposedCheck("template.edit", checkProposed)
}

// Version is one version of a template: a seed's (number 0, no row) or a
// stored one.
type Version struct {
	// ID is the version's row id, or "" for a seed.
	ID         string
	Key        string
	Number     int
	TargetKind string
	Target     string
	Fields     []api.TemplateField
	Sections   []api.TemplateSection
	Proposal   string
	CreatedSeq int64
	// BodyHash is a stored version's body_hash, as written: a redaction
	// leaves it, so it names the version the event recorded.
	BodyHash string
}

// BodyHash is the SHA-256 of a version's fields and sections, canonical.
func BodyHash(fields []api.TemplateField, sections []api.TemplateSection) string {
	if fields == nil {
		fields = []api.TemplateField{}
	}
	if sections == nil {
		sections = []api.TemplateSection{}
	}
	b := canon.MustMarshal(map[string]any{"fields": fields, "sections": sections})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// tmpl is a template's pointer row.
type tmpl struct {
	ID, Key, TargetKind, State string
	ActiveVersion              int
	RetireReason               string
	Version                    int64
}

// readTemplate reads a template's row by key, or nil.
func readTemplate(ctx context.Context, q store.Queryer, ws int64, key string) (*tmpl, error) {
	t := &tmpl{}
	err := q.QueryRowContext(ctx, `SELECT id, key, target_kind, state, active_version, COALESCE(retire_reason, ''), version
		FROM template WHERE workspace_id = ? AND key = ?`, ws, key).
		Scan(&t.ID, &t.Key, &t.TargetKind, &t.State, &t.ActiveVersion, &t.RetireReason, &t.Version)
	if store.IsNoRows(err) {
		return nil, nil
	}
	return t, err
}

// readVersion reads one stored version, or nil.
func readVersion(ctx context.Context, q store.Queryer, ws int64, key string, number int) (*Version, error) {
	vs, err := readVersions(ctx, q, ws, key, number)
	if err != nil || len(vs) == 0 {
		return nil, err
	}
	return vs[0], nil
}

// readVersions reads a template's stored versions, newest first, or the
// one numbered when number is 0 or more.
func readVersions(ctx context.Context, q store.Queryer, ws int64, key string, number int) ([]*Version, error) {
	query := `SELECT id, key, number, target_kind, COALESCE(target, ''), fields, sections, COALESCE(proposal_id, ''), created_seq, body_hash
		FROM template_version WHERE workspace_id = ? AND key = ?`
	args := []any{ws, key}
	if number >= 0 {
		query += " AND number = ?"
		args = append(args, number)
	}
	rows, err := q.QueryContext(ctx, query+" ORDER BY number DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Version
	for rows.Next() {
		v := &Version{}
		var fields, sections string
		if err := rows.Scan(&v.ID, &v.Key, &v.Number, &v.TargetKind, &v.Target, &fields, &sections, &v.Proposal, &v.CreatedSeq,
			&v.BodyHash); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(fields), &v.Fields); err != nil {
			return nil, fmt.Errorf("template %s version %d: fields: %w", v.Key, v.Number, err)
		}
		if err := json.Unmarshal([]byte(sections), &v.Sections); err != nil {
			return nil, fmt.Errorf("template %s version %d: sections: %w", v.Key, v.Number, err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Active is the version a create from template key uses: the template's
// active version, its seed's when that is 0; nil for a key that names no
// template or seed. retired reports a retired template.
func Active(ctx context.Context, q store.Queryer, ws int64, key string) (v *Version, retired bool, err error) {
	t, err := readTemplate(ctx, q, ws, key)
	if err != nil {
		return nil, false, err
	}
	if t == nil {
		return Seed(key), false, nil
	}
	if t.State == StateRetired {
		return nil, true, nil
	}
	if t.ActiveVersion == 0 {
		return Seed(key), false, nil
	}
	v, err = readVersion(ctx, q, ws, key, t.ActiveVersion)
	return v, false, err
}

// ByID reads the version a ticket recorded, by its row id, or a seed's
// version 0 by "seed:<key>".
func ByID(ctx context.Context, q store.Queryer, ws int64, id string) (*Version, error) {
	if key, ok := strings.CutPrefix(id, "seed:"); ok {
		return Seed(key), nil
	}
	var key string
	var number int
	err := q.QueryRowContext(ctx, "SELECT key, number FROM template_version WHERE workspace_id = ? AND id = ?", ws, id).Scan(&key, &number)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return readVersion(ctx, q, ws, key, number)
}

// RecordedID is what a ticket records of the version it was created from:
// its row id, or "seed:<key>" for a seed's.
func (v *Version) RecordedID() string {
	if v.ID == "" {
		return "seed:" + v.Key
	}
	return v.ID
}

// Field is the version's field named name, or nil.
func (v *Version) Field(name string) *api.TemplateField {
	for i := range v.Fields {
		if v.Fields[i].Name == name {
			return &v.Fields[i]
		}
	}
	return nil
}

// Checklist is the items the version's checklist fields seed, in order.
func (v *Version) Checklist() []api.TemplateItem {
	var out []api.TemplateItem
	for _, f := range v.Fields {
		if f.Type == api.FieldChecklist {
			out = append(out, f.Items...)
		}
	}
	return out
}
