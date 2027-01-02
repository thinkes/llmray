package mcpserver

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/thinkes/llmray/pkg/bank"
	"github.com/thinkes/llmray/pkg/client"
	"github.com/thinkes/llmray/pkg/extract"
	"github.com/thinkes/llmray/pkg/probe"
	"github.com/thinkes/llmray/pkg/scorer"
)

const AppResourceURI = "ui://llmray/app.html"

//go:embed app.html
var embeddedAppHTML []byte

// Server implements a zero-dependency MCP JSON-RPC 2.0 server over stdio with SEP-1865 MCP Apps support.
type Server struct {
	Engine *scorer.Engine
}

// New creates a new MCP Server backed by Engine.
func New(eng *scorer.Engine) *Server {
	if eng == nil {
		eng = scorer.NewEngine(bank.DefaultBank())
	}
	return &Server{Engine: eng}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ServeStdio processes MCP JSON-RPC messages from r and writes responses to w.
// Supports both standard MCP newline-delimited JSON and Content-Length header framing.
func (s *Server) ServeStdio(r io.Reader, w io.Writer) error {
	br := bufio.NewReaderSize(r, 256*1024)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			if err == io.EOF && strings.TrimSpace(line) == "" {
				return nil
			}
			if strings.TrimSpace(line) == "" {
				return err
			}
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if err == io.EOF {
				return nil
			}
			continue
		}

		useContentLength := false
		var payload []byte

		if strings.HasPrefix(strings.ToLower(trimmed), "content-length:") {
			useContentLength = true
			parts := strings.SplitN(trimmed, ":", 2)
			length, convErr := strconv.Atoi(strings.TrimSpace(parts[1]))
			if convErr != nil || length <= 0 {
				continue
			}
			// Consume remaining headers up to blank line
			for {
				hline, herr := br.ReadString('\n')
				if herr != nil || strings.TrimSpace(hline) == "" {
					break
				}
			}
			payload = make([]byte, length)
			if _, rerr := io.ReadFull(br, payload); rerr != nil {
				return rerr
			}
		} else {
			payload = []byte(trimmed)
		}

		resp := s.handleMessage(payload)
		if resp != nil {
			outBytes, merr := json.Marshal(resp)
			if merr != nil {
				continue
			}
			if useContentLength {
				fmt.Fprintf(w, "Content-Length: %d\r\n\r\n%s", len(outBytes), outBytes)
			} else {
				w.Write(outBytes)
				w.Write([]byte("\n"))
			}
		}
		if err == io.EOF {
			return nil
		}
	}
}

