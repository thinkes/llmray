package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/thinkes/llmray/pkg/bank"
	"github.com/thinkes/llmray/pkg/client"
	"github.com/thinkes/llmray/pkg/extract"
	"github.com/thinkes/llmray/pkg/mcpserver"
	"github.com/thinkes/llmray/pkg/probe"
	"github.com/thinkes/llmray/pkg/report"
	"github.com/thinkes/llmray/pkg/scorer"
	"github.com/thinkes/llmray/web"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	sub := os.Args[1]
	args := os.Args[2:]

	var err error
	switch sub {
	case "mcp":
		err = cmdMCP(args)
	case "probe":
		err = cmdProbe(args)
	case "paste":
		err = cmdPaste(args)
	case "check":
		err = cmdCheck(args)
	case "ui":
		err = cmdUI(args)
	case "collect":
		err = cmdCollect(args)
	case "record":
		err = cmdRecord(args)
	case "calibrate":
		err = cmdCalibrate(args)
	case "diff":
		err = cmdDiff(args)
	case "update-bank":
		err = cmdUpdateBank(args)
	case "-h", "--help", "help":
		printUsage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", sub)
		printUsage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`LLMRay — 大模型实况听诊器 (Identity × Effort × Conformal Drift)

Usage:
  llmray <command> [flags]

Commands:
  mcp        启动内置 MCP App 服务端 (接入 Antigravity / Claude Code / Cursor，支持对话内嵌卡片与侧边栏听诊台)
  probe      生成多态业务伪装探针 (复制到官方 Claude / Gemini / Codex 网页或 IDE 手测)
  paste      离线解析粘贴的模型回复，输出双维概率/出力/暗改漂移报告及 SVG 体检卡
  check      对接 API / 中转站深度体检 (支持 --canary 明暗反作弊、--rounds 混池分解、--ladder 阶梯长文压测)
  ui         启动零依赖本地可视化工作台 (内置单文件网页，纯本地运行)
  collect    批量采集官方直连基准样本 (.jsonl)，支持 --provider 锁定原厂节点并自动做灰度纯度自检
  record     离线录入单条手测/自测回复到 .jsonl（适用于 Antigravity / 网页端等无独立 API 模型）
  calibrate  从 .jsonl 拟合基准库（支持多期快照保留、--merge-default 增量合并与灰度双峰报警/拆簇）
  diff         检测单个 .jsonl 是否混入灰度分流（--purity），或对比两期样本/库内快照是否静默换版
  update-bank  免重编一键在线拉取最新基准库 (bank.v1.json.gz) 到本机缓存，CLI 与 MCP 自动生效
`)
}

func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	bankPath := fs.String("bank", "", "可选自定义基准库路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	eng, err := loadEngine(*bankPath)
	if err != nil {
		return err
	}
	srv := mcpserver.New(eng)
	return srv.ServeStdio(os.Stdin, os.Stdout)
}

func loadEngine(bankPath string) (*scorer.Engine, error) {
	resolved := resolveBankPath(bankPath)
	if resolved == "" {
		return scorer.NewEngine(bank.DefaultBank()), nil
	}
	rb, err := bank.LoadFromFile(resolved)
	if err != nil {
		return nil, fmt.Errorf("load bank %s: %w", resolved, err)
	}
	return scorer.NewEngine(rb), nil
}

func resolveBankPath(explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return explicit
	}
	if envPath := strings.TrimSpace(os.Getenv("LLMRAY_BANK")); envPath != "" {
		return envPath
	}
	var candidates []string
	// 1. User-updated global cache (~/.llmray/bank.v1.json.gz) takes precedence when present
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates,
			filepath.Join(home, ".llmray", "bank.v1.json.gz"),
			filepath.Join(home, ".llmray", "bank.v1.json"),
		)
	}
	// 2. Working directory data/ folder
	candidates = append(candidates,
		filepath.Join("data", "bank.v1.json.gz"),
		filepath.Join("data", "bank.v1.json"),
	)
	// 3. Alongside executable (flat release zip or plugin bin/ + data/ layout)
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "data", "bank.v1.json.gz"),
			filepath.Join(exeDir, "data", "bank.v1.json"),
			filepath.Join(exeDir, "..", "data", "bank.v1.json.gz"),
			filepath.Join(exeDir, "..", "data", "bank.v1.json"),
		)
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func cmdProbe(args []string) error {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	shell := fs.String("shell", "stealth", "探针外壳: stealth | json_fixture | config_audit | ts_mock | bare")
	seed := fs.String("seed", "", "可选固定 8 位 hex 种子 (默认随机生成并内嵌到输出)")
	asJSON := fs.Bool("json", false, "以 JSON 格式输出完整探针元数据")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p := probe.Generate(probe.ShellKind(*shell), *seed)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(p)
	}
	fmt.Fprintf(os.Stderr, "# [LLMRay Probe] seed=%s shell=%s (复制下方全部内容发送给待测模型)\n\n", p.Seed, p.EffectiveKind)
	fmt.Println(p.Prompt)
	return nil
}

