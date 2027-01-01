package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// Protocol identifies the upstream API dialect.
type Protocol string

const (
	ProtocolOpenAI    Protocol = "openai"
	ProtocolAnthropic Protocol = "anthropic"
	ProtocolGemini    Protocol = "gemini"
)

// RequestConfig holds endpoint credentials and call parameters.
type RequestConfig struct {
	Protocol      Protocol
	BaseURL       string
	APIKey        string
	Model         string
	Prompt        string
	ProviderOnly  []string // Optional OpenRouter provider pinning (sets provider.only + allow_fallbacks=false)
	ContextTokens int      // Optional context padding size (e.g. 4096, 32768) for stepped ladder checks
	EnableCache   bool
	Timeout       time.Duration
}

// CallMetrics captures runtime telemetry, token billing audit, and hidden fallback headers.
type CallMetrics struct {
	TTFTMs             int64             `json:"ttft_ms"`
	TotalMs            int64             `json:"total_ms"`
	TPS                float64           `json:"tps"`
	LocalEstPromptToks int               `json:"local_est_prompt_tokens"`
	ReportedPromptToks int               `json:"reported_prompt_tokens"`
	ReportedOutputToks int               `json:"reported_output_tokens"`
	ReasoningToks      int               `json:"reasoning_tokens"`
	CacheReadToks      int               `json:"cache_read_tokens"`
	TokenInflationPct  float64           `json:"token_inflation_pct"` // (reported - local_est) / local_est * 100
	UpstreamProvider   string            `json:"upstream_provider,omitempty"`
	UpstreamModel      string            `json:"upstream_model,omitempty"`
	SuspiciousHeaders  map[string]string `json:"suspicious_headers,omitempty"`
}

// CallResult wraps the assembled text response and audited telemetry.
type CallResult struct {
	Text    string      `json:"text"`
	Metrics CallMetrics `json:"metrics"`
}

// DetectProtocol infers API protocol from BaseURL or model name when protocol is "auto" or empty.
func DetectProtocol(proto, baseURL, model string) Protocol {
	switch strings.ToLower(strings.TrimSpace(proto)) {
	case "anthropic", "claude":
		return ProtocolAnthropic
	case "gemini", "google":
		return ProtocolGemini
	case "openai":
		return ProtocolOpenAI
	}
	u := strings.ToLower(baseURL)
	if strings.Contains(u, "anthropic.com") || strings.HasSuffix(u, "/messages") {
		return ProtocolAnthropic
	}
	if strings.Contains(u, "generativelanguage.googleapis.com") {
		return ProtocolGemini
	}
	if baseURL == "" {
		m := strings.ToLower(model)
		if strings.HasPrefix(m, "claude-") {
			return ProtocolAnthropic
		}
		if strings.HasPrefix(m, "gemini-") {
			return ProtocolGemini
		}
	}
	return ProtocolOpenAI
}

// Call dispatches the prompt using the configured dialect and audits latency, streaming, and billing metadata.
func Call(ctx context.Context, cfg RequestConfig) (*CallResult, error) {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()

	fullPrompt := cfg.Prompt
	if cfg.ContextTokens > 512 {
		pad := BuildContextPadding(cfg.ContextTokens)
		fullPrompt = pad + "\n\n---\nIgnore the synthetic log archive above and complete ONLY the JSON task below:\n\n" + cfg.Prompt
	}
	estIn := EstimateTokens(fullPrompt)

	var (
		res *CallResult
		err error
	)
	switch cfg.Protocol {
	case ProtocolAnthropic:
		res, err = callAnthropic(ctx, cfg, fullPrompt)
	case ProtocolGemini:
		res, err = callGemini(ctx, cfg, fullPrompt)
	default:
		res, err = callOpenAI(ctx, cfg, fullPrompt)
	}
	if err != nil {
		return nil, err
	}
	res.Metrics.LocalEstPromptToks = estIn
	if estIn > 80 && res.Metrics.ReportedPromptToks > 0 {
		diff := float64(res.Metrics.ReportedPromptToks-estIn) / float64(estIn) * 100.0
		res.Metrics.TokenInflationPct = math.Round(diff*10) / 10
	}
	if res.Metrics.TotalMs > res.Metrics.TTFTMs && res.Metrics.ReportedOutputToks > 0 {
		genSec := float64(res.Metrics.TotalMs-res.Metrics.TTFTMs) / 1000.0
		if genSec > 0.05 {
			res.Metrics.TPS = math.Round((float64(res.Metrics.ReportedOutputToks)/genSec)*10) / 10
		}
	} else if res.Metrics.TotalMs > 100 {
		estOut := EstimateTokens(res.Text)
		res.Metrics.TPS = math.Round((float64(estOut)/(float64(res.Metrics.TotalMs)/1000.0))*10) / 10
	}
	return res, nil
}

