package report

import (
	"fmt"
	"html"
	"math"
	"strings"
	"time"

	"github.com/thinkes/llmray/pkg/client"
	"github.com/thinkes/llmray/pkg/scorer"
)

// Meta carries optional contextual telemetry for report cards.
type Meta struct {
	ClaimedModel string              `json:"claimed_model,omitempty"`
	Endpoint     string              `json:"endpoint,omitempty"`
	Rounds       int                 `json:"rounds"`
	ShellMode    string              `json:"shell_mode"`
	Metrics      *client.CallMetrics `json:"metrics,omitempty"`
	LadderNotes  []string            `json:"ladder_notes,omitempty"`
}

// RenderTerminal prints a clean, high-signal CLI summary card.
func RenderTerminal(d *scorer.Diagnosis, m Meta) string {
	var sb strings.Builder
	badge := "✅"
	switch d.Verdict {
	case scorer.VerdictDegradedEffort:
		badge = "⚠️"
	case scorer.VerdictSpoofOrMixture:
		badge = "🚨"
	case scorer.VerdictOutOfBankDrift:
		badge = "🆕"
	}

	sb.WriteString("╭──────────────────────────────────────────────────────────────────────────╮\n")
	fmt.Fprintf(&sb, "│  LLMRAY 实况听诊报告   %s %-46s │\n", badge, truncateRunes(d.VerdictTitle, 44))
	sb.WriteString("╰──────────────────────────────────────────────────────────────────────────╯\n")
	if m.ClaimedModel != "" || m.Endpoint != "" {
		fmt.Fprintf(&sb, "  声称模型: %-24s  探测模式: %s (%d 轮)\n",
			nonEmpty(m.ClaimedModel, "(手贴未声明)"), nonEmpty(m.ShellMode, "stealth"), maxInt(m.Rounds, 1))
	}
	fmt.Fprintf(&sb, "  核心结论: %s\n\n", d.Headline)

	fmt.Fprintf(&sb, "  [维度 X · 身份后验 Top-5]            (保形一致度 C=%.3f | 漂移 %.2fσ)\n", d.Conformity, d.DriftZScore)
	limit := 5
	if len(d.Candidates) < limit {
		limit = len(d.Candidates)
	}
	for i := 0; i < limit; i++ {
		c := d.Candidates[i]
		pct := c.Posterior * 100.0
		barLen := int(math.Round(pct / 4.0))
		if barLen < 0 {
			barLen = 0
		}
		if barLen > 25 {
			barLen = 25
		}
		bar := strings.Repeat("█", barLen) + strings.Repeat("░", 25-barLen)
		fmt.Fprintf(&sb, "   %d. %-24s [%s] %5.1f%%  (C=%.2f)\n",
			i+1, truncateRunes(c.DisplayName, 24), bar, pct, c.ConformityPValue)
	}

	sb.WriteString("\n  [维度 Y · 推理出力与能力完整性]\n")
	fmt.Fprintf(&sb, "   出力指数: %.0f / 100 (模型基线 %.0f) -> %s\n",
		d.Effort.EffortIndex, d.Effort.ExpectedBaseline, d.Effort.Summary)

	if d.Canary != nil && d.Canary.Checked {
		sb.WriteString("\n  [明暗双探针反作弊核查]\n")
		fmt.Fprintf(&sb, "   %s\n", d.Canary.Summary)
	}
	if d.Mixture != nil && d.Mixture.Detected {
		sb.WriteString("\n  [多轮混池掺水分解]\n")
		fmt.Fprintf(&sb, "   %s\n", d.Mixture.Summary)
	}
	if m.Metrics != nil {
		sb.WriteString("\n  [协议遥测与账单对账]\n")
		fmt.Fprintf(&sb, "   TTFT: %d ms | TPS: %.1f tok/s | 本地估算输入: %d vs 账单输入: %d (偏差 %+.1f%%) | Cache命中: %d\n",
			m.Metrics.TTFTMs, m.Metrics.TPS, m.Metrics.LocalEstPromptToks,
			m.Metrics.ReportedPromptToks, m.Metrics.TokenInflationPct, m.Metrics.CacheReadToks)
		if math.Abs(m.Metrics.TokenInflationPct) > 18.0 {
			fmt.Fprintf(&sb, "   🚨 账单告警: 接口返回 prompt_tokens 与本地分词估算偏差高达 %+.1f%%，疑似倍率暗改或隐式注入！\n",
				m.Metrics.TokenInflationPct)
		}
	}
	if len(m.LadderNotes) > 0 {
		sb.WriteString("\n  [阶梯长上下文压测 (Context Ladder)]\n")
		for _, ln := range m.LadderNotes {
			fmt.Fprintf(&sb, "   • %s\n", ln)
		}
	}
	for _, n := range d.Notes {
		fmt.Fprintf(&sb, "\n  ℹ %s\n", n)
	}
	return sb.String()
}