func cmdPaste(args []string) error {
	fs := flag.NewFlagSet("paste", flag.ContinueOnError)
	inFile := fs.String("in", "", "模型回复文件路径 (留空则从标准输入 stdin 读取)")
	seed := fs.String("seed", "", "备用种子 (若模型回复 JSON 中已含 probe_seed 会自动识别)")
	claimed := fs.String("claimed", "", "可选声称模型名 (显示在体检报告上)")
	bankPath := fs.String("bank", "", "可选自定义基准库路径 (.json / .json.gz)")
	svgOut := fs.String("svg", "", "导出高颜值 SVG 体检卡路径 (例如 report.svg)")
	jsonOut := fs.String("json", "", "导出完整诊断 JSON 路径")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var rawBytes []byte
	var err error
	if *inFile != "" {
		rawBytes, err = os.ReadFile(*inFile)
	} else {
		rawBytes, err = io.ReadAll(os.Stdin)
	}
	if err != nil {
		return err
	}

	eng, err := loadEngine(*bankPath)
	if err != nil {
		return err
	}
	feat, err := extract.Parse(string(rawBytes), *seed)
	if err != nil {
		return err
	}
	diag := eng.Evaluate(feat)
	meta := report.Meta{
		ClaimedModel: *claimed,
		Rounds:       1,
		ShellMode:    "paste (" + feat.ParseMode + ")",
	}
	fmt.Print(report.RenderTerminal(diag, meta))
	return writeOutputs(diag, meta, *svgOut, *jsonOut)
}

func cmdCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	baseURL := fs.String("base-url", os.Getenv("OPENAI_BASE_URL"), "API Base URL")
	apiKey := fs.String("key", "", "API Key (默认自动读取 OPENAI_API_KEY / ANTHROPIC_API_KEY / GEMINI_API_KEY)")
	model := fs.String("model", "", "待测模型名称 (必填)")
	proto := fs.String("proto", "auto", "协议类型: auto | openai | anthropic | gemini")
	provider := fs.String("provider", "", "可选：OpenRouter 锁定原厂 Provider（逗号分隔，如 Anthropic,Google，自动禁用 fallback）")
	shell := fs.String("shell", "stealth", "探针外壳: stealth | json_fixture | config_audit | ts_mock | bare")
	rounds := fs.Int("rounds", 1, "采样轮数 (设为 >=5 可自动激活混池掺水率 BIC 分解)")
	canary := fs.Bool("canary", false, "开启明暗双探针反作弊核查 (公开模板 vs 业务伪装探针对比)")
	ladder := fs.String("ladder", "", "阶梯上下文长度压测，逗号分隔，例如 4k,32k,64k")
	bankPath := fs.String("bank", "", "可选自定义基准库路径")
	svgOut := fs.String("svg", "", "导出 SVG 体检卡路径")
	jsonOut := fs.String("json", "", "导出 JSON 诊断报告路径")
	timeoutSec := fs.Int("timeout", 120, "单次请求超时秒数")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*model) == "" {
		return fmt.Errorf("--model 不能为空")
	}

	resolvedProto := client.DetectProtocol(*proto, *baseURL, *model)
	key := resolveKey(*apiKey, resolvedProto)
	eng, err := loadEngine(*bankPath)
	if err != nil {
		return err
	}

	if *rounds < 1 {
		*rounds = 1
	}
	var feats []*extract.ExtractedFeatures
	var lastMetrics client.CallMetrics

	providerList := parseCSV(*provider)
	for r := 0; r < *rounds; r++ {
		p := probe.Generate(probe.ShellKind(*shell), "")
		fmt.Fprintf(os.Stderr, "[%d/%d] 发送探针 (shell=%s, seed=%s, proto=%s)...\n",
			r+1, *rounds, p.EffectiveKind, p.Seed, resolvedProto)
		res, err := client.Call(context.Background(), client.RequestConfig{
			Protocol:     resolvedProto,
			BaseURL:      *baseURL,
			APIKey:       key,
			Model:        *model,
			Prompt:       p.Prompt,
			ProviderOnly: providerList,
			EnableCache:  r > 0,
			Timeout:      time.Duration(*timeoutSec) * time.Second,
		})
		if err != nil {
			return fmt.Errorf("round %d request failed: %w", r+1, err)
		}
		lastMetrics = res.Metrics
		f, err := extract.Parse(res.Text, p.Seed)
		if err != nil {
			return fmt.Errorf("round %d parse failed: %w", r+1, err)
		}
		feats = append(feats, f)
	}

	var diag *scorer.Diagnosis
	if *canary {
		pBare := probe.Generate(probe.ShellBare, "")
		fmt.Fprintf(os.Stderr, "[Canary] 追加发送公开经典对照探针 (seed=%s) 检测网关正则特供...\n", pBare.Seed)
		resBare, err := client.Call(context.Background(), client.RequestConfig{
			Protocol:     resolvedProto,
			BaseURL:      *baseURL,
			APIKey:       key,
			Model:        *model,
			Prompt:       pBare.Prompt,
			ProviderOnly: providerList,
			Timeout:      time.Duration(*timeoutSec) * time.Second,
		})
		if err != nil {
			return fmt.Errorf("canary bare probe failed: %w", err)
		}
		fBare, err := extract.Parse(resBare.Text, pBare.Seed)
		if err != nil {
			return fmt.Errorf("canary bare parse failed: %w", err)
		}
		diag = eng.CompareCanary(fBare, feats[0])
	} else {
		diag = eng.EvaluateMulti(feats)
	}

	var ladderNotes []string
	if strings.TrimSpace(*ladder) != "" {
		steps := parseTokenLadder(*ladder)
		for _, tokTarget := range steps {
			pLad := probe.Generate(probe.ShellStealth, "")
			fmt.Fprintf(os.Stderr, "[Ladder %dk] 测试长上下文路由一致性 (~%d tokens)...\n", tokTarget/1024, tokTarget)
			resLad, err := client.Call(context.Background(), client.RequestConfig{
				Protocol:      resolvedProto,
				BaseURL:       *baseURL,
				APIKey:        key,
				Model:         *model,
				Prompt:        pLad.Prompt,
				ProviderOnly:  providerList,
				ContextTokens: tokTarget,
				Timeout:       time.Duration(*timeoutSec) * time.Second,
			})
			if err != nil {
				ladderNotes = append(ladderNotes, fmt.Sprintf("%dk 上下文失败: %v", tokTarget/1024, err))
				continue
			}
			fLad, err := extract.Parse(resLad.Text, pLad.Seed)
			if err != nil {
				ladderNotes = append(ladderNotes, fmt.Sprintf("%dk 上下文响应解析失败 (%v)", tokTarget/1024, err))
				continue
			}
			dLad := eng.Evaluate(fLad)
			note := fmt.Sprintf("%dk 上下文 -> Top1: %s (%.0f%%, C=%.2f, 出力=%.0f, TPS=%.1f)",
				tokTarget/1024, dLad.TopDisplayName, dLad.TopPosterior*100, dLad.Conformity, dLad.Effort.EffortIndex, resLad.Metrics.TPS)
			if dLad.TopModelID != diag.TopModelID {
				note += " 🚨 [疑似长上下文静默切流换模!]"
			}
			ladderNotes = append(ladderNotes, note)
		}
	}

	meta := report.Meta{
		ClaimedModel: *model,
		Endpoint:     *baseURL,
		Rounds:       *rounds,
		ShellMode:    *shell,
		Metrics:      &lastMetrics,
		LadderNotes:  ladderNotes,
	}
	fmt.Print(report.RenderTerminal(diag, meta))
	return writeOutputs(diag, meta, *svgOut, *jsonOut)
}