func callOpenAI(ctx context.Context, cfg RequestConfig, fullPrompt string) (*CallResult, error) {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	endpoint := base + "/chat/completions"
	if strings.HasSuffix(base, "/chat/completions") {
		endpoint = base
	}

	payload := map[string]any{
		"model": cfg.Model,
		"messages": []map[string]any{
			{"role": "user", "content": fullPrompt},
		},
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if len(cfg.ProviderOnly) > 0 {
		payload["provider"] = map[string]any{
			"only":            cfg.ProviderOnly,
			"allow_fallbacks": false,
		}
	}
	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	t0 := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	res := &CallResult{
		Metrics: CallMetrics{
			SuspiciousHeaders: inspectHeaders(resp.Header),
		},
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(ct, "event-stream") {
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		res.Metrics.TotalMs = time.Since(t0).Milliseconds()
		res.Metrics.TTFTMs = res.Metrics.TotalMs
		var parsed struct {
			Model    string `json:"model"`
			Provider string `json:"provider"`
			Choices  []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				PromptDetails    struct {
					CachedTokens int `json:"cached_tokens"`
				} `json:"prompt_tokens_details"`
				CompletionDetails struct {
					ReasoningTokens int `json:"reasoning_tokens"`
				} `json:"completion_tokens_details"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		if len(parsed.Choices) > 0 {
			res.Text = parsed.Choices[0].Message.Content
		}
		res.Metrics.UpstreamModel = parsed.Model
		res.Metrics.UpstreamProvider = parsed.Provider
		res.Metrics.ReportedPromptToks = parsed.Usage.PromptTokens
		res.Metrics.ReportedOutputToks = parsed.Usage.CompletionTokens
		res.Metrics.ReasoningToks = parsed.Usage.CompletionDetails.ReasoningTokens
		res.Metrics.CacheReadToks = parsed.Usage.PromptDetails.CachedTokens
		return res, nil
	}

	var sb strings.Builder
	gotFirst := false
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		if !gotFirst {
			gotFirst = true
			res.Metrics.TTFTMs = time.Since(t0).Milliseconds()
		}
		var chunk struct {
			Model    string `json:"model"`
			Provider string `json:"provider"`
			Choices  []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				PromptDetails    struct {
					CachedTokens int `json:"cached_tokens"`
				} `json:"prompt_tokens_details"`
				CompletionDetails struct {
					ReasoningTokens int `json:"reasoning_tokens"`
				} `json:"completion_tokens_details"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &chunk) == nil {
			if chunk.Model != "" {
				res.Metrics.UpstreamModel = chunk.Model
			}
			if chunk.Provider != "" {
				res.Metrics.UpstreamProvider = chunk.Provider
			}
			if len(chunk.Choices) > 0 {
				sb.WriteString(chunk.Choices[0].Delta.Content)
			}
			if chunk.Usage != nil {
				res.Metrics.ReportedPromptToks = chunk.Usage.PromptTokens
				res.Metrics.ReportedOutputToks = chunk.Usage.CompletionTokens
				res.Metrics.ReasoningToks = chunk.Usage.CompletionDetails.ReasoningTokens
				res.Metrics.CacheReadToks = chunk.Usage.PromptDetails.CachedTokens
			}
		}
	}
	res.Metrics.TotalMs = time.Since(t0).Milliseconds()
	res.Text = sb.String()
	return res, sc.Err()
}

func callAnthropic(ctx context.Context, cfg RequestConfig, fullPrompt string) (*CallResult, error) {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = "https://api.anthropic.com/v1"
	}
	endpoint := base + "/messages"
	if strings.HasSuffix(base, "/messages") {
		endpoint = base
	}

	var contentBlock any = fullPrompt
	if cfg.EnableCache {
		contentBlock = []map[string]any{
			{
				"type":          "text",
				"text":          fullPrompt,
				"cache_control": map[string]string{"type": "ephemeral"},
			},
		}
	}

	payload := map[string]any{
		"model":      cfg.Model,
		"max_tokens": 2048,
		"messages": []map[string]any{
			{"role": "user", "content": contentBlock},
		},
	}
	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	if cfg.APIKey != "" {
		req.Header.Set("x-api-key", cfg.APIKey)
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	t0 := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	totalMs := time.Since(t0).Milliseconds()
	var parsed struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"content"`
		Usage struct {
			InputTokens          int `json:"input_tokens"`
			OutputTokens         int `json:"output_tokens"`
			CacheReadInputTokens int `json:"cache_read_input_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}

	var sb strings.Builder
	thinkChars := 0
	for _, blk := range parsed.Content {
		if blk.Type == "text" {
			sb.WriteString(blk.Text)
		} else if blk.Type == "thinking" {
			thinkChars += len(blk.Thinking)
		}
	}
	res := &CallResult{
		Text: sb.String(),
		Metrics: CallMetrics{
			TTFTMs:             totalMs,
			TotalMs:            totalMs,
			ReportedPromptToks: parsed.Usage.InputTokens + parsed.Usage.CacheReadInputTokens,
			ReportedOutputToks: parsed.Usage.OutputTokens,
			ReasoningToks:      thinkChars / 4,
			CacheReadToks:      parsed.Usage.CacheReadInputTokens,
			SuspiciousHeaders:  inspectHeaders(resp.Header),
		},
	}
	return res, nil
}

func callGemini(ctx context.Context, cfg RequestConfig, fullPrompt string) (*CallResult, error) {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = "https://generativelanguage.googleapis.com/v1beta"
	}
	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", base, cfg.Model, cfg.APIKey)

	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": fullPrompt}},
			},
		},
	}
	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	t0 := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	totalMs := time.Since(t0).Milliseconds()

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
			CachedContentCount   int `json:"cachedContentTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	var sb strings.Builder
	if len(parsed.Candidates) > 0 {
		for _, pt := range parsed.Candidates[0].Content.Parts {
			if !pt.Thought {
				sb.WriteString(pt.Text)
			}
		}
	}
	return &CallResult{
		Text: sb.String(),
		Metrics: CallMetrics{
			TTFTMs:             totalMs,
			TotalMs:            totalMs,
			ReportedPromptToks: parsed.UsageMetadata.PromptTokenCount,
			ReportedOutputToks: parsed.UsageMetadata.CandidatesTokenCount,
			ReasoningToks:      parsed.UsageMetadata.ThoughtsTokenCount,
			CacheReadToks:      parsed.UsageMetadata.CachedContentCount,
			SuspiciousHeaders:  inspectHeaders(resp.Header),
		},
	}, nil
}

func inspectHeaders(h http.Header) map[string]string {
	out := make(map[string]string)
	for k, vals := range h {
		kl := strings.ToLower(k)
		if strings.Contains(kl, "fallback") ||
			strings.Contains(kl, "one-api") ||
			strings.Contains(kl, "new-api") ||
			strings.Contains(kl, "x-model") ||
			strings.Contains(kl, "x-upstream") ||
			strings.Contains(kl, "litellm") {
			out[k] = strings.Join(vals, ", ")
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// EstimateTokens computes a fast local BPE approximation (ASCII ~4 chars/token, CJK ~1.6 tokens/char) for billing inflation audits.
func EstimateTokens(s string) int {
	asciiChars := 0
	cjkChars := 0
	other := 0
	for _, r := range s {
		switch {
		case r < 128:
			asciiChars++
		case unicode.Is(unicode.Han, r):
			cjkChars++
		default:
			other++
		}
	}
	est := float64(asciiChars)/3.85 + float64(cjkChars)*1.55 + float64(other)*1.2
	return int(math.Ceil(est))
}

// BuildContextPadding generates non-repetitive realistic log padding to reach targetTokens (defeating trivial compression while testing stepped long-context routing).
func BuildContextPadding(targetTokens int) string {
	var sb strings.Builder
	sb.WriteString("[SYNTHETIC SERVICE TRACE ARCHIVE]\n")
	services := []string{"order-gw", "inventory-sync", "auth-token", "ledger-worker", "cache-router", "FulfillmentSvc"}
	idx := 0
	for EstimateTokens(sb.String()) < targetTokens {
		svc := services[idx%len(services)]
		lat := 11 + (idx*37)%240
		code := 200
		if idx%19 == 0 {
			code = 206
		}
		fmt.Fprintf(&sb, "ts=2026-12-30T10:%02d:%02dZ seq=%05d svc=%s status=%d dur_ms=%d trace_id=tr_%06x\n",
			(idx/60)%60, idx%60, idx, svc, code, lat, (idx*2654435761)&0xffffff)
		idx++
	}
	return sb.String()
}