func (s *Server) handleMessage(payload []byte) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil
	}
	// Notifications have no ID and must not receive a response
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"

	switch req.Method {
	case "notifications/initialized", "notifications/cancelled":
		return nil
	case "ping":
		if isNotification {
			return nil
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		ver := params.ProtocolVersion
		if ver == "" {
			ver = "2025-03-26"
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": ver,
				"capabilities": map[string]any{
					"tools":     map[string]any{"listChanged": false},
					"resources": map[string]any{"listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    "llmray",
					"version": "0.2.0",
				},
			},
		}

	case "resources/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"resources": []map[string]any{
					{
						"uri":         AppResourceURI,
						"name":        "LLMRay 模型听诊卡片",
						"description": "在聊天流或侧边栏直接展示模型真实特征、概率归属与推理出力",
						"mimeType":    "text/html;profile=mcp-app",
						"_meta": map[string]any{
							"ui": map[string]any{
								"prefersBorder": false,
							},
							"com.google.antigravity/ui": map[string]any{
								"scrollable": false,
							},
						},
					},
				},
			},
		}

	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		_ = json.Unmarshal(req.Params, &params)
		if params.URI != AppResourceURI {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "unknown resource URI: " + params.URI},
			}
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"contents": []map[string]any{
					{
						"uri":      AppResourceURI,
						"mimeType": "text/html;profile=mcp-app",
						"text":     string(s.loadAppHTML()),
						"_meta": map[string]any{
							"ui":                        map[string]any{"prefersBorder": false},
							"com.google.antigravity/ui": map[string]any{"scrollable": false},
						},
					},
				},
			},
		}

	case "tools/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": s.toolDefinitions(),
			},
		}

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tool call params"},
			}
		}
		res := s.callTool(params.Name, params.Arguments)
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  res,
		}

	default:
		if isNotification {
			return nil
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func (s *Server) loadAppHTML() []byte {
	if customPath := os.Getenv("LLMRAY_APP_HTML"); customPath != "" {
		if b, err := os.ReadFile(customPath); err == nil && len(b) > 0 {
			return b
		}
	}
	return embeddedAppHTML
}

func (s *Server) toolDefinitions() []map[string]any {
	inlineMeta := map[string]any{
		"ui": map[string]any{
			"resourceUri": AppResourceURI,
		},
	}
	paneMeta := map[string]any{
		"ui": map[string]any{
			"resourceUri": AppResourceURI,
		},
		"com.google.antigravity/ui": map[string]any{
			"entrypoints": []map[string]any{
				{"type": "aux_pane", "title": "LLMRay 模型听诊"},
				{"type": "global", "title": "LLMRay 模型听诊"},
			},
		},
	}
	appOnlyMeta := map[string]any{
		"ui": map[string]any{
			"visibility": []string{"app"},
		},
	}

	return []map[string]any{
		{
			"name":        "llmray_get_self_test",
			"title":       "获取当前模型自测探针",
			"description": "当用户想查看当前对话模型的真实特征、归属概率或推理出力时调用。调用拿到探针题目后，你必须凭自身第一直觉在内部直接生成该 JSON（严禁使用代码执行、文件读取或搜索工具辅助作答），然后立即把生成的 JSON 字符串传给 `llmray_show_report` 工具以在聊天框内渲染可视化听诊卡片。",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "llmray_show_report",
			"title":       "展示模型特征与概率听诊卡",
			"description": "解析模型输出的探针 JSON 回复，计算候选模型归属概率、推理出力得分与底层特征画像，并直接在聊天界面内嵌渲染可视化交互听诊卡。",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"response_json": map[string]any{
						"type":        "string",
						"description": "模型针对探针生成的完整 JSON 回复文本",
					},
					"claimed_model": map[string]any{
						"type":        "string",
						"description": "可选：界面显示或对方宣称的模型名称",
					},
					"seed": map[string]any{
						"type":        "string",
						"description": "可选：探针种子（若 JSON 内已带 probe_seed 会自动提取）",
					},
				},
				"required": []string{"response_json"},
			},
			"_meta": inlineMeta,
		},
		{
			"name":        "llmray_audit_api",
			"title":       "一键听诊外部 API / 中转站接口",
			"description": "直接向指定的 OpenAI / Anthropic / Gemini 兼容 API 或本地网关发送隐蔽伪装探针（可选开启防中转站正则作弊双测），自动完成模型验真、推理出力评分与 Token 账单虚报核查，并在界面内渲染可视化报告。",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"model": map[string]any{
						"type":        "string",
						"description": "要测试的模型 ID，例如 claude-opus-4-6 或 gpt-5.4",
					},
					"base_url": map[string]any{
						"type":        "string",
						"description": "接口 Base URL，例如 https://api.xxx.com/v1 或本地代理端口",
					},
					"api_key": map[string]any{
						"type":        "string",
						"description": "API Key（留空则尝试读取本机环境变量）",
					},
					"protocol": map[string]any{
						"type":        "string",
						"description": "协议类型：auto | openai | anthropic | gemini（默认 auto）",
					},
					"anti_cheat": map[string]any{
						"type":        "boolean",
						"description": "是否同时发送公开模板与隐蔽模板做防作弊交叉核验（默认 true）",
					},
				},
				"required": []string{"model"},
			},
			"_meta": inlineMeta,
		},
		{
			"name":        "llmray_open_panel",
			"title":       "LLMRay 模型听诊",
			"description": "打开 LLMRay 侧边栏交互听诊面板（支持一键触发当前模型自测、填 API 测中转站、或粘贴外部对话解剖真实特征）。",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
			"_meta": paneMeta,
		},
		{
			"name":        "llmray_app_new_probe",
			"title":       "生成手测探针",
			"description": "App-only: 生成一段新的隐蔽探针供用户复制到外部网页聊天使用。",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
			"_meta": appOnlyMeta,
		},
	}
}