func cmdUI(args []string) error {
	fs := flag.NewFlagSet("ui", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8787", "本地监听地址")
	bankPath := fs.String("bank", "", "可选自定义基准库路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	eng, err := loadEngine(*bankPath)
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(web.IndexHTML)
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/api/probe", func(w http.ResponseWriter, r *http.Request) {
		kind := r.URL.Query().Get("kind")
		if kind == "" {
			kind = "stealth"
		}
		p := probe.Generate(probe.ShellKind(kind), "")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(p)
	})
	mux.HandleFunc("/api/evaluate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var req struct {
			Raw          string `json:"raw"`
			Seed         string `json:"seed"`
			ClaimedModel string `json:"claimed_model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		feat, err := extract.Parse(req.Raw, req.Seed)
		if err != nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		diag := eng.Evaluate(feat)
		svg := report.RenderSVG(diag, report.Meta{
			ClaimedModel: req.ClaimedModel,
			Rounds:       1,
			ShellMode:    "ui-paste",
		})
		_ = json.NewEncoder(w).Encode(map[string]any{
			"diagnosis": diag,
			"features":  feat,
			"svg":       svg,
		})
	})
	mux.HandleFunc("/api/check", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var req struct {
			BaseURL string `json:"base_url"`
			APIKey  string `json:"api_key"`
			Model   string `json:"model"`
			Proto   string `json:"proto"`
			Shell   string `json:"shell"`
			Canary  bool   `json:"canary"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		if strings.TrimSpace(req.Model) == "" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "请填写模型名称 (Model)"})
			return
		}
		proto := client.DetectProtocol(req.Proto, req.BaseURL, req.Model)
		key := resolveKey(req.APIKey, proto)
		shell := req.Shell
		if shell == "" {
			shell = "stealth"
		}
		p := probe.Generate(probe.ShellKind(shell), "")
		res, err := client.Call(r.Context(), client.RequestConfig{
			Protocol: proto,
			BaseURL:  req.BaseURL,
			APIKey:   key,
			Model:    req.Model,
			Prompt:   p.Prompt,
			Timeout:  120 * time.Second,
		})
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		feat, err := extract.Parse(res.Text, p.Seed)
		if err != nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "模型已返回内容，但解析探针槽位失败: " + err.Error()})
			return
		}
		var diag *scorer.Diagnosis
		if req.Canary {
			pBare := probe.Generate(probe.ShellBare, "")
			if resBare, errB := client.Call(r.Context(), client.RequestConfig{
				Protocol: proto, BaseURL: req.BaseURL, APIKey: key, Model: req.Model, Prompt: pBare.Prompt, Timeout: 120 * time.Second,
			}); errB == nil {
				if fBare, errP := extract.Parse(resBare.Text, pBare.Seed); errP == nil {
					diag = eng.CompareCanary(fBare, feat)
				}
			}
		}
		if diag == nil {
			diag = eng.Evaluate(feat)
		}
		meta := report.Meta{
			ClaimedModel: req.Model,
			Endpoint:     req.BaseURL,
			Rounds:       1,
			ShellMode:    string(p.EffectiveKind),
			Metrics:      &res.Metrics,
		}
		svg := report.RenderSVG(diag, meta)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"diagnosis": diag,
			"features":  feat,
			"metrics":   res.Metrics,
			"raw_reply": res.Text,
			"svg":       svg,
		})
	})

	fmt.Printf("LLMRay 本地工作台已启动: http://%s\n(纯本机运行，零数据外传，按 Ctrl+C 退出)\n", *addr)
	return http.ListenAndServe(*addr, mux)
}

func cmdCollect(args []string) error {
	fs := flag.NewFlagSet("collect", flag.ContinueOnError)
	baseURL := fs.String("base-url", "", "官方 API Base URL（也支持 OpenRouter 等聚合端点）")
	apiKey := fs.String("key", "", "API Key")
	model := fs.String("model", "", "调用接口的模型 ID (必填，例如 anthropic/claude-opus-5.6)")
	recordID := fs.String("id", "", "可选：写入基准库的规范 model_id（默认同 --model；用于覆盖默认库占位 ID 如 claude-opus-4-6）")
	displayName := fs.String("name", "", "模型展示名称")
	family := fs.String("family", "unknown", "模型家族标识 (如 claude/gemini/openai/deepseek)")
	tier := fs.String("tier", "frontier-reasoning", "模型档位 (frontier-reasoning | balanced-pro | fast-lite | open-weights)")
	proto := fs.String("proto", "auto", "协议: auto | openai | anthropic | gemini")
	provider := fs.String("provider", "", "可选：OpenRouter 锁定原厂 Provider（逗号分隔，如 Anthropic，自动禁用 fallback）")
	dateTag := fs.String("date", "", "可选：快照日期标签 (默认当天 YYYY-MM-DD)")
	source := fs.String("source", "official-api", "样本来源标记")
	runs := fs.Int("runs", 30, "采集轮数 (建议 >=30 以拟合稳定的保形包络)")
	outPath := fs.String("out", "", "输出 .jsonl 文件路径 (必填)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *model == "" || *outPath == "" {
		return fmt.Errorf("--model 和 --out 均为必填")
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(*outPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}

	resolvedProto := client.DetectProtocol(*proto, *baseURL, *model)
	key := resolveKey(*apiKey, resolvedProto)
	providerList := parseCSV(*provider)
	capturedAt := strings.TrimSpace(*dateTag)
	if capturedAt == "" {
		capturedAt = time.Now().Format("2006-01-02")
	}
	enc := json.NewEncoder(f)

	okCount := 0
	for i := 0; i < *runs; i++ {
		p := probe.Generate(probe.ShellStealth, "")
		fmt.Fprintf(os.Stderr, "[collect %d/%d] %s (seed=%s)...\n", i+1, *runs, *model, p.Seed)
		res, err := client.Call(context.Background(), client.RequestConfig{
			Protocol:     resolvedProto,
			BaseURL:      *baseURL,
			APIKey:       key,
			Model:        *model,
			Prompt:       p.Prompt,
			ProviderOnly: providerList,
			Timeout:      120 * time.Second,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "  skip run %d: %v\n", i+1, err)
			continue
		}
		feat, err := extract.Parse(res.Text, p.Seed)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  skip parse %d: %v\n", i+1, err)
			continue
		}
		thinkRatio := 0.0
		if res.Metrics.ReportedOutputToks > 0 && res.Metrics.ReasoningToks > 0 {
			thinkRatio = float64(res.Metrics.ReasoningToks) / float64(res.Metrics.ReportedOutputToks)
		}
		targetID := strings.TrimSpace(*recordID)
		if targetID == "" {
			targetID = *model
		}
		rec := bank.RawSampleRecord{
			ModelID:          targetID,
			DisplayName:      *displayName,
			Family:           *family,
			Tier:             *tier,
			CapturedAt:       capturedAt,
			Source:           *source,
			UpstreamProvider: res.Metrics.UpstreamProvider,
			UpstreamModel:    firstNonEmptyStr(res.Metrics.UpstreamModel, *model),
			ShellKind:        string(p.EffectiveKind),
			TTFTMs:           res.Metrics.TTFTMs,
			TPS:              res.Metrics.TPS,
			ThinkRatio:       thinkRatio,
			Features:         *feat,
		}
		if err := enc.Encode(rec); err != nil {
			f.Close()
			return err
		}
		okCount++
	}
	f.Close()
	fmt.Printf("采集完成: 成功写入 %d/%d 条样本至 %s\n", okCount, *runs, *outPath)

	// Automatically audit collected file for hidden A/B rollout bimodality
	if recs, err := readJSONLFile(*outPath); err == nil && len(recs) >= 8 {
		pr := bank.AnalyzeBatchPurity(recs)
		printPurityReport(pr)
	}
	return nil
}

