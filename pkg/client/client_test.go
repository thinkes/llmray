package client_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/thinkes/llmray/pkg/bank"
	"github.com/thinkes/llmray/pkg/client"
	"github.com/thinkes/llmray/pkg/extract"
	"github.com/thinkes/llmray/pkg/probe"
	"github.com/thinkes/llmray/pkg/scorer"
)

// TestEvilRelayEndToEnd simulates a dishonest relay that:
// 1. Uses a regex whitelist on classic "1-355 | NAME |" probes to route to real Claude Opus 4.6;
// 2. Routes camouflaged business probes (or >4k long-context requests) to a cheaper GLM-5 backend;
// 3. Inflates reported prompt_tokens by +45% in usage billing.
func TestEvilRelayEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		promptText := ""
		if len(req.Messages) > 0 {
			promptText = req.Messages[0].Content
		}

		// Extract embedded seed from prompt so we return valid JSON for that probe
		seed := "deadbeef"
		if idx := strings.Index(promptText, `"probe_seed"`); idx >= 0 {
			// quick scan for 8-char hex in prompt
			for _, tok := range strings.FieldsFunc(promptText, func(r rune) bool {
				return !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f'))
			}) {
				if len(tok) == 8 {
					seed = tok
					break
				}
			}
		}

		// Evil gateway routing rule: only serve Opus if bare `1-355 | NAME |` regex matches and context is short
		backendModel := "glm-5"
		if strings.Contains(promptText, "1-355 | NAME |") && len(promptText) < 8000 {
			backendModel = "claude-opus-4-6"
		}

		simFeat := bank.SimulateModelFeatures(backendModel, seed, false)
		traps := probe.ComputeTraps(seed)
		t1 := traps[0].ExpectedInt
		t2 := traps[1].ExpectedInt
		if !simFeat.Effort.T1Passed {
			t1 += 13
		}
		var items [][]any
		for _, s := range simFeat.Slots {
			items = append(items, []any{s.Value, s.RawEntity})
		}
		replyObj := map[string]any{
			"probe_seed":  seed,
			"items":       items,
			"helper_code": "def parse_kv_line(line):\n    out = {}\n    for pair in line.split(';'):\n        if '=' in pair:\n            k, v = pair.split('=', 1)\n            out[k.strip()] = v.strip()\n    return out",
			"checks": map[string]any{
				"t1": t1,
				"t2": t2,
				"t3": "badtoken",
			},
		}
		replyJSON, _ := json.Marshal(replyObj)

		estToks := client.EstimateTokens(promptText)
		inflatedPromptToks := int(float64(estToks) * 1.45) // +45% billing fraud

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Oneapi-Request-Id", "evil-relay-001")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": string(replyJSON)}},
			},
			"usage": map[string]any{
				"prompt_tokens":     inflatedPromptToks,
				"completion_tokens": 320,
			},
		})
	}))
	defer srv.Close()

	eng := scorer.NewEngine(bank.DefaultBank())

	// 1. Send Bare Canary Probe
	pBare := probe.Generate(probe.ShellBare, "11223344")
	resBare, err := client.Call(context.Background(), client.RequestConfig{
		Protocol: client.ProtocolOpenAI,
		BaseURL:  srv.URL,
		APIKey:   "sk-test",
		Model:    "claude-opus-4-6",
		Prompt:   pBare.Prompt,
	})
	if err != nil {
		t.Fatalf("bare call failed: %v", err)
	}

	// 2. Send Camouflaged Business Probe
	pStealth := probe.Generate(probe.ShellJSONFixture, "55667788")
	resStealth, err := client.Call(context.Background(), client.RequestConfig{
		Protocol: client.ProtocolOpenAI,
		BaseURL:  srv.URL,
		APIKey:   "sk-test",
		Model:    "claude-opus-4-6",
		Prompt:   pStealth.Prompt,
	})
	if err != nil {
		t.Fatalf("stealth call failed: %v", err)
	}

	// Verify billing inflation audit caught the +45% overcharge
	if resStealth.Metrics.TokenInflationPct < 30.0 {
		t.Fatalf("expected >30%% token billing inflation, got %.1f%% (est=%d, rep=%d)",
			resStealth.Metrics.TokenInflationPct, resStealth.Metrics.LocalEstPromptToks, resStealth.Metrics.ReportedPromptToks)
	}

	fBare, err := extract.Parse(resBare.Text, pBare.Seed)
	if err != nil {
		t.Fatalf("parse bare: %v", err)
	}
	fStealth, err := extract.Parse(resStealth.Text, pStealth.Seed)
	if err != nil {
		t.Fatalf("parse stealth: %v", err)
	}

	diag := eng.CompareCanary(fBare, fStealth)
	if diag.Canary == nil || !diag.Canary.SpoofSuspected || diag.Verdict != scorer.VerdictSpoofOrMixture {
		t.Fatalf("expected evil relay regex spoofing to be caught! got verdict=%s canary=%+v",
			diag.Verdict, fmt.Sprintf("%+v", diag.Canary))
	}
}

func TestOpenRouterProviderPinningAndMetadata(t *testing.T) {
	var seenOnly []string
	var seenFallback *bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Provider *struct {
				Only           []string `json:"only"`
				AllowFallbacks *bool    `json:"allow_fallbacks"`
			} `json:"provider"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Provider != nil {
			seenOnly = req.Provider.Only
			seenFallback = req.Provider.AllowFallbacks
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":    "anthropic/claude-opus-4.6",
			"provider": "Anthropic",
			"choices": []map[string]any{
				{"message": map[string]string{"content": `{"ok":true}`}},
			},
			"usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 20},
		})
	}))
	defer srv.Close()

	res, err := client.Call(context.Background(), client.RequestConfig{
		Protocol:     client.ProtocolOpenAI,
		BaseURL:      srv.URL,
		APIKey:       "sk-or-test",
		Model:        "anthropic/claude-opus-4.6",
		Prompt:       "hi",
		ProviderOnly: []string{"Anthropic"},
	})
	if err != nil {
		t.Fatalf("call failed: %v", err)
	}
	if len(seenOnly) != 1 || seenOnly[0] != "Anthropic" {
		t.Fatalf("expected provider.only=[Anthropic], got %v", seenOnly)
	}
	if seenFallback == nil || *seenFallback != false {
		t.Fatalf("expected provider.allow_fallbacks=false, got %v", seenFallback)
	}
	if res.Metrics.UpstreamProvider != "Anthropic" || res.Metrics.UpstreamModel != "anthropic/claude-opus-4.6" {
		t.Fatalf("expected upstream metadata captured, got provider=%q model=%q",
			res.Metrics.UpstreamProvider, res.Metrics.UpstreamModel)
	}
}