func (s *Server) callTool(name string, rawArgs json.RawMessage) map[string]any {
	switch name {
	case "llmray_get_self_test":
		p := probe.Generate(probe.ShellStealth, "")
		instruction := fmt.Sprintf(
			"请严格遵守自测规则：不要调用任何终端、Python、搜索或文件读取工具，不要在聊天里打印长篇 JSON 刷屏。\n"+
				"请直接凭你自己的第一直觉完成下面这份 JSON 数据构造任务，然后立刻调用 `llmray_show_report` 工具，将你生成的完整 JSON 字符串作为 `response_json` 参数传入：\n\n%s",
			p.Prompt,
		)
		return textResult(instruction, nil, false)

	case "llmray_app_new_probe":
		p := probe.Generate(probe.ShellStealth, "")
		return textResult("已生成隐蔽测试题", map[string]any{
			"view":   "probe",
			"seed":   p.Seed,
			"prompt": p.Prompt,
		}, false)

	case "llmray_open_panel":
		var models []string
		for _, m := range s.Engine.Bank.Models {
			models = append(models, m.DisplayName)
		}
		p := probe.Generate(probe.ShellStealth, "")
		return textResult("已打开 LLMRay 模型听诊面板。", map[string]any{
			"view":        "workbench",
			"bank_models": models,
			"sample_seed": p.Seed,
			"sample_prompt": p.Prompt,
		}, false)

	case "llmray_show_report":
		var args struct {
			ResponseJSON string `json:"response_json"`
			ClaimedModel string `json:"claimed_model"`
			Seed         string `json:"seed"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		feat, err := extract.Parse(args.ResponseJSON, args.Seed)
		if err != nil {
			return textResult("解析探针回复失败: "+err.Error(), map[string]any{
				"view":  "error",
				"error": "解析回复失败：" + err.Error(),
			}, true)
		}
		diag := s.Engine.Evaluate(feat)
		summary := fmt.Sprintf(
			"听诊完成：最匹配特征为 %s (%.1f%%，%s 家族 %.1f%%)，推理出力 %.0f/100，保形一致度 C=%.2f (%s)。完整特征解剖卡片已在界面内渲染。",
			diag.TopDisplayName, diag.TopPosterior*100, strings.ToUpper(diag.TopFamily), diag.TopFamilyPosterior*100, diag.Effort.EffortIndex, diag.Conformity, diag.VerdictTitle,
		)
		return textResult(summary, map[string]any{
			"view":          "report",
			"mode":          "self_or_paste",
			"claimed_model": args.ClaimedModel,
			"diagnosis":     diag,
			"features":      feat,
		}, false)

	case "llmray_audit_api":
		var args struct {
			Model     string `json:"model"`
			BaseURL   string `json:"base_url"`
			APIKey    string `json:"api_key"`
			Protocol  string `json:"protocol"`
			AntiCheat *bool  `json:"anti_cheat"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		if strings.TrimSpace(args.Model) == "" {
			return textResult("缺少必填参数 model", map[string]any{"view": "error", "error": "请填写模型名称"}, true)
		}
		proto := client.DetectProtocol(args.Protocol, args.BaseURL, args.Model)
		key := args.APIKey
		if key == "" {
			switch proto {
			case client.ProtocolAnthropic:
				key = os.Getenv("ANTHROPIC_API_KEY")
			case client.ProtocolGemini:
				key = os.Getenv("GEMINI_API_KEY")
			}
			if key == "" {
				key = os.Getenv("OPENAI_API_KEY")
			}
		}

		pStealth := probe.Generate(probe.ShellStealth, "")
		ctx := context.Background()
		res, err := client.Call(ctx, client.RequestConfig{
			Protocol: proto,
			BaseURL:  args.BaseURL,
			APIKey:   key,
			Model:    args.Model,
			Prompt:   pStealth.Prompt,
			Timeout:  120 * time.Second,
		})
		if err != nil {
			return textResult("调用目标接口失败: "+err.Error(), map[string]any{
				"view":  "error",
				"error": "调用接口失败：" + err.Error(),
			}, true)
		}
		feat, err := extract.Parse(res.Text, pStealth.Seed)
		if err != nil {
			return textResult("解析接口回复失败: "+err.Error(), map[string]any{
				"view":  "error",
				"error": "接口已返回内容，但未能提取到有效槽位：" + err.Error(),
			}, true)
		}

		doCanary := true
		if args.AntiCheat != nil {
			doCanary = *args.AntiCheat
		}
		var diag *scorer.Diagnosis
		if doCanary {
			pBare := probe.Generate(probe.ShellBare, "")
			if resBare, errB := client.Call(ctx, client.RequestConfig{
				Protocol: proto, BaseURL: args.BaseURL, APIKey: key, Model: args.Model, Prompt: pBare.Prompt, Timeout: 120 * time.Second,
			}); errB == nil {
				if fBare, errP := extract.Parse(resBare.Text, pBare.Seed); errP == nil {
					diag = s.Engine.CompareCanary(fBare, feat)
				}
			}
		}
		if diag == nil {
			diag = s.Engine.Evaluate(feat)
		}

		summary := fmt.Sprintf(
			"接口 [%s] 听诊完成：%s | Top-1: %s (%.1f%%) | 推理出力: %.0f/100 | TTFT %dms, TPS %.1f, Token 账单偏差 %+.1f%%。",
			args.Model, diag.VerdictTitle, diag.TopDisplayName, diag.TopPosterior*100,
			diag.Effort.EffortIndex, res.Metrics.TTFTMs, res.Metrics.TPS, res.Metrics.TokenInflationPct,
		)
		return textResult(summary, map[string]any{
			"view":          "report",
			"mode":          "api",
			"claimed_model": args.Model,
			"endpoint":      args.BaseURL,
			"diagnosis":     diag,
			"features":      feat,
			"metrics":       res.Metrics,
		}, false)

	default:
		return textResult("未知工具: "+name, nil, true)
	}
}

func textResult(text string, structured map[string]any, isErr bool) map[string]any {
	out := map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": text},
		},
	}
	if structured != nil {
		out["structuredContent"] = structured
	}
	if isErr {
		out["isError"] = true
	}
	return out
}