func cmdRecord(args []string) error {
	fs := flag.NewFlagSet("record", flag.ContinueOnError)
	inFile := fs.String("in", "", "模型回复文件路径 (留空则从标准输入 stdin 读取)")
	seed := fs.String("seed", "", "备用种子 (若 JSON 内已含 probe_seed 会自动识别)")
	model := fs.String("model", "", "模型 ID (必填，例如 gemini-4-neon)")
	displayName := fs.String("name", "", "模型展示名称 (例如 Gemini 4 Neon)")
	family := fs.String("family", "unknown", "模型家族标识 (如 gemini/claude/openai)")
	tier := fs.String("tier", "frontier-reasoning", "模型档位 (frontier-reasoning | balanced-pro | fast-lite | open-weights)")
	dateTag := fs.String("date", "", "可选：快照日期标签 (默认当天 YYYY-MM-DD)")
	source := fs.String("source", "manual-session", "样本来源标记 (如 antigravity-session / official-web)")
	outPath := fs.String("out", "", "追加写入的 .jsonl 文件路径 (必填)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*model) == "" || strings.TrimSpace(*outPath) == "" {
		return fmt.Errorf("--model 和 --out 均为必填")
	}

	var rawBytes []byte
	var err error
	if *inFile != "" {
		rawBytes, err = os.ReadFile(*inFile)
	} else {
		rawBytes, err = io.ReadAll(os.Stdin)
	}
	if err != nil {
		return err
	}

	feat, err := extract.Parse(string(rawBytes), *seed)
	if err != nil {
		return fmt.Errorf("解析回复失败: %w", err)
	}

	capturedAt := strings.TrimSpace(*dateTag)
	if capturedAt == "" {
		capturedAt = time.Now().Format("2006-01-02")
	}
	shellKind := detectShellFromRaw(string(rawBytes))
	rec := bank.RawSampleRecord{
		ModelID:     strings.TrimSpace(*model),
		DisplayName: strings.TrimSpace(*displayName),
		Family:      strings.TrimSpace(*family),
		Tier:        strings.TrimSpace(*tier),
		CapturedAt:  capturedAt,
		Source:      strings.TrimSpace(*source),
		ShellKind:   shellKind,
		Features:    *feat,
	}

	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(*outPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(rec); err != nil {
		f.Close()
		return err
	}
	f.Close()

	recs, _ := readJSONLFile(*outPath)
	fmt.Printf("✔ 已追加 1 条样本至 %s (有效槽位 %d/24, 推理得分 %.0f/100, 当前累计 %d 条)\n",
		*outPath, feat.Numeric.ValidCount, feat.Effort.TrapScore, len(recs))
	if len(recs) >= 8 {
		pr := bank.AnalyzeBatchPurity(recs)
		printPurityReport(pr)
	}
	return nil
}

func cmdCalibrate(args []string) error {
	fs := flag.NewFlagSet("calibrate", flag.ContinueOnError)
	inPath := fs.String("in", "", "输入 .jsonl 文件或包含 .jsonl 的目录 (必填)")
	outPath := fs.String("out", "data/bank.v1.json.gz", "输出基准库文件路径 (.json 或 .json.gz)")
	keepSnapshots := fs.Bool("keep-snapshots", true, "按 captured_at 日期分期保留多个历史快照（用于追踪官方静默升级）")
	mergeDefault := fs.Bool("merge-default", false, "合并进内置默认基准库（仅覆盖实采模型，保留未采模型作为参考）")
	baseBankPath := fs.String("base-bank", "", "可选：增量合并进指定已有基准库 (.json / .json.gz)")
	checkPurity := fs.Bool("check-purity", true, "对每个采集批次自动执行灰度双峰纯度检测")
	splitDir := fs.String("split-dir", "", "可选：若检测到灰度混杂批次，将拆出的两簇样本导出到该目录以便人工审查")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *inPath == "" {
		return fmt.Errorf("--in 不能为空")
	}

	records, err := loadJSONLPath(*inPath)
	if err != nil {
		return err
	}

	var mergeBase *bank.ReferenceBank
	if *baseBankPath != "" {
		mergeBase, err = bank.LoadFromFile(*baseBankPath)
		if err != nil {
			return fmt.Errorf("load --base-bank: %w", err)
		}
	} else if *mergeDefault {
		mergeBase = bank.DefaultBank()
	}

	summary, err := bank.CalibrateFromSamplesWithOptions(records, bank.CalibrateOptions{
		GroupByDate: *keepSnapshots,
		MergeWith:   mergeBase,
		CheckPurity: *checkPurity,
	})
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	if err := summary.Bank.SaveToFile(*outPath); err != nil {
		return err
	}
	fmt.Printf("标定成功: 共聚合 %d 条样本、更新 %d 个模型 (%d 个快照)，自动校准温度 τ=%.2f，当前库共 %d 个模型 -> %s\n",
		summary.TotalRecords, summary.ModelsUpdated, summary.SnapshotsBuilt, summary.Bank.Temperature, len(summary.Bank.Models), *outPath)

	for _, pr := range summary.PurityReports {
		printPurityReport(pr)
		if pr.MixedDetected && strings.TrimSpace(*splitDir) != "" {
			if err := exportSplitClusters(records, pr, *splitDir); err != nil {
				fmt.Fprintf(os.Stderr, "  导出拆簇失败 (%s): %v\n", pr.ModelID, err)
			}
		}
	}
	for _, dr := range summary.SnapshotDrifts {
		printDriftReport(dr)
	}
	return nil
}

func cmdDiff(args []string) error {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	purityFile := fs.String("purity", "", "对单个 .jsonl 采集批次做内部灰度分流/双峰纯度检测")
	splitDir := fs.String("split-dir", "", "配合 --purity 使用：若检测到混杂双簇，导出拆簇后的 .jsonl 到该目录")
	baseFile := fs.String("base", "", "基线期 .jsonl 样本路径 (例如上周采集的 neon.jsonl)")
	targetFile := fs.String("target", "", "目标期 .jsonl 样本路径 (例如本周采集的 neon.jsonl)")
	bankPath := fs.String("bank", "", "对比已有基准库内某模型的历史多期快照 (.json / .json.gz)")
	modelFilter := fs.String("model", "", "配合 --bank 使用：指定要检查漂移时间线的 model_id（留空检查所有多快照模型）")
	jsonOut := fs.String("json", "", "可选：导出分析报告 JSON 路径")
	if err := fs.Parse(args); err != nil {
		return err
	}

	// Mode 1: Single-batch A/B rollout purity check
	if strings.TrimSpace(*purityFile) != "" {
		recs, err := loadJSONLPath(*purityFile)
		if err != nil {
			return err
		}
		pr := bank.AnalyzeBatchPurity(recs)
		printPurityReport(pr)
		if pr.MixedDetected && strings.TrimSpace(*splitDir) != "" {
			if err := exportSplitClusters(recs, pr, *splitDir); err != nil {
				return err
			}
		}
		return writeJSONReport(*jsonOut, pr)
	}

	// Mode 2: Two-batch JSONL comparison (exact permutation test)
	if strings.TrimSpace(*baseFile) != "" || strings.TrimSpace(*targetFile) != "" {
		if strings.TrimSpace(*baseFile) == "" || strings.TrimSpace(*targetFile) == "" {
			return fmt.Errorf("跨期样本对比需同时指定 --base 和 --target")
		}
		baseRecs, err := loadJSONLPath(*baseFile)
		if err != nil {
			return err
		}
		targetRecs, err := loadJSONLPath(*targetFile)
		if err != nil {
			return err
		}
		dr := bank.CompareRecordBatches(filepath.Base(*baseFile), baseRecs, filepath.Base(*targetFile), targetRecs)
		printDriftReport(dr)
		return writeJSONReport(*jsonOut, dr)
	}

	// Mode 3: Bank internal snapshot timeline comparison
	if strings.TrimSpace(*bankPath) != "" {
		rb, err := bank.LoadFromFile(*bankPath)
		if err != nil {
			return err
		}
		var reports []bank.DriftReport
		for _, m := range rb.Models {
			if *modelFilter != "" && m.ModelID != *modelFilter {
				continue
			}
			if len(m.Snapshots) < 2 {
				if *modelFilter != "" {
					fmt.Printf("模型 [%s] 当前仅有 %d 个快照，至少需要 2 个不同时间快照才能做跨期漂移对比。\n", m.ModelID, len(m.Snapshots))
				}
				continue
			}
			for i := 1; i < len(m.Snapshots); i++ {
				prev := m.Snapshots[i-1]
				curr := m.Snapshots[i]
				dr := bank.CompareSnapshots(
					fmt.Sprintf("%s@%s", m.ModelID, prev.CapturedAt), &prev,
					fmt.Sprintf("%s@%s", m.ModelID, curr.CapturedAt), &curr,
				)
				printDriftReport(dr)
				reports = append(reports, dr)
			}
		}
		if len(reports) == 0 && *modelFilter == "" {
			fmt.Println("基准库内暂无包含多个历史快照的模型；请使用 `llmray calibrate --keep-snapshots` 累积多期采样。")
		}
		return writeJSONReport(*jsonOut, reports)
	}

	return fmt.Errorf("请指定以下任一模式：\n  1) llmray diff --purity <samples.jsonl> [--split-dir <dir>]\n  2) llmray diff --base <old.jsonl> --target <new.jsonl>\n  3) llmray diff --bank <bank.json.gz> [--model <model_id>]")
}

func loadJSONLPath(inPath string) ([]bank.RawSampleRecord, error) {
	info, err := os.Stat(inPath)
	if err != nil {
		return nil, err
	}
	var files []string
	if info.IsDir() {
		entries, err := os.ReadDir(inPath)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
				files = append(files, filepath.Join(inPath, e.Name()))
			}
		}
	} else {
		files = []string{inPath}
	}
	var records []bank.RawSampleRecord
	for _, fp := range files {
		recs, err := readJSONLFile(fp)
		if err != nil {
			return nil, err
		}
		records = append(records, recs...)
	}
	return records, nil
}

