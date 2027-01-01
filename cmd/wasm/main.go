//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/thinkes/llmray/pkg/bank"
	"github.com/thinkes/llmray/pkg/extract"
	"github.com/thinkes/llmray/pkg/probe"
	"github.com/thinkes/llmray/pkg/report"
	"github.com/thinkes/llmray/pkg/scorer"
)

func main() {
	engine := scorer.NewEngine(bank.DefaultBank())

	js.Global().Set("llmrayLoadBankBytes", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			b, _ := json.Marshal(map[string]any{"error": "missing bank bytes"})
			return string(b)
		}
		jsArr := args[0]
		buf := make([]byte, jsArr.Get("byteLength").Int())
		js.CopyBytesToGo(buf, jsArr)
		rb, err := bank.LoadFromBytes(buf)
		if err != nil {
			b, _ := json.Marshal(map[string]any{"error": err.Error()})
			return string(b)
		}
		engine = scorer.NewEngine(rb)
		calibrated := 0
		for _, m := range rb.Models {
			if s := m.Latest(); s != nil && s.Source != "bootstrap-calibrated" {
				calibrated++
			}
		}
		b, _ := json.Marshal(map[string]any{
			"ok":                true,
			"total_models":      len(rb.Models),
			"calibrated_models": calibrated,
		})
		return string(b)
	}))

	js.Global().Set("llmrayGenerateProbe", js.FuncOf(func(_ js.Value, args []js.Value) any {
		kind := "stealth"
		seed := ""
		if len(args) > 0 {
			kind = args[0].String()
		}
		if len(args) > 1 {
			seed = args[1].String()
		}
		p := probe.Generate(probe.ShellKind(kind), seed)
		b, _ := json.Marshal(p)
		return string(b)
	}))

	js.Global().Set("llmrayEvaluatePaste", js.FuncOf(func(_ js.Value, args []js.Value) any {
		raw := ""
		seed := ""
		claimed := ""
		if len(args) > 0 {
			raw = args[0].String()
		}
		if len(args) > 1 {
			seed = args[1].String()
		}
		if len(args) > 2 {
			claimed = args[2].String()
		}
		feat, err := extract.Parse(raw, seed)
		if err != nil {
			b, _ := json.Marshal(map[string]any{"error": err.Error()})
			return string(b)
		}
		diag := engine.Evaluate(feat)
		svg := report.RenderSVG(diag, report.Meta{
			ClaimedModel: claimed,
			Rounds:       1,
			ShellMode:    "paste-wasm",
		})
		b, _ := json.Marshal(map[string]any{
			"diagnosis": diag,
			"features":  feat,
			"svg":       svg,
		})
		return string(b)
	}))

	select {}
}
