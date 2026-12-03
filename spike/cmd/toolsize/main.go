// Command toolsize measures each A11 profile's MCP tools/list result against
// the 14 KB budget of appendix C2 (assumed there, set from this measurement).
//
//	go run ./cmd/toolsize [-out report.json]
//
// For each profile it registers the profile's tools (internal/mcptools) on an
// official MCP Go SDK server, connects an SDK client over in-memory
// transports, calls tools/list, and records the bytes of the JSON-RPC
// response exactly as the server sent it: the whole message and its "result"
// member. It measures each profile with the tools' descriptions and without
// any, and without the C1 constraints, to show what each part costs.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"baton/spike/internal/mcptools"
)

const budget = 14 * 1024

type toolSize struct {
	Name  string `json:"name"`
	Bytes int    `json:"bytes"`
}

type measurement struct {
	ResultBytes  int        `json:"result_bytes"`
	MessageBytes int        `json:"message_bytes"`
	Tools        []toolSize `json:"tools"`
}

type row struct {
	Profile              string     `json:"profile"`
	Tools                int        `json:"tools"`
	ResultBytes          int        `json:"result_bytes"`
	MessageBytes         int        `json:"message_bytes"`
	ResultBytesNoDescs   int        `json:"result_bytes_without_descriptions"`
	ResultBytesNoLimits  int        `json:"result_bytes_without_constraints"`
	ResultBytesBare      int        `json:"result_bytes_without_either"`
	Budget               int        `json:"budget_bytes"`
	FitsBudget           bool       `json:"fits_budget"`
	ApproxTokens         int        `json:"approx_tokens_at_4_bytes"`
	Largest              []toolSize `json:"largest_tools"`
	MeanBytesPerTool     int        `json:"mean_bytes_per_tool"`
	SharedWithEvery      int        `json:"bytes_of_the_tools_every_profile_shares"`
	AddedByProfileTools  int        `json:"bytes_of_the_profiles_own_tools"`
	ProtocolVersionTried string     `json:"protocol_version"`
}

func main() {
	out := flag.String("out", "", "write the JSON report to this file")
	flag.Parse()
	ctx := context.Background()
	shared := map[string]bool{}
	for _, n := range mcptools.EveryProfile {
		shared[n] = true
	}
	var rows []row
	for _, p := range mcptools.ProfileNames {
		with, proto, err := measure(ctx, p, mcptools.Full)
		if err != nil {
			fail(err)
		}
		var sizes [3]int
		for i, v := range []mcptools.Variant{{Constraints: true}, {Descriptions: true}, {}} {
			m, _, err := measure(ctx, p, v)
			if err != nil {
				fail(err)
			}
			sizes[i] = m.ResultBytes
		}
		r := row{Profile: p, Tools: len(with.Tools), ResultBytes: with.ResultBytes, MessageBytes: with.MessageBytes,
			ResultBytesNoDescs: sizes[0], ResultBytesNoLimits: sizes[1], ResultBytesBare: sizes[2], Budget: budget, FitsBudget: with.ResultBytes <= budget,
			ApproxTokens: with.ResultBytes / 4, MeanBytesPerTool: with.ResultBytes / len(with.Tools), ProtocolVersionTried: proto}
		for _, t := range with.Tools {
			if shared[t.Name] {
				r.SharedWithEvery += t.Bytes
			} else {
				r.AddedByProfileTools += t.Bytes
			}
		}
		sorted := append([]toolSize(nil), with.Tools...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Bytes > sorted[j].Bytes })
		r.Largest = sorted[:min(5, len(sorted))]
		rows = append(rows, r)
	}
	fmt.Printf("%-12s %5s %9s %9s %9s %9s %9s %7s %s\n", "profile", "tools", "result", "message", "no descs", "no limits", "bare", "budget", "fits")
	for _, r := range rows {
		fmt.Printf("%-12s %5d %9d %9d %9d %9d %9d %7d %v\n", r.Profile, r.Tools, r.ResultBytes, r.MessageBytes, r.ResultBytesNoDescs,
			r.ResultBytesNoLimits, r.ResultBytesBare, r.Budget, r.FitsBudget)
	}
	for _, r := range rows {
		var parts []string
		for _, t := range r.Largest {
			parts = append(parts, fmt.Sprintf("%s %d", t.Name, t.Bytes))
		}
		fmt.Printf("%s: shared tools %d bytes, its own %d bytes; largest: %s\n", r.Profile, r.SharedWithEvery, r.AddedByProfileTools, strings.Join(parts, ", "))
	}
	if *out != "" {
		b, _ := json.MarshalIndent(rows, "", "  ")
		if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "toolsize:", err)
	os.Exit(1)
}

// measure lists one profile's tools through the SDK and returns the sizes of
// the tools/list response as it crossed the transport.
func measure(ctx context.Context, profile string, v mcptools.Variant) (*measurement, string, error) {
	server := mcp.NewServer(&mcp.Implementation{Name: "baton", Version: "0.0.0-spike"}, nil)
	for _, name := range mcptools.Profiles[profile] {
		tool := mcptools.ByName(name)
		schema, err := mcptools.Schema(tool, v)
		if err != nil {
			return nil, "", err
		}
		desc := tool.Description
		if !v.Descriptions {
			desc = ""
		}
		server.AddTool(&mcp.Tool{Name: name, Description: desc, InputSchema: schema},
			func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return &mcp.CallToolResult{}, nil
			})
	}
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		return nil, "", err
	}
	defer ss.Close()
	var wire bytes.Buffer
	client := mcp.NewClient(&mcp.Implementation{Name: "toolsize", Version: "0"}, nil)
	cs, err := client.Connect(ctx, &mcp.LoggingTransport{Transport: ct, Writer: &wire}, nil)
	if err != nil {
		return nil, "", err
	}
	defer cs.Close()
	listed, err := cs.ListTools(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	if listed.NextCursor != "" {
		return nil, "", fmt.Errorf("%s: tools/list was paged", profile)
	}
	proto := cs.InitializeResult().ProtocolVersion
	sc := bufio.NewScanner(&wire)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line, ok := strings.CutPrefix(sc.Text(), "read: ")
		if !ok || !strings.Contains(line, `"tools":[`) {
			continue
		}
		var msg struct {
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			return nil, "", err
		}
		var res struct {
			Tools []json.RawMessage `json:"tools"`
		}
		if err := json.Unmarshal(msg.Result, &res); err != nil {
			return nil, "", err
		}
		m := &measurement{ResultBytes: len(msg.Result), MessageBytes: len(line)}
		for _, raw := range res.Tools {
			var named struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(raw, &named)
			m.Tools = append(m.Tools, toolSize{named.Name, len(raw)})
		}
		if len(m.Tools) != len(mcptools.Profiles[profile]) {
			return nil, "", fmt.Errorf("%s: listed %d tools, registered %d", profile, len(m.Tools), len(mcptools.Profiles[profile]))
		}
		return m, proto, nil
	}
	return nil, "", fmt.Errorf("%s: no tools/list response on the wire", profile)
}