func readJSONLFile(fp string) ([]bank.RawSampleRecord, error) {
	fl, err := os.Open(fp)
	if err != nil {
		return nil, err
	}
	defer fl.Close()
	var records []bank.RawSampleRecord
	sc := bufio.NewScanner(fl)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r bank.RawSampleRecord
		if err := json.Unmarshal([]byte(line), &r); err == nil {
			records = append(records, r)
		}
	}
	return records, sc.Err()
}

func printPurityReport(pr bank.PurityReport) {
	fmt.Println(pr.Summary)
	if pr.MixedDetected && len(pr.TopDivergent) > 0 {
		fmt.Println("  两簇最显著分歧特征：")
		for _, s := range pr.TopDivergent {
			fmt.Printf("    - %-18s | 簇A: %-22s vs 簇B: %-22s (JSD=%.3f)\n", s.Feature, s.GroupA, s.GroupB, s.Score)
		}
	}
}

func printDriftReport(dr bank.DriftReport) {
	fmt.Println(dr.Summary)
	if len(dr.TopShifts) > 0 && dr.Status != "STABLE" {
		fmt.Println("  变化最显著的行为特征：")
		for _, s := range dr.TopShifts {
			fmt.Printf("    - %-18s | 基线: %-22s → 新版: %-22s (Δ=%.3f)\n", s.Feature, s.GroupA, s.GroupB, s.Score)
		}
	}
}

