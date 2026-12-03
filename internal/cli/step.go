package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
)

// codeRequiredFieldsMissing is the refusal of a create that leaves a field
// its first state needs empty. The command line may not import
// internal/problem, so the code is repeated here, and a test pins it.
const codeRequiredFieldsMissing = "required_fields_missing"

// ticketKeyPattern is what a ticket's key looks like.
var ticketKeyPattern = regexp.MustCompile(api.PatternTicket)

// newStep is baton step: an arc's plan steps (R408).
func newStep(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "step",
		Short: "Work from an arc's plan steps",
	}
	cmd.AddCommand(newStepTicket(g))
	return cmd
}

// newStepTicket is baton step ticket: a ticket made from an arc's step,
// with the arc as its parent and fields.from_item the step.
func newStepTicket(g *Globals) *cobra.Command {
	var title, goal, typ string
	cmd := &cobra.Command{
		Use:   "ticket ARC STEP --title TITLE",
		Short: "Make a ticket from an arc's step, with the arc as its parent",
		Long: `Make a ticket from one of an arc's plan steps: ticket.create with the arc as
its parent and fields.from_item the step. STEP is the step's place in the plan,
as the arc page numbers its open and done steps (1 for the first), or its id
(i_...). Run again by the same agent within 7 days, with the same title, goal
and type, the command makes no second ticket: it sends the same idempotency key
and prints the ticket already made. Another title, goal or type makes a ticket
of its own. Where the workspace's first state
needs a goal and --goal is not given, the step's text is the goal, and the
command says so.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			arc, which := args[0], args[1]
			if !ticketKeyPattern.MatchString(arc) {
				return Exit(ExitRefused, fmt.Errorf("%q is no ticket key. Fix: name the arc by its key, as PA-3", arc))
			}
			if strings.TrimSpace(title) == "" {
				return Exit(ExitRefused, errors.New("the ticket needs a title. Fix: pass --title"))
			}
			spec, _ := operations().Spec("ticket.create")
			c, dir, err := heldClient(g, spec)
			if err != nil {
				return err
			}
			send := func(op string, req func(ctx context.Context) (*client.Response, error)) (*client.Response, error) {
				ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
				defer cancel()
				res, err := req(ctx)
				if err != nil {
					return nil, requestFailed(op, requestTimeout, err)
				}
				if !res.OK() {
					if g.JSON && res.Problem != nil {
						_ = printBody(cmd.OutOrStdout(), g, res.Body)
					}
					return nil, refused(res, dir)
				}
				return res, nil
			}
			step, place, err := findStep(c, send, arc, which)
			if err != nil {
				return err
			}
			body := api.TicketCreateBody{Title: title, Type: typ, Parent: arc, Fields: map[string]any{"from_item": step.ID}}
			create := func(goal string) (*client.Response, error) {
				body.IdempotencyKey = stepTicketKey(arc, step.ID, typ, title, goal)
				body.Summary = nil
				if goal != "" {
					body.Summary = &api.SummaryFields{Goal: &goal}
				}
				ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
				defer cancel()
				res, err := c.Call(ctx, "ticket.create", map[string]string{"ws": strings.SplitN(arc, "-", 2)[0]}, body)
				if err != nil {
					return nil, requestFailed("ticket.create", requestTimeout, err)
				}
				return res, nil
			}
			res, err := create(goal)
			if err != nil {
				return err
			}
			stepGoal := goal == "" && needsGoal(res)
			if stepGoal {
				if res, err = create(step.Text); err != nil {
					return err
				}
			}
			if !res.OK() {
				if g.JSON && res.Problem != nil {
					_ = printBody(cmd.OutOrStdout(), g, res.Body)
				}
				return refused(res, dir)
			}
			out, err := client.Decode[api.TicketCreateOut](res)
			if err != nil {
				return unreadable(res, err, "")
			}
			if !g.JSON {
				printWarnings(cmd.ErrOrStderr(), res.Body)
			}
			if stepGoal {
				fmt.Fprintf(cmd.ErrOrStderr(), "baton step ticket: the workspace needs a goal, so the step's text is %s's goal. Fix: pass --goal to give its own\n", out.Ticket.Key)
			}
			if g.JSON {
				return printBody(cmd.OutOrStdout(), g, res.Body)
			}
			var replay struct {
				Replayed bool `json:"replayed"`
			}
			made := "made"
			if json.Unmarshal(res.Body, &replay) == nil && replay.Replayed {
				made = "already made"
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s %s from %s's step %d “%s”, parent %s\n", made, out.Ticket.Key, arc, place, step.Text, arc)
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&title, "title", "", "the new ticket's title")
	f.StringVar(&goal, "goal", "", "the new ticket's goal; where the workspace needs one, the step's text when not given")
	f.StringVar(&typ, "type", "", "the new ticket's type; the workspace's first type when not given")
	return cmd
}

// findStep finds arc's step which names, by its place among the plan's
// live steps (open and done, by position, from 1, as the arc page numbers
// them) or by its id, reading the plan with item.list state=all page by
// page, and returns it whole with its place.
func findStep(c *client.Client, send func(string, func(context.Context) (*client.Response, error)) (*client.Response, error), arc, which string) (*api.ItemRow, int, error) {
	var steps []api.ItemRow
	path, err := client.FillPath("/v1/tickets/{key}/items", map[string]string{"key": arc})
	if err != nil {
		return nil, 0, err
	}
	for cursor := ""; ; {
		q := url.Values{"state": {"all"}, "limit": {"200"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		res, err := send("item.list", func(ctx context.Context) (*client.Response, error) {
			return c.Do(ctx, client.Request{Method: "GET", Path: path, Query: q})
		})
		if err != nil {
			return nil, 0, err
		}
		page, err := client.Decode[api.ItemListOut](res)
		if err != nil {
			return nil, 0, unreadable(res, err, "")
		}
		steps = append(steps, page.Items...)
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].Position < steps[j].Position })
	var live []api.ItemRow
	var dropped *api.ItemRow
	for i, s := range steps {
		if s.State != "dropped" {
			live = append(live, s)
		} else if s.ID == which {
			dropped = &steps[i]
		}
	}
	fix := fmt.Sprintf("Fix: name a step by its place, 1 to %d, or by its id (baton call item.list key=%s state=all)", len(live), arc)
	place := 0
	if n, err := strconv.Atoi(which); err == nil {
		if n < 1 || n > len(live) {
			return nil, 0, Exit(ExitRefused, fmt.Errorf("%s's plan has %d open and done %s; there is no step %d. %s", arc, len(live), plural(len(live), "step"), n, fix))
		}
		place = n
	} else {
		for i, s := range live {
			if s.ID == which {
				place = i + 1
			}
		}
		if dropped != nil {
			return nil, 0, Exit(ExitRefused, fmt.Errorf("%s's step %s is dropped. Fix: make the ticket from an open step", arc, which))
		}
		if place == 0 {
			return nil, 0, Exit(ExitRefused, fmt.Errorf("%s's plan has no step %s. %s", arc, which, fix))
		}
	}
	step := live[place-1]
	if step.Truncated {
		path, err := client.FillPath("/v1/tickets/{key}/items/{id}", map[string]string{"key": arc, "id": step.ID})
		if err != nil {
			return nil, 0, err
		}
		res, err := send("item.get", func(ctx context.Context) (*client.Response, error) {
			return c.Do(ctx, client.Request{Method: "GET", Path: path})
		})
		if err != nil {
			return nil, 0, err
		}
		whole, err := client.Decode[api.ItemGetOut](res)
		if err != nil {
			return nil, 0, unreadable(res, err, "")
		}
		step.Text = whole.Item.Text
	}
	return &step, place, nil
}

// needsGoal says whether res refused a create for want of a goal alone.
func needsGoal(res *client.Response) bool {
	p := res.Problem
	if res.OK() || p == nil || p.Code != codeRequiredFieldsMissing || len(p.Violations) != 1 {
		return false
	}
	return p.Violations[0].Field == "summary.goal"
}

// stepTicketKey is baton step ticket's idempotency key: the arc, the step
// and the start of a SHA-256 over the type, title and goal it sends, so the
// same command run again sends the same key, and one with another type,
// title or goal a key of its own.
func stepTicketKey(arc, item, typ, title, goal string) string {
	h := sha256.Sum256([]byte(strconv.Itoa(len(typ)) + ":" + typ + strconv.Itoa(len(title)) + ":" + title + goal))
	return arc + ":step-ticket:" + strings.TrimPrefix(item, "i_") + ":" + hex.EncodeToString(h[:6])
}

// printWarnings prints the warnings of a success's answer, one line each,
// as warning CODE (FIELD): DETAIL, the field left out where the warning
// names none: a write keeps what it warns about, and the writer reads why.
func printWarnings(w io.Writer, body []byte) {
	var reply struct {
		Warnings []struct{ Code, Field, Detail string } `json:"warnings"`
	}
	if json.Unmarshal(body, &reply) != nil {
		return
	}
	for _, v := range reply.Warnings {
		if v.Field != "" {
			fmt.Fprintf(w, "warning %s (%s): %s\n", v.Code, v.Field, v.Detail)
		} else {
			fmt.Fprintf(w, "warning %s: %s\n", v.Code, v.Detail)
		}
	}
}
