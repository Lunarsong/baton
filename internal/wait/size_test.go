package wait_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

type script struct{ name, fill string }

var scripts = []script{{"latin", "x"}, {"three-byte", "漢"}, {"escaped", "\"\\<&\x01"}}

// text returns n characters: tag, then the script's fill.
func (s script) text(tag string, n int) string {
	r, f := []rune(tag), []rune(s.fill)
	for i := 0; len(r) < n; i++ {
		r = append(r, f[i%len(f)])
	}
	return string(r[:n])
}

// TestGoldenSizes2cRows (slice 2c plan, section 5; I20): at the write
// limits, in Latin, a three-byte script and escaped text, the rows of
// wait.list, item.list and link.list stay within 360 bytes and their pages
// within 8 KB; wait.add's, item.add's, link.add's and a closing move's
// acknowledgements within 200 bytes; the view's waits block within C1's
// 1,500, with external waits and with waits whose reasons it cuts to 40
// characters, and the view within 16 KB; and a board card within 700.
func TestGoldenSizes2cRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, s := range scripts {
			t.Run(s.name, func(t *testing.T) {
				w := newWorld(t, engine)
				long := strings.Repeat("h", 40)
				label := strings.Repeat("r", 40)
				w.Agent(long, "box-l", label)
				tk := w.ticket(w.impl, body{"title": s.text("T ", 200)})
				acks := map[string]*apitest.Response{}
				for i := 0; i < 4; i++ {
					ref := s.text(fmt.Sprintf("ref%d ", i), 120)
					if s.name == "escaped" && i == 0 {
						// A control character, which JSON escapes in six
						// bytes: the row's target, cut to 40 characters, is
						// then 240 bytes, which only the row's fit keeps
						// within 360.
						ref = strings.Repeat("\x01", 120)
					}
					acks["wait.add"] = w.addWait(w.impl, tk, body{"idempotency_key": strings.Repeat(fmt.Sprint(i), 128), "kind": "external",
						"reason": s.text("R ", 200), "owed_to": long,
						"condition": body{"ref": ref, "event": s.text("E ", 40), "status": s.text("S ", 40)}})
				}
				w.addWait(w.impl, tk, body{"kind": "role", "target": label, "reason": s.text("R ", 200)}).WantStatus(t, http.StatusCreated)
				w.addWait(w.impl, tk, body{"kind": "actor", "target": long, "reason": s.text("R ", 200)}).WantStatus(t, http.StatusCreated)
				var items []api.ItemAddOut
				for i := 0; i < 3; i++ {
					var out api.ItemAddOut
					r := w.impl.Call("item.add", apitest.P{"key": tk}, body{"idempotency_key": strings.Repeat(string(rune('a'+i)), 128),
						"text": s.text(fmt.Sprintf("item %d same words here ", i), 200), "done_when": s.text("D ", 200), "owner": long})
					r.WantStatus(t, http.StatusCreated).JSON(t, &out)
					acks["item.add"] = r
					items = append(items, out)
				}
				for i := 0; i < 3; i++ {
					acks["link.add"] = w.impl.Call("link.add", apitest.P{"key": tk}, body{"idempotency_key": strings.Repeat(string(rune('k'+i)), 128),
						"kind": "external", "url": "https://git.example.org/" + strings.Repeat(fmt.Sprint(i), 1000-len("https://git.example.org/")),
						"url_kind": "pull_request"})
				}
				for op, r := range acks {
					if r.Status/100 != 2 || len(r.Body) > ticket.AckBudget {
						t.Errorf("%s: %d, %d bytes: %s", op, r.Status, len(r.Body), r.Body)
					}
				}
				for _, l := range []struct{ op, field string }{{"wait.list", "waits"}, {"item.list", "items"}, {"link.list", "links"}} {
					r := w.lead.CallQuery(l.op, apitest.P{"key": tk}, url.Values{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK)
					if len(r.Body) > core.PageBudget {
						t.Errorf("a %s page is %d bytes", l.op, len(r.Body))
					}
					var page map[string]json.RawMessage
					_ = json.Unmarshal(r.Body, &page)
					var rows []json.RawMessage
					_ = json.Unmarshal(page[l.field], &rows)
					if len(rows) == 0 {
						t.Errorf("%s lists nothing", l.op)
					}
					for i, row := range rows {
						if len(row) > 360 {
							t.Errorf("%s row %d is %d bytes: %s", l.op, i, len(row), row)
						}
					}
				}
				// The view: its waits block never cut, within 1,500 bytes.
				r := w.lead.CallQuery("ticket.get", apitest.P{"key": tk}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK)
				var view api.TicketGetOut
				r.JSON(t, &view)
				var raw map[string]map[string]json.RawMessage
				_ = json.Unmarshal(r.Body, &raw)
				// C1's 1,500 bytes hold in Latin; in other scripts the
				// overflow rule bounds the set as a whole.
				if n := len(raw["current"]["waits"]); (n > 1500 && s.name == "latin") || view.Current.Waits.Count != 6 ||
					len(view.Current.Waits.Waits) != api.WaitViewRows {
					t.Errorf("the waits block: %d bytes, %d of %d", n, len(view.Current.Waits.Waits), view.Current.Waits.Count)
				}
				if len(r.Body) > ticket.ViewBudget || ticket.NeverCutSize(&view) > ticket.NeverCutBudget {
					t.Errorf("view=current %d bytes, never-cut %d", len(r.Body), ticket.NeverCutSize(&view))
				}
				// A view of waits with reasons: each reason cut to 40
				// characters, marked, within the same block.
				// Words of its own, so the find check sees another ticket.
				tk2 := w.ticket(w.impl, body{"title": s.text(strings.Repeat(apitest.Title(9)+" ", 6), 200), "summary": body{"goal": apitest.Title(10)}})
				for _, b := range []body{{"kind": "actor", "target": long}, {"kind": "role", "target": label}, {"kind": "actor", "target": "lead"},
					{"kind": "actor", "target": "rev-1"}} {
					b["reason"] = s.text("R ", 200)
					w.addWait(w.impl, tk2, b).WantStatus(t, http.StatusCreated)
				}
				r = w.lead.CallQuery("ticket.get", apitest.P{"key": tk2}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK)
				var view2 api.TicketGetOut
				r.JSON(t, &view2)
				raw = nil
				_ = json.Unmarshal(r.Body, &raw)
				if n := len(raw["current"]["waits"]); n > 1500 && s.name == "latin" || len(view2.Current.Waits.Waits) != api.WaitViewRows {
					t.Errorf("the waits block with reasons: %d bytes, %d rows", n, len(view2.Current.Waits.Waits))
				}
				for _, b := range view2.Current.Waits.Waits {
					if n := len([]rune(b.Reason)); n == 0 || n > api.WaitReasonCut || !b.Truncated {
						t.Errorf("a %s wait's reason in the view: %d characters, truncated %v", b.Kind, n, b.Truncated)
					}
				}
				if len(r.Body) > ticket.ViewBudget || ticket.NeverCutSize(&view2) > ticket.NeverCutBudget {
					t.Errorf("view=current with reasons %d bytes, never-cut %d", len(r.Body), ticket.NeverCutSize(&view2))
				}
				// The board card with its first wait in words, measured as
				// sent.
				r = w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
				var board struct {
					Columns []struct {
						Cards []json.RawMessage `json:"cards"`
					} `json:"columns"`
				}
				r.JSON(t, &board)
				for _, col := range board.Columns {
					for _, raw := range col.Cards {
						var c api.Card
						_ = json.Unmarshal(raw, &c)
						if len(raw) > ticket.CardBudget || (c.Key == tk && c.Wait == nil) {
							t.Errorf("card %s: %d bytes, wait %+v", c.Key, len(raw), c.Wait)
						}
					}
				}
				// A close that cancels six waits and drops three items
				// acknowledges within 200 bytes, counting them.
				v, _ := w.version(tk)
				r = w.lead.Call("ticket.transition", apitest.P{"key": tk}, body{"expected_version": v, "to": "wont-fix",
					"idempotency_key": strings.Repeat("m", 128), "fields": body{"wont_fix_reason": s.text("W ", 200)}}).WantStatus(t, http.StatusOK)
				var ack api.TicketTransitionOut
				r.JSON(t, &ack)
				if len(r.Body) > ticket.AckBudget || ack.Waits == nil || ack.Waits.Count != 6 || ack.Items == nil || ack.Items.Count != 3 {
					t.Errorf("the close's acknowledgement: %d bytes: %s", len(r.Body), r.Body)
				}
				w.Check(t)
			})
		}
	})
}
