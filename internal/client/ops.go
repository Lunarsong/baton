package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"sync"

	"baton/internal/api"
	"baton/internal/guard"
)

// Op is an operation's route, as the API contract declares it.
type Op struct {
	Name, Method, Path string
	// TakesBody says whether the operation's input has a body: a Body
	// field, as Huma reads it.
	TakesBody bool
	// Multipart says the body is multipart/form-data, streamed, rather than
	// JSON (registry.RawMultipart): attachment.upload. Call refuses it; it
	// is sent through the client's own request path as a form.
	Multipart bool
}

var (
	opsOnce sync.Once
	ops     map[string]Op
)

// guardRoutedOnly keeps the operations only the server's own jobs run
// (registry.Spec.SystemOnly, such as decision.deadline) out of the table:
// no route, tool or CLI command reaches them (slice 2b plan, ruling 3).
var guardRoutedOnly = guard.Declare("client_routed_only",
	"the client's operation table holds the operations only the server's own jobs run (SystemOnly) too")

func loadOps() {
	opsOnce.Do(func() {
		ops = map[string]Op{}
		specs := api.Specs()
		if guardRoutedOnly.Off() {
			specs = append(specs, api.SystemSpecs()...)
		}
		for _, s := range specs {
			ops[s.Name] = Op{Name: s.Name, Method: s.Method, Path: s.Path, TakesBody: hasBody(s.In), Multipart: s.Raw.String() == "multipart"}
		}
	})
}

// Lookup returns an operation's route from the API contract this client
// was built with.
func Lookup(name string) (Op, bool) {
	loadOps()
	op, ok := ops[name]
	return op, ok
}

// Ops returns every operation the client's table holds, by name. The CLI's
// own registry is built from the same contract; TestCLIAndClientTablesAgree
// (internal/cli) pins that the two agree.
func Ops() []Op {
	loadOps()
	out := make([]Op, 0, len(ops))
	for _, op := range ops {
		out = append(out, op)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// hasBody reports whether an input type has a Body field.
func hasBody(in any) bool {
	t := reflect.TypeOf(in)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return false
	}
	_, ok := t.FieldByName("Body")
	return ok
}

// Call sends the operation named name: params fill its path's {name}
// placeholders, and body is marshalled as its JSON body. An operation that
// takes a body, given none, gets an empty object; one that takes none
// refuses a body; one whose body is a multipart form is refused.
func (c *Client) Call(ctx context.Context, name string, params map[string]string, body any) (*Response, error) {
	op, ok := Lookup(name)
	if !ok {
		return nil, fmt.Errorf("no operation %q in the API contract", name)
	}
	if op.Multipart {
		return nil, fmt.Errorf("%s takes a multipart/form-data body, which Call does not send", name)
	}
	path, err := FillPath(op.Path, params)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	req := Request{Method: op.Method, Path: path}
	switch {
	case body != nil && !op.TakesBody:
		return nil, fmt.Errorf("%s takes no body", name)
	case body != nil:
		if req.Body, err = marshal(body); err != nil {
			return nil, fmt.Errorf("%s: body: %w", name, err)
		}
	case op.TakesBody:
		req.Body = []byte("{}")
	}
	return c.Do(ctx, req)
}

// marshal writes v as JSON without HTML escaping, as the web's
// JSON.stringify does, so a body and an upload's metadata take the same
// bytes from the web, baton and the client, against the budgets the server
// counts in bytes (the upload form's 16 KB among them).
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// call sends an operation and decodes its success into an O. A refusal
// comes back as the error, with the answer.
func call[O any](ctx context.Context, c *Client, name string, params map[string]string, body any) (*O, *Response, error) {
	res, err := c.Call(ctx, name, params, body)
	if err != nil {
		return nil, nil, err
	}
	out, err := Decode[O](res)
	return out, res, err
}

// Enroll exchanges an enrolment code for a connection token bound to the
// install id (connection.enroll). The code is the bearer credential.
func (c *Client) Enroll(ctx context.Context, code string, body api.ConnectionEnrollBody) (*api.ConnectionEnrollOut, *Response, error) {
	return call[api.ConnectionEnrollOut](ctx, c.WithToken(code), "connection.enroll", nil, body)
}

// StartSession starts a session with the client's connection or personal
// token (session.start).
func (c *Client) StartSession(ctx context.Context, body api.SessionStartBody) (*api.SessionStartOut, *Response, error) {
	return call[api.SessionStartOut](ctx, c, "session.start", nil, body)
}

// EndSession ends the session whose token the client sends (session.end).
func (c *Client) EndSession(ctx context.Context, id string, body api.SessionEndBody) (*api.SessionEndOut, *Response, error) {
	return call[api.SessionEndOut](ctx, c, "session.end", map[string]string{"id": id}, body)
}

// GetSession reads a session whole (session.get): on the client's own
// session, with its connection's permissions.
func (c *Client) GetSession(ctx context.Context, id string) (*api.SessionGetOut, *Response, error) {
	return call[api.SessionGetOut](ctx, c, "session.get", map[string]string{"id": id}, nil)
}

// Similar ranks workspace ws's tickets against q, most similar first
// (ticket.similar).
func (c *Client) Similar(ctx context.Context, ws string, q api.SimilarQuery) (*api.TicketSimilarOut, *Response, error) {
	return call[api.TicketSimilarOut](ctx, c, "ticket.similar", map[string]string{"ws": ws}, q)
}

// Search finds the tickets that have every word of q (search.query).
func (c *Client) Search(ctx context.Context, q api.SearchBody) (*api.SearchQueryOut, *Response, error) {
	return call[api.SearchQueryOut](ctx, c, "search.query", nil, q)
}
