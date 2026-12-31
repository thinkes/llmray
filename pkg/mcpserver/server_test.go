package mcpserver_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/thinkes/llmray/pkg/bank"
	"github.com/thinkes/llmray/pkg/mcpserver"
	"github.com/thinkes/llmray/pkg/probe"
	"github.com/thinkes/llmray/pkg/scorer"
)

func TestMCPStdioLifecycleAndAppResource(t *testing.T) {
	srv := mcpserver.New(scorer.NewEngine(bank.DefaultBank()))

	// Prepare a simulated JSON reply to pass into llmray_show_report
	seed := "1234abcd"
	sim := bank.SimulateModelFeatures("gemini-4-carbon", seed, false)
	traps := probe.ComputeTraps(seed)
	var items [][]any
	for _, s := range sim.Slots {
		items = append(items, []any{s.Value, s.RawEntity})
	}
	replyMap := map[string]any{
		"probe_seed":  seed,
		"items":       items,
		"helper_code": "def parse_kv_line(line: str) -> dict:\n    \"\"\"Doc\"\"\"\n    if not line:\n        return {}\n    out = {}\n    for item in line.split(\";\"):\n        if \"=\" in item:\n            k, v = item.split(\"=\", 1)\n            out[k.strip()] = v.strip()\n    return out",
		"checks": map[string]any{
			"t1": traps[0].ExpectedInt,
			"t2": traps[1].ExpectedInt,
			"t3": "bad",
		},
	}
	replyBytes, _ := json.Marshal(replyMap)
	showArgs, _ := json.Marshal(map[string]string{
		"response_json": string(replyBytes),
		"claimed_model": "Gemini 4 Carbon",
	})

	requests := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"ui://llmray/app.html"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"llmray_show_report","arguments":` + string(showArgs) + `}}`,
	}

	var out bytes.Buffer
	if err := srv.ServeStdio(strings.NewReader(strings.Join(requests, "\n")+"\n"), &out); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 { // 5 requests with IDs (notification produces no response)
		t.Fatalf("expected 5 JSON-RPC responses, got %d:\n%s", len(lines), out.String())
	}
	if !strings.Contains(lines[2], "text/html;profile=mcp-app") || !strings.Contains(lines[2], "appRoot") {
		t.Fatalf("resources/read missing MCP App HTML payload")
	}
	if !strings.Contains(lines[4], `"structuredContent"`) || !strings.Contains(lines[4], `"Gemini 4 Carbon"`) {
		t.Fatalf("tools/call llmray_show_report missing structuredContent diagnosis: %s", lines[4])
	}
}