func exportSplitClusters(allRecords []bank.RawSampleRecord, pr bank.PurityReport, splitDir string) error {
	// Filter to the batch corresponding to pr.ModelID (which may carry "@YYYY-MM-DD")
	baseID, dateFilter, hasDate := strings.Cut(pr.ModelID, "@")
	var batch []bank.RawSampleRecord
	for _, r := range allRecords {
		if r.ModelID != baseID {
			continue
		}
		if hasDate && r.CapturedAt != dateFilter {
			continue
		}
		batch = append(batch, r)
	}
	if len(batch) != pr.SampleCount {
		batch = allRecords
	}
	if err := os.MkdirAll(splitDir, 0o755); err != nil {
		return err
	}
	safeName := strings.NewReplacer("/", "_", "@", "_", " ", "_").Replace(pr.ModelID)
	pathA := filepath.Join(splitDir, safeName+"__clusterA.jsonl")
	pathB := filepath.Join(splitDir, safeName+"__clusterB.jsonl")
	if err := writeSubsetJSONL(pathA, batch, pr.ClusterAIndices); err != nil {
		return err
	}
	if err := writeSubsetJSONL(pathB, batch, pr.ClusterBIndices); err != nil {
		return err
	}
	fmt.Printf("  ✔ 已拆分疑似灰度两簇样本:\n    - 簇A (%d条): %s\n    - 簇B (%d条): %s\n",
		len(pr.ClusterAIndices), pathA, len(pr.ClusterBIndices), pathB)
	return nil
}

