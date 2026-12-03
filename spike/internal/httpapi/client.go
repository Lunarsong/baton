package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
)

// Client calls the spike's HTTP API.
type Client struct {
	Base string
	HC   *http.Client
}

// Result is one response, or a request the caller cancelled.
type Result struct {
	Cancelled bool           // the caller's context ended before a response arrived
	Status    int            // HTTP status
	Code      string         // the problem code, for errors
	Retryable bool           // the problem's retryable flag
	Replayed  bool           // an idempotent replay
	Body      map[string]any // the decoded body
	Raw       []byte
	Err       error // a transport error that is not a cancellation
}

// OK reports a 2xx response.
func (r Result) OK() bool { return r.Status >= 200 && r.Status < 300 }

// Do sends one request with a bearer token and a JSON body.
func (c *Client) Do(ctx context.Context, method, path, token string, body any) Result {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return Result{Err: err}
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, rd)
	if err != nil {
		return Result{Err: err}
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HC.Do(req)
	if err != nil {
		if ctx.Err() != nil { // the caller cancelled; a client time-out is an error
			return Result{Cancelled: true}
		}
		return Result{Err: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		if ctx.Err() != nil {
			return Result{Cancelled: true}
		}
		return Result{Err: err}
	}
	r := Result{Status: resp.StatusCode, Raw: raw, Replayed: resp.Header.Get("Baton-Replayed") == "true"}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &r.Body); err != nil {
			r.Err = err
		}
	}
	if !r.OK() && r.Body != nil {
		r.Code, _ = r.Body["code"].(string)
		r.Retryable, _ = r.Body["retryable"].(bool)
	}
	return r
}
