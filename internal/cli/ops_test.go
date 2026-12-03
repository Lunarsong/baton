package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/cli"
)

// TestOpsDescribesAnOperation: baton ops NAME prints an operation's method,
// path, credentials and access, then its path, query and body fields, nested
// ones by their path, each with its type, limits and whether it is required;
// --json prints its parameters and request schema with every reference
// resolved; an unknown name exits 1 naming the nearest.
func TestOpsDescribesAnOperation(t *testing.T) {
	for name, want := range map[string][]string{
		"decision.raise": {
			"decision.raise  POST /v1/workspaces/{ws}/decisions\n",
			"  credentials: web_session, agent_session, cli_session\n  access: writer\n",
			"Path parameters\n  ws  string, required, pattern ^[A-Z][A-Z0-9]{1,9}$\n",
			"Body (application/json)\n",
			"\n  options  array of object, required, 2 to 6 items\n",
			"\n  options[].images  array of object, at most 8 items\n",
			// The question is one line, the background in the context
			// (BAT-119).
			"\n  question  string, required, 1 to 300 characters\n      One line under 300 characters, ending with \"?\"; the background and pictures go in fields.context\n",
			"\n  fields.context  string (markdown), at most 4096 characters\n      Markdown; at most 4,096 bytes: the question's background, with its pictures\n",
			"\n  options[].images[].image  string, required, pattern ^attachment:at_",
			"\n  options[].images[].caption  string, at most 24 characters\n",
			"\n  fields.default.on_deadline  string, required, one of apply_default, escalate, keep_waiting\n",
		},
		"entry.append": {
			"entry.append  POST /v1/tickets/{key}/entries\n",
			"Path parameters\n  key  string, required, pattern ",
			"\n  type  string, required, one of note, status, evidence,",
			"\n  body  string (markdown)\n",
			"\n  evidence[].url  string, at most 1000 characters, pattern ",
		},
		"wait.add": {
			"wait.add  POST /v1/tickets/{key}/waits\n",
			"\n  kind  string, required, one of decision, ticket, question, approval, actor, role, external\n",
			"\n  condition.event  string, required, 1 to 40 characters\n",
			"\n  owed_to  string, at most 40 characters, pattern ",
		},
	} {
		r := mustRun(t, "ops", name, "--json=false")
		for _, w := range want {
			if !strings.Contains(r.stdout, w) {
				t.Errorf("baton ops %s lacks %q:\n%s", name, w, r.stdout)
			}
		}
	}

	var d struct {
		Name, Method, Path string
		Credentials        []string
		Access             string
		Parameters         []map[string]any
		RequestBody        struct {
			ContentType string         `json:"content_type"`
			Required    bool           `json:"required"`
			Schema      map[string]any `json:"schema"`
		} `json:"request_body"`
	}
	r := mustRun(t, "ops", "decision.raise", "--json")
	decode(t, r.stdout, &d)
	caption := dig(d.RequestBody.Schema, "properties", "options", "items", "properties", "images", "items", "properties", "caption", "maxLength")
	if d.Method != "POST" || d.Access != "writer" || len(d.Parameters) != 1 || d.Parameters[0]["name"] != "ws" ||
		d.RequestBody.ContentType != "application/json" || !d.RequestBody.Required || caption != 24.0 {
		t.Errorf("baton ops decision.raise --json: %s", r.stdout)
	}

	r = run(t, "ops", "decision.rase")
	if r.code != cli.ExitFailure || !strings.Contains(r.stderr, `no operation "decision.rase"; the nearest: decision.raise`) {
		t.Errorf("an unknown name: exit %d: %s", r.code, r.stderr)
	}
}

// dig follows keys through nested objects.
func dig(v any, keys ...string) any {
	for _, k := range keys {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

// TestOpsAgreesWithOpenAPI: for every operation, baton ops NAME --json
// gives the parameters api/openapi.json publishes, and the fields of its
// request schema, with no reference left unresolved.
func TestOpsAgreesWithOpenAPI(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string           `json:"operationId"`
			Parameters  []map[string]any `json:"parameters"`
			RequestBody *struct {
				Content map[string]struct {
					Schema map[string]any `json:"schema"`
				} `json:"content"`
			} `json:"requestBody"`
		} `json:"paths"`
		Components struct {
			Schemas map[string]map[string]any `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	type published struct {
		params []map[string]any
		fields []string
	}
	ops := map[string]published{}
	for _, methods := range doc.Paths {
		for _, op := range methods {
			p := published{params: op.Parameters}
			if op.RequestBody != nil {
				for media, c := range op.RequestBody.Content {
					// A JSON or multipart operation's fields are its JSON body's.
					if len(op.RequestBody.Content) > 1 && media != "application/json" {
						continue
					}
					schema := c.Schema
					if ref, ok := schema["$ref"].(string); ok {
						schema = doc.Components.Schemas[strings.TrimPrefix(ref, "#/components/schemas/")]
					}
					props, _ := schema["properties"].(map[string]any)
					p.fields = keys(props)
				}
			}
			ops[op.OperationID] = p
		}
	}
	for _, s := range api.Specs() {
		r := mustRun(t, "ops", s.Name, "--json")
		if strings.Contains(r.stdout, `"$ref"`) {
			t.Errorf("baton ops %s --json leaves a reference: %s", s.Name, r.stdout)
		}
		var d struct {
			Parameters  []map[string]any `json:"parameters"`
			RequestBody *struct {
				Schema map[string]any `json:"schema"`
			} `json:"request_body"`
		}
		decode(t, r.stdout, &d)
		p, ok := ops[s.Name]
		if !ok {
			t.Errorf("%s is not in api/openapi.json", s.Name)
			continue
		}
		if len(d.Parameters) != 0 || len(p.params) != 0 {
			if !reflect.DeepEqual(d.Parameters, p.params) {
				t.Errorf("baton ops %s --json parameters %v\napi/openapi.json %v", s.Name, d.Parameters, p.params)
			}
		}
		var fields []string
		if d.RequestBody != nil {
			props, _ := d.RequestBody.Schema["properties"].(map[string]any)
			fields = keys(props)
		}
		if strings.Join(fields, ",") != strings.Join(p.fields, ",") {
			t.Errorf("baton ops %s --json body fields %v\napi/openapi.json %v", s.Name, fields, p.fields)
		}
	}
}

// keys lists m's keys in order.
func keys(m map[string]any) []string {
	var k []string
	for name := range m {
		k = append(k, name)
	}
	sort.Strings(k)
	return k
}
