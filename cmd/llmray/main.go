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
	case "calibrate":
		err = cmdCalibrate(args)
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
  collect    批量采集官方直连基准样本 (.jsonl)，用于众包入库或每周漂移监控
  calibrate  从采集的 .jsonl 样本拟合并导出带保形包络的基准库 (.json / .json.gz)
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
	if bankPath == "" {
		return scorer.NewEngine(bank.DefaultBank()), nil
	}
	rb, err := bank.LoadFromFile(bankPath)
	if err != nil {
		return nil, fmt.Errorf("load bank %s: %w", bankPath, err)
	}
	return scorer.NewEngine(rb), nil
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

	for r := 0; r < *rounds; r++ {
		p := probe.Generate(probe.ShellKind(*shell), "")
		fmt.Fprintf(os.Stderr, "[%d/%d] 发送探针 (shell=%s, seed=%s, proto=%s)...\n",
			r+1, *rounds, p.EffectiveKind, p.Seed, resolvedProto)
		res, err := client.Call(context.Background(), client.RequestConfig{
			Protocol:    resolvedProto,
			BaseURL:     *baseURL,
			APIKey:      key,
			Model:       *model,
			Prompt:      p.Prompt,
			EnableCache: r > 0,
			Timeout:     time.Duration(*timeoutSec) * time.Second,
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
			Protocol: resolvedProto,
			BaseURL:  *baseURL,
			APIKey:   key,
			Model:    *model,
			Prompt:   pBare.Prompt,
			Timeout:  time.Duration(*timeoutSec) * time.Second,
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
	baseURL := fs.String("base-url", "", "官方 API Base URL")
	apiKey := fs.String("key", "", "API Key")
	model := fs.String("model", "", "官方模型 ID (必填)")
	displayName := fs.String("name", "", "模型展示名称")
	family := fs.String("family", "unknown", "模型家族标识 (如 claude/gemini/openai/deepseek)")
	tier := fs.String("tier", "frontier-reasoning", "模型档位 (frontier-reasoning | balanced-pro | fast-lite | open-weights)")
	proto := fs.String("proto", "auto", "协议: auto | openai | anthropic | gemini")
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
	defer f.Close()

	resolvedProto := client.DetectProtocol(*proto, *baseURL, *model)
	key := resolveKey(*apiKey, resolvedProto)
	today := time.Now().Format("2006-01-02")
	enc := json.NewEncoder(f)

	okCount := 0
	for i := 0; i < *runs; i++ {
		p := probe.Generate(probe.ShellStealth, "")
		fmt.Fprintf(os.Stderr, "[collect %d/%d] %s (seed=%s)...\n", i+1, *runs, *model, p.Seed)
		res, err := client.Call(context.Background(), client.RequestConfig{
			Protocol: resolvedProto,
			BaseURL:  *baseURL,
			APIKey:   key,
			Model:    *model,
			Prompt:   p.Prompt,
			Timeout:  120 * time.Second,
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
		rec := bank.RawSampleRecord{
			ModelID:     *model,
			DisplayName: *displayName,
			Family:      *family,
			Tier:        *tier,
			CapturedAt:  today,
			Source:      "official-api",
			ShellKind:   string(p.EffectiveKind),
			TTFTMs:      res.Metrics.TTFTMs,
			TPS:         res.Metrics.TPS,
			ThinkRatio:  thinkRatio,
			Features:    *feat,
		}
		if err := enc.Encode(rec); err != nil {
			return err
		}
		okCount++
	}
	fmt.Printf("采集完成: 成功写入 %d/%d 条样本至 %s\n", okCount, *runs, *outPath)
	return nil
}

func cmdCalibrate(args []string) error {
	fs := flag.NewFlagSet("calibrate", flag.ContinueOnError)
	inPath := fs.String("in", "", "输入 .jsonl 文件或包含 .jsonl 的目录 (必填)")
	outPath := fs.String("out", "data/bank.v1.json.gz", "输出基准库文件路径 (.json 或 .json.gz)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *inPath == "" {
		return fmt.Errorf("--in 不能为空")
	}

	var files []string
	info, err := os.Stat(*inPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		entries, err := os.ReadDir(*inPath)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
				files = append(files, filepath.Join(*inPath, e.Name()))
			}
		}
	} else {
		files = []string{*inPath}
	}

	var records []bank.RawSampleRecord
	for _, fp := range files {
		fl, err := os.Open(fp)
		if err != nil {
			return err
		}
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
		fl.Close()
	}

	rb, err := bank.CalibrateFromSamples(records)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	if err := rb.SaveToFile(*outPath); err != nil {
		return err
	}
	fmt.Printf("标定成功: 共聚合 %d 条样本、%d 个模型，已输出至 %s\n", len(records), len(rb.Models), *outPath)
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