// RenderSVG produces a crisp, self-contained dark-mode diagnostic SVG card ready for sharing on forums / GitHub / chat.
func RenderSVG(d *scorer.Diagnosis, m Meta) string {
	accent := "#34d399" // Emerald verified
	badgeBg := "#064e3b"
	badgeText := "特征吻合 · 状态正常"
	switch d.Verdict {
	case scorer.VerdictDegradedEffort:
		accent = "#fbbf24"
		badgeBg = "#78350f"
		badgeText = "像真身但疑似变笨"
	case scorer.VerdictSpoofOrMixture:
		accent = "#f87171"
		badgeBg = "#7f1d1d"
		badgeText = "异常 · 疑似偷换或作弊"
	case scorer.VerdictOutOfBankDrift:
		accent = "#60a5fa"
		badgeBg = "#1e3a8a"
		badgeText = "疑新模型或刚被更新"
	}

	var rows strings.Builder
	limit := 5
	if len(d.Candidates) < limit {
		limit = len(d.Candidates)
	}
	for i := 0; i < limit; i++ {
		c := d.Candidates[i]
		y := 268 + i*34
		barW := int(math.Round(c.Posterior * 280.0))
		if barW < 3 && c.Posterior > 0.004 {
			barW = 3
		}
		fill := "#475569"
		nameColor := "#cbd5e1"
		if i == 0 {
			fill = accent
			nameColor = accent
		}
		fmt.Fprintf(&rows,
			`<text x="36" y="%d" fill="%s" font-size="13.5" font-weight="600">%s</text>`+
				`<rect x="260" y="%d" width="280" height="9" rx="4.5" fill="#1e293b"/>`+
				`<rect x="260" y="%d" width="%d" height="9" rx="4.5" fill="%s"/>`+
				`<text x="604" y="%d" fill="#e2e8f0" font-size="13" text-anchor="end">%.0f%%</text>`,
			y, nameColor, html.EscapeString(c.DisplayName),
			y-10, y-10, barW, fill,
			y, c.Posterior*100.0,
		)
	}

	claimedStr := "本机本地分析 · 零数据上传"
	if m.ClaimedModel != "" {
		claimedStr = "页面显示: " + m.ClaimedModel
	}
	effortBarW := int(math.Round(math.Max(0, math.Min(100, d.Effort.EffortIndex)) * 2.3))
	ts := time.Now().Format("2006-01-02 15:04")

	postLabel := "最像该模型"
	postVal := fmt.Sprintf("%.1f%%", d.TopPosterior*100.0)
	if m.Rounds > 1 {
		postVal = fmt.Sprintf("%.1f%% (%d轮)", d.TopPosterior*100.0, m.Rounds)
	}
	if d.TopFamily != "" && (d.TopFamilyPosterior-d.TopPosterior) >= 0.05 {
		postLabel = fmt.Sprintf("最像型号 / %s 家族", strings.ToUpper(d.TopFamily))
		postVal = fmt.Sprintf("%.1f%% / %.0f%%", d.TopPosterior*100.0, d.TopFamilyPosterior*100.0)
	}

	fitVal := "非常吻合"
	fitColor := "#34d399"
	switch {
	case d.Conformity < 0.02 || d.DriftZScore > 2.65:
		fitVal = "偏离较大"
		fitColor = "#60a5fa"
	case d.DriftZScore > 1.5:
		fitVal = "略有波动"
		fitColor = "#fbbf24"
	}

	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="640" height="490" viewBox="0 0 640 490" style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif">
  <rect width="640" height="490" rx="18" fill="#0d131a" stroke="#1e293b" stroke-width="2"/>
  <rect x="28" y="24" width="196" height="30" rx="15" fill="%s"/>
  <circle cx="44" cy="39" r="4.5" fill="%s"/>
  <text x="56" y="44" fill="%s" font-size="12.5" font-weight="700">%s</text>
  <text x="612" y="44" fill="#94a3b8" font-size="12" text-anchor="end">%s · %s</text>

  <text x="320" y="88" fill="#94a3b8" font-size="14" font-weight="600" text-anchor="middle">LLMRay 模型检测结果 · 最可能是</text>
  <text x="320" y="124" fill="#f8fafc" font-size="28" font-weight="800" text-anchor="middle">%s</text>

  <!-- Metric Boxes -->
  <rect x="28" y="146" width="184" height="72" rx="12" fill="#131c26" stroke="#1e293b"/>
  <text x="44" y="172" fill="#94a3b8" font-size="12">%s</text>
  <text x="44" y="200" fill="#f8fafc" font-size="18.5" font-weight="700">%s</text>

  <rect x="228" y="146" width="184" height="72" rx="12" fill="#131c26" stroke="#1e293b"/>
  <text x="244" y="172" fill="#94a3b8" font-size="12">回答习惯是否正常</text>
  <text x="244" y="200" fill="%s" font-size="19" font-weight="700">%s</text>

  <rect x="428" y="146" width="184" height="72" rx="12" fill="#131c26" stroke="#1e293b"/>
  <text x="444" y="172" fill="#94a3b8" font-size="12">现场动脑测试（防降智）</text>
  <text x="444" y="196" fill="%s" font-size="18" font-weight="700">%.0f / 100 分</text>
  <rect x="444" y="204" width="150" height="5" rx="2.5" fill="#1e293b"/>
  <rect x="444" y="204" width="%d" height="5" rx="2.5" fill="%s"/>

  <text x="36" y="242" fill="%s" font-size="14" font-weight="700">▼ 最像的 5 个候选模型</text>
  %s

  <!-- Footer Diagnosis Box -->
  <rect x="28" y="432" width="584" height="40" rx="10" fill="#111822" stroke="#1e293b"/>
  <text x="42" y="456" fill="#94a3b8" font-size="11.5">%s</text>
</svg>`,
		badgeBg, accent, accent, html.EscapeString(badgeText),
		html.EscapeString(claimedStr), ts,
		html.EscapeString(d.TopDisplayName),
		html.EscapeString(postLabel),
		html.EscapeString(postVal),
		fitColor, html.EscapeString(fitVal),
		accent, d.Effort.EffortIndex,
		int(math.Min(150, float64(effortBarW)*150.0/230.0)), accent,
		accent,
		rows.String(),
		html.EscapeString(truncateRunes(d.Headline, 56)),
	)
	return svg
}

func truncateRunes(s string, max int) string {
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	return string(rs[:max-1]) + "…"
}

func nonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