func writeSubsetJSONL(path string, batch []bank.RawSampleRecord, indices []int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, idx := range indices {
		if idx >= 0 && idx < len(batch) {
			if err := enc.Encode(batch[idx]); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeJSONReport(path string, v any) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "✔ 已导出 JSON 报告: %s\n", path)
	return nil
}

func parseCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func detectShellFromRaw(raw string) string {
	switch {
	case strings.Contains(raw, `"dataset"`):
		return string(probe.ShellTSMock)
	case strings.Contains(raw, `"records"`):
		return string(probe.ShellConfigAudit)
	case strings.Contains(raw, `"entries"`):
		return string(probe.ShellJSONFixture)
	case strings.Contains(raw, `"items"`):
		return string(probe.ShellBare)
	default:
		return "stealth"
	}
}

const defaultRemoteBankURL = "https://raw.githubusercontent.com/thinkes/llmray/main/data/bank.v1.json.gz"

func cmdUpdateBank(args []string) error {
	fs := flag.NewFlagSet("update-bank", flag.ContinueOnError)
	url := fs.String("url", defaultRemoteBankURL, "远程基准库下载地址 (.json 或 .json.gz)")
	outPath := fs.String("out", "", "保存路径（默认写入 ~/.llmray/bank.v1.json.gz，CLI 与 MCP 自动优先加载）")
	timeoutSec := fs.Int("timeout", 30, "下载超时秒数")
	if err := fs.Parse(args); err != nil {
		return err
	}

	dest := strings.TrimSpace(*outPath)
	if dest == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("无法获取用户主目录: %w", err)
		}
		dest = filepath.Join(home, ".llmray", "bank.v1.json.gz")
	}

	fmt.Fprintf(os.Stderr, "正在拉取最新基准库: %s ...\n", *url)
	hc := &http.Client{Timeout: time.Duration(*timeoutSec) * time.Second}
	resp, err := hc.Get(*url)
	if err != nil {
		return fmt.Errorf("下载失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("远程返回 HTTP %d", resp.StatusCode)
	}
	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024))
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}

	// Validate integrity before touching disk
	rb, err := bank.LoadFromBytes(rawBytes)
	if err != nil {
		return fmt.Errorf("基准库校验失败（已取消覆盖）: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmpPath := dest + ".tmp"
	if err := os.WriteFile(tmpPath, rawBytes, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	calibrated := 0
	for _, m := range rb.Models {
		if s := m.Latest(); s != nil && s.Source != "bootstrap-calibrated" {
			calibrated++
		}
	}
	fmt.Printf("✔ 基准库已更新至 %s (共 %d 个模型，其中 %d 款实测标定，%.1f KB)\n",
		dest, len(rb.Models), calibrated, float64(len(rawBytes))/1024.0)
	fmt.Println("  CLI 与 MCP 插件下次启动将自动优先加载此最新库（无需重新下载二进制）。")
	return nil
}

func writeOutputs(diag *scorer.Diagnosis, meta report.Meta, svgOut, jsonOut string) error {
	if svgOut != "" {
		svg := report.RenderSVG(diag, meta)
		if err := os.WriteFile(svgOut, []byte(svg), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "✔ 已导出 SVG 体检卡: %s\n", svgOut)
	}
	if jsonOut != "" {
		b, err := json.MarshalIndent(diag, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(jsonOut, b, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "✔ 已导出诊断 JSON: %s\n", jsonOut)
	}
	return nil
}

func resolveKey(explicit string, proto client.Protocol) string {
	if explicit != "" {
		return explicit
	}
	switch proto {
	case client.ProtocolAnthropic:
		if k := os.Getenv("ANTHROPIC_API_KEY"); k != "" {
			return k
		}
	case client.ProtocolGemini:
		if k := os.Getenv("GEMINI_API_KEY"); k != "" {
			return k
		}
	}
	if k := os.Getenv("OPENAI_API_KEY"); k != "" {
		return k
	}
	return os.Getenv("LLMRAY_API_KEY")
}

func parseTokenLadder(spec string) []int {
	var out []int
	for _, part := range strings.Split(spec, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p == "" {
			continue
		}
		mult := 1
		if strings.HasSuffix(p, "k") {
			mult = 1024
			p = strings.TrimSuffix(p, "k")
		}
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			out = append(out, n*mult)
		}
	}
	return out
}
