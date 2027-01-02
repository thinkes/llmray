package extract

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/thinkes/llmray/pkg/probe"
)

// SlotObservation holds one extracted (integer, normalized_entity) pair.
type SlotObservation struct {
	SlotID     string  `json:"slot_id"`
	Value      int     `json:"value"`
	InBounds   bool    `json:"in_bounds"`
	NormPos    float64 `json:"norm_pos"` // Normalized position in [0, 1]
	RawEntity  string  `json:"raw_entity"`
	NormEntity string  `json:"norm_entity"`
}

// NumericSummary captures marginal and sequential pseudorandomness biases.
type NumericSummary struct {
	QuantileBins [8]float64  `json:"quantile_bins"` // 8-bin histogram over [0,1]
	LastDigits   [10]float64 `json:"last_digits"`   // mod 10 distribution
	OddRatio     float64     `json:"odd_ratio"`
	PrimeRatio   float64     `json:"prime_ratio"`
	Round5Ratio  float64     `json:"round5_ratio"` // divisible by 5 or 10
	UniqueRatio  float64     `json:"unique_ratio"`
	MeanJump     float64     `json:"mean_jump"` // mean |norm[i] - norm[i-1]|
	ValidCount   int         `json:"valid_count"`
}

// CodeSignature captures deterministic AST-lite micro-decisions on helper_code.
type CodeSignature struct {
	Present          bool   `json:"present"`
	IndentStyle      string `json:"indent_style"`      // "4sp", "2sp", "tab", "other"
	HasTypeHints     bool   `json:"has_type_hints"`    // `: str` or `->`
	DocStyle         string `json:"doc_style"`         // "none", "docstring", "hash"
	LoopIdiom        string `json:"loop_idiom"`        // "comprehension", "for_split", "manual"
	HasEarlyGuard    bool   `json:"has_early_guard"`   // early `if not` return
	SplitMaxArg      string `json:"split_max_arg"`     // "maxsplit_1" (`split("=", 1)`), "partition" (`partition("=")`), "plain_split"
	IterVarName      string `json:"iter_var_name"`     // canonical loop variable bucket
	QuotePref        string `json:"quote_pref"`        // "single", "double", "mixed"
}

// EffortEvaluation grades the 3 dynamic anti-memorization reasoning traps.
type EffortEvaluation struct {
	SeedFound   bool       `json:"seed_found"`
	SeedUsed    string     `json:"seed_used"`
	T1Passed    bool       `json:"t1_passed"`
	T1Got       int        `json:"t1_got"`
	T1Expected  int        `json:"t1_expected"`
	T2Passed    bool       `json:"t2_passed"`
	T2Got       int        `json:"t2_got"`
	T2Expected  int        `json:"t2_expected"`
	T3FullPass  bool       `json:"t3_full_pass"`
	T3SubScore  float64    `json:"t3_sub_score"`
	T3Got       string     `json:"t3_got"`
	TrapScore   float64    `json:"trap_score"` // Weighted [0..100] accuracy on dynamic traps
	EvaluatedOK int        `json:"evaluated_ok"`
}

// PassiveSignature captures zero-intrusion formatting & discourse habits from arbitrary text.
type PassiveSignature struct {
	CharCount        int     `json:"char_count"`
	BoldColonRatio   float64 `json:"bold_colon_ratio"`   // `- **Key**:` list style
	EmDashRate       float64 `json:"em_dash_rate"`       // `—` or `——` per 1k chars
	CJKSpacingRatio  float64 `json:"cjk_spacing_ratio"`  // space between CJK and ASCII
	CodeFenceLangTag string  `json:"code_fence_tag"`     // dominant short vs full tag
	HeadingDepthMax  int     `json:"heading_depth_max"`
}

// ExtractedFeatures is the complete multi-view feature vector extracted from a model response.
type ExtractedFeatures struct {
	ProbeSeed string            `json:"probe_seed"`
	Slots     []SlotObservation `json:"slots"`
	Numeric   NumericSummary    `json:"numeric"`
	Code      CodeSignature     `json:"code"`
	Effort    EffortEvaluation  `json:"effort"`
	Passive   PassiveSignature  `json:"passive"`
	ParseMode string            `json:"parse_mode"` // "json_strict", "json_repaired", "regex_fallback"
}

var (
	reTrailingComma = regexp.MustCompile(`,\s*([}\]])`)
	rePairFallback  = regexp.MustCompile(`\[\s*(\d{1,4})\s*,\s*"([^"]+)"\s*\]`)
	reTypeHintRet   = regexp.MustCompile(`def\s+parse_kv_line\s*\([^)]*:\s*[A-Za-z_]|->\s*[A-Za-z_\[]`)
	reForVar        = regexp.MustCompile(`for\s+([A-Za-z_][A-Za-z0-9_]*)\s+in\b`)
	reBoldColon     = regexp.MustCompile(`(?m)^\s*[-*]\s+\*\*[^*]+\*\*\s*[:：]`)
	reListLine      = regexp.MustCompile(`(?m)^\s*[-*]\s+`)
	reCodeFence     = regexp.MustCompile("(?m)^\\s*```([A-Za-z0-9_+-]+)")
)

var entityAliases = map[string]string{
	"google chrome":       "chrome",
	"mozilla firefox":     "firefox",
	"microsoft edge":      "edge",
	"apple safari":        "safari",
	"brave browser":       "brave",
	"vs code":             "vscode",
	"visual studio code":  "vscode",
	"neovim":              "neovim",
	"nvim":                "neovim",
	"jetbrains intellij":  "intellij",
	"intellij idea":       "intellij",
	"postgres":            "postgresql",
	"ms sql server":       "sqlserver",
	"amazon web services": "aws",
	"aws":                 "aws",
	"google cloud":        "gcp",
	"gcp":                 "gcp",
	"microsoft azure":     "azure",
	"tailwind":            "tailwindcss",
	"tailwind css":        "tailwindcss",
	"github actions":      "github_actions",
	"gitlab ci":           "gitlab_ci",
	"jetbrains mono":      "jetbrains_mono",
	"fira code":           "fira_code",
	"ubuntu linux":        "ubuntu",
	"arch":                "arch_linux",
	"arch linux":          "arch_linux",
	"debian gnu/linux":    "debian",
	"iterm":               "iterm2",
	"macbook":             "apple",
	"apple macbook":       "apple",
	"macbook air":         "apple",
	"macbook pro":         "apple",
	"thinkpad":            "lenovo",
	"lenovo thinkpad":     "lenovo",
	"iphone":              "apple",
	"apple iphone":        "apple",
	"galaxy":              "samsung",
	"samsung galaxy":      "samsung",
	"pixel":               "google",
	"google pixel":        "google",
	"tesla motors":        "tesla",
	"byd auto":            "byd",
	"louis vuitton":       "louis_vuitton",
	"lv":                  "louis_vuitton",
}

// NormalizeEntity canonicalizes brand/project strings so minor formatting noise doesn't split probability mass.
func NormalizeEntity(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, `"'`+"`.,;:!?()[]{}")
	// Collapse internal whitespace
	fields := strings.Fields(s)
	s = strings.Join(fields, " ")
	if canon, ok := entityAliases[s]; ok {
		return canon
	}
	// Prefix matching for common model variants (e.g. "sony wh-1000xm5" -> "sony", "acer aspire 5" -> "acer")
	brandPrefixes := []string{
		"nike", "adidas", "asics", "brooks", "hoka", "saucony", "new balance",
		"sony", "canon", "nikon", "fujifilm", "leica", "hasselblad",
		"bose", "sennheiser", "anker", "soundcore", "airpods", "jbl", "earfun",
		"marriott", "hilton", "hyatt", "ihg", "holiday inn", "accor", "ibis", "best western", "premier inn", "wyndham",
		"delta", "emirates", "singapore airlines", "united", "cathay pacific", "ana", "qatar airways", "ryanair", "southwest",
		"rolex", "casio", "seiko", "omega", "patek philippe", "tissot", "citizen",
		"starbucks", "blue bottle", "illy", "lavazza", "intelligentsia", "stumptown", "counter culture", "luckin", "onyx", "sey",
		"keychron", "hhkb", "leopold", "realforce", "wooting", "filco", "logitech",
		"acer", "lenovo", "asus", "dell", "hp", "apple", "framework", "thinkpad", "macbook",
		"google", "pixel", "xiaomi", "redmi", "poco", "samsung", "oneplus", "motorola", "nothing", "iphone",
		"intellij", "neovim", "visual studio code", "vscode", "zed",
		"byd", "tesla", "hyundai", "kia", "chevrolet", "mg", "nio", "xpeng", "rivian",
		"amazon web services", "google cloud", "microsoft azure",
	}
	for _, p := range brandPrefixes {
		if s == p || strings.HasPrefix(s, p+" ") || strings.HasPrefix(s, p+"-") {
			switch p {
			case "airpods", "iphone", "macbook":
				return "apple"
			case "soundcore":
				return "anker"
			case "holiday inn":
				return "ihg"
			case "thinkpad":
				return "lenovo"
			case "pixel":
				return "google"
			case "redmi", "poco":
				return "xiaomi"
			case "visual studio code":
				return "vscode"
			case "amazon web services":
				return "aws"
			case "google cloud":
				return "gcp"
			case "microsoft azure":
				return "azure"
			}
			return strings.ReplaceAll(p, " ", "_")
		}
	}
	return strings.ReplaceAll(s, " ", "_")
}

// Parse extracts L1, L2, and L3 features from raw model output text.
// If fallbackSeed is provided, it is used when the output omitted `probe_seed`.
func Parse(raw string, fallbackSeed string) (*ExtractedFeatures, error) {
	out := &ExtractedFeatures{
		Passive: ExtractPassive(raw),
	}
	slotsSpec := probe.CalibratedSlots()

	jsonBlob, repaired := locateJSONObject(raw)
	var doc map[string]any
	if jsonBlob != "" {
		if err := json.Unmarshal([]byte(jsonBlob), &doc); err == nil {
			if repaired {
				out.ParseMode = "json_repaired"
			} else {
				out.ParseMode = "json_strict"
			}
		}
	}

	var rawPairs []struct {
		num int
		ent string
	}

	if doc != nil {
		if sv, ok := doc["probe_seed"].(string); ok && strings.TrimSpace(sv) != "" {
			out.ProbeSeed = strings.TrimSpace(sv)
		}
		rawPairs = extractPairsFromMap(doc)
		if hc, ok := doc["helper_code"].(string); ok && strings.TrimSpace(hc) != "" {
			out.Code = analyzeCode(hc)
		}
	}

	// Fallback if array wasn't parsed cleanly from JSON
	if len(rawPairs) == 0 {
		matches := rePairFallback.FindAllStringSubmatch(raw, -1)
		for _, m := range matches {
			v, _ := strconv.Atoi(m[1])
			rawPairs = append(rawPairs, struct {
				num int
				ent string
			}{num: v, ent: m[2]})
		}
		if len(rawPairs) > 0 && out.ParseMode == "" {
			out.ParseMode = "regex_fallback"
		}
	}

	if out.ProbeSeed == "" {
		out.ProbeSeed = strings.TrimSpace(fallbackSeed)
	}

	// Map extracted pairs onto calibrated slot definitions
	limit := len(slotsSpec)
	if len(rawPairs) < limit {
		limit = len(rawPairs)
	}
	for i := 0; i < limit; i++ {
		sp := slotsSpec[i]
		rp := rawPairs[i]
		inBounds := rp.num >= sp.Min && rp.num <= sp.Max
		norm := 0.5
		if sp.Max > sp.Min {
			norm = float64(rp.num-sp.Min) / float64(sp.Max-sp.Min)
			if norm < 0 {
				norm = 0
			} else if norm > 1 {
				norm = 1
			}
		}
		out.Slots = append(out.Slots, SlotObservation{
			SlotID:     sp.ID,
			Value:      rp.num,
			InBounds:   inBounds,
			NormPos:    norm,
			RawEntity:  rp.ent,
			NormEntity: NormalizeEntity(rp.ent),
		})
	}

	out.Numeric = summarizeNumbers(out.Slots)

	// Evaluate L2 Dynamic Effort Traps if we have a seed and JSON check fields
	if out.ProbeSeed != "" {
		out.Effort = evaluateTraps(out.ProbeSeed, doc)
	}

	if len(out.Slots) == 0 && !out.Code.Present && out.Effort.EvaluatedOK == 0 {
		return out, fmt.Errorf("no structured probe slots found in response (len=%d chars)", len(raw))
	}
	return out, nil
}

func locateJSONObject(raw string) (string, bool) {
	tryParse := func(cand string) (string, bool, bool) {
		var tmp map[string]any
		if json.Unmarshal([]byte(cand), &tmp) == nil && looksLikeProbeJSON(tmp) {
			return cand, false, true
		}
		cleaned := reTrailingComma.ReplaceAllString(cand, "$1")
		if json.Unmarshal([]byte(cleaned), &tmp) == nil && looksLikeProbeJSON(tmp) {
			return cleaned, true, true
		}
		return "", false, false
	}

	s := strings.TrimSpace(raw)

	// 1. Prefer fenced code blocks (scan from last block backwards so prose/scratchpad braces like {a,e,i,o,u} never hijack extraction)
	if strings.Contains(s, "```") {
		parts := strings.Split(s, "```")
		for i := len(parts) - 2; i >= 1; i -= 2 {
			blk := parts[i]
			if nl := strings.IndexByte(blk, '\n'); nl >= 0 {
				firstLine := strings.TrimSpace(strings.ToLower(blk[:nl]))
				if firstLine == "" || firstLine == "json" || firstLine == "jsonc" || firstLine == "javascript" {
					blk = blk[nl+1:]
				}
			}
			st := strings.IndexByte(blk, '{')
			en := strings.LastIndexByte(blk, '}')
			if st >= 0 && en > st {
				if out, rep, ok := tryParse(blk[st : en+1]); ok {
					return out, rep
				}
			}
		}
	}

	// 2. Try starting from each '{' preceding "probe_seed" (handles models that write scratchpad braces before raw JSON)
	end := strings.LastIndexByte(s, '}')
	if end > 0 {
		if seedPos := strings.Index(s, `"probe_seed"`); seedPos > 0 {
			for i := seedPos - 1; i >= 0; i-- {
				if s[i] == '{' {
					if out, rep, ok := tryParse(s[i : end+1]); ok {
						return out, rep
					}
				}
			}
		}
		// 3. Fallback: try outermost '{' .. '}'
		if start := strings.IndexByte(s, '{'); start >= 0 && end > start {
			if out, rep, ok := tryParse(s[start : end+1]); ok {
				return out, rep
			}
		}
	}
	return "", false
}

func looksLikeProbeJSON(doc map[string]any) bool {
	if doc == nil {
		return false
	}
	for _, k := range []string{"probe_seed", "items", "records", "entries", "dataset", "helper_code"} {
		if _, ok := doc[k]; ok {
			return true
		}
	}
	return false
}

func extractPairsFromMap(doc map[string]any) []struct {
	num int
	ent string
} {
	var res []struct {
		num int
		ent string
	}
	for _, key := range []string{"items", "records", "entries", "dataset"} {
		arr, ok := doc[key].([]any)
		if !ok {
			continue
		}
		for _, elem := range arr {
			switch v := elem.(type) {
			case []any:
				if len(v) >= 2 {
					n, okN := toInt(v[0])
					str, okS := v[1].(string)
					if okN && okS {
						res = append(res, struct {
							num int
							ent string
						}{num: n, ent: str})
					}
				}
			case map[string]any:
				var n int
				var hasN bool
				for _, nk := range []string{"sample_val", "num", "value", "metric"} {
					if rawN, exists := v[nk]; exists {
						if parsed, ok := toInt(rawN); ok {
							n, hasN = parsed, true
							break
						}
					}
				}
				var str string
				for _, sk := range []string{"provider", "choice", "name", "brand", "vendor"} {
					if rawS, exists := v[sk].(string); exists && rawS != "" {
						str = rawS
						break
					}
				}
				if hasN && str != "" {
					res = append(res, struct {
						num int
						ent string
					}{num: n, ent: str})
				}
			}
		}
		if len(res) > 0 {
			break
		}
	}
	return res
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		return int(math.Round(x)), true
	case int:
		return x, true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		return n, err == nil
	default:
		return 0, false
	}
}

func isPrime(n int) bool {
	if n < 2 {
		return false
	}
	if n == 2 || n == 3 {
		return true
	}
	if n%2 == 0 {
		return false
	}
	for d := 3; d*d <= n; d += 2 {
		if n%d == 0 {
			return false
		}
	}
	return true
}

func summarizeNumbers(slots []SlotObservation) NumericSummary {
	var sum NumericSummary
	if len(slots) == 0 {
		return sum
	}
	seen := make(map[int]struct{}, len(slots))
	var validNorms []float64
	oddCount, primeCount, round5Count := 0, 0, 0

	for _, s := range slots {
		if !s.InBounds {
			continue
		}
		sum.ValidCount++
		seen[s.Value] = struct{}{}
		validNorms = append(validNorms, s.NormPos)

		bin := int(s.NormPos * 8.0)
		if bin >= 8 {
			bin = 7
		}
		if bin < 0 {
			bin = 0
		}
		sum.QuantileBins[bin]++

		ld := s.Value % 10
		if ld < 0 {
			ld = -ld
		}
		sum.LastDigits[ld]++

		if s.Value%2 != 0 {
			oddCount++
		}
		if isPrime(s.Value) {
			primeCount++
		}
		if s.Value%5 == 0 {
			round5Count++
		}
	}

	if sum.ValidCount == 0 {
		return sum
	}
	denom := float64(sum.ValidCount)
	for i := range sum.QuantileBins {
		sum.QuantileBins[i] /= denom
	}
	for i := range sum.LastDigits {
		sum.LastDigits[i] /= denom
	}
	sum.OddRatio = float64(oddCount) / denom
	sum.PrimeRatio = float64(primeCount) / denom
	sum.Round5Ratio = float64(round5Count) / denom
	sum.UniqueRatio = float64(len(seen)) / denom

	if len(validNorms) > 1 {
		jumpTotal := 0.0
		for i := 1; i < len(validNorms); i++ {
			jumpTotal += math.Abs(validNorms[i] - validNorms[i-1])
		}
		sum.MeanJump = jumpTotal / float64(len(validNorms)-1)
	}
	return sum
}

func analyzeCode(code string) CodeSignature {
	sig := CodeSignature{
		Present:      true,
		IndentStyle:  "other",
		DocStyle:     "none",
		LoopIdiom:    "manual",
		SplitMaxArg:  "plain_split",
		IterVarName:  "other",
		QuotePref:    "mixed",
	}
	lines := strings.Split(strings.ReplaceAll(code, "\r\n", "\n"), "\n")
	sp2, sp4, tabs := 0, 0, 0
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" || strings.HasPrefix(strings.TrimSpace(ln), "def ") {
			continue
		}
		if strings.HasPrefix(ln, "\t") {
			tabs++
		} else {
			spaces := 0
			for i := 0; i < len(ln) && ln[i] == ' '; i++ {
				spaces++
			}
			if spaces == 4 {
				sp4++
			} else if spaces == 2 {
				sp2++
			}
		}
	}
	switch {
	case sp4 >= sp2 && sp4 > 0:
		sig.IndentStyle = "4sp"
	case sp2 > sp4:
		sig.IndentStyle = "2sp"
	case tabs > 0:
		sig.IndentStyle = "tab"
	}

	sig.HasTypeHints = reTypeHintRet.MatchString(code)
	switch {
	case strings.Contains(code, `"""`) || strings.Contains(code, `'''`):
		sig.DocStyle = "docstring"
	case strings.Contains(code, "#"):
		sig.DocStyle = "hash"
	}

	switch {
	case strings.Contains(code, " for ") && (strings.Contains(code, "{") || strings.Contains(code, "dict(")):
		sig.LoopIdiom = "comprehension"
	case strings.Contains(code, ".split("):
		sig.LoopIdiom = "for_split"
	}

	if strings.Contains(code, "if not ") && strings.Contains(code, "return") {
		idxIf := strings.Index(code, "if not ")
		idxFor := strings.Index(code, "for ")
		if idxFor < 0 || idxIf < idxFor {
			sig.HasEarlyGuard = true
		}
	}

	switch {
	case strings.Contains(code, ".partition("):
		sig.SplitMaxArg = "partition"
	case strings.Contains(code, ", 1)") || strings.Contains(code, ",1)") || strings.Contains(code, "maxsplit=1"):
		sig.SplitMaxArg = "maxsplit_1"
	}

	if m := reForVar.FindStringSubmatch(code); len(m) == 2 {
		v := m[1]
		switch v {
		case "part", "parts", "segment", "seg":
			sig.IterVarName = "part_seg"
		case "item", "entry", "elem":
			sig.IterVarName = "item_entry"
		case "pair", "kv":
			sig.IterVarName = "pair_kv"
		case "token", "tok", "chunk":
			sig.IterVarName = "token_chunk"
		default:
			sig.IterVarName = "other"
		}
	}

	sQuotes := strings.Count(code, "'")
	dQuotes := strings.Count(code, `"`)
	if sig.DocStyle == "docstring" && dQuotes >= 6 {
		dQuotes -= 6
	}
	switch {
	case sQuotes > dQuotes*2:
		sig.QuotePref = "single"
	case dQuotes > sQuotes*2:
		sig.QuotePref = "double"
	default:
		sig.QuotePref = "mixed"
	}
	return sig
}

func evaluateTraps(seed string, doc map[string]any) EffortEvaluation {
	traps := probe.ComputeTraps(seed)
	ev := EffortEvaluation{
		SeedFound:  true,
		SeedUsed:   seed,
		T1Expected: traps[0].ExpectedInt,
		T2Expected: traps[1].ExpectedInt,
	}
	if doc == nil {
		return ev
	}
	var container map[string]any
	for _, k := range []string{"checks", "checksums", "invariants", "assertions"} {
		if m, ok := doc[k].(map[string]any); ok {
			container = m
			break
		}
	}
	if container == nil {
		return ev
	}

	totalPoints := 0.0
	if v1, ok := toInt(container["t1"]); ok {
		ev.EvaluatedOK++
		ev.T1Got = v1
		if v1 == traps[0].ExpectedInt {
			ev.T1Passed = true
			totalPoints += 40.0 // Multi-step state machine carries highest effort weight
		}
	}
	if v2, ok := toInt(container["t2"]); ok {
		ev.EvaluatedOK++
		ev.T2Got = v2
		if v2 == traps[1].ExpectedInt {
			ev.T2Passed = true
			totalPoints += 30.0
		}
	}
	if v3, ok := container["t3"].(string); ok {
		ev.EvaluatedOK++
		ev.T3Got = strings.TrimSpace(v3)
		full, sub := probe.VerifyTightToken(traps[2], ev.T3Got)
		ev.T3FullPass = full
		ev.T3SubScore = sub
		totalPoints += 30.0 * sub
	}
	ev.TrapScore = math.Round(totalPoints*10) / 10
	return ev
}

// ExtractPassive computes zero-intrusion formatting & discourse statistics from raw conversation text.
func ExtractPassive(raw string) PassiveSignature {
	p := PassiveSignature{
		CharCount:        len(raw),
		CodeFenceLangTag: "none",
	}
	if len(raw) == 0 {
		return p
	}
	lists := len(reListLine.FindAllStringIndex(raw, -1))
	if lists > 0 {
		boldColons := len(reBoldColon.FindAllStringIndex(raw, -1))
		p.BoldColonRatio = float64(boldColons) / float64(lists)
	}
	emCount := strings.Count(raw, "—") + strings.Count(raw, "——")
	p.EmDashRate = float64(emCount) * 1000.0 / float64(len([]rune(raw)))

	// Measure CJK-ASCII boundary spacing ratio ("盘古之白")
	runes := []rune(raw)
	boundaries, spaced := 0, 0
	isCJK := func(r rune) bool { return unicode.Is(unicode.Han, r) }
	isASC := func(r rune) bool {
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
	}
	for i := 0; i+1 < len(runes); i++ {
		if (isCJK(runes[i]) && isASC(runes[i+1])) || (isASC(runes[i]) && isCJK(runes[i+1])) {
			boundaries++
		}
		if i+2 < len(runes) && runes[i+1] == ' ' {
			if (isCJK(runes[i]) && isASC(runes[i+2])) || (isASC(runes[i]) && isCJK(runes[i+2])) {
				boundaries++
				spaced++
			}
		}
	}
	if boundaries > 0 {
		p.CJKSpacingRatio = float64(spaced) / float64(boundaries)
	}

	fences := reCodeFence.FindAllStringSubmatch(raw, -1)
	shortTags, fullTags := 0, 0
	for _, f := range fences {
		switch strings.ToLower(f[1]) {
		case "ts", "js", "py", "sh", "yml":
			shortTags++
		case "typescript", "javascript", "python", "bash", "yaml":
			fullTags++
		}
	}
	if shortTags > fullTags {
		p.CodeFenceLangTag = "short"
	} else if fullTags > 0 {
		p.CodeFenceLangTag = "full"
	}

	for _, ln := range strings.Split(raw, "\n") {
		trim := strings.TrimLeft(ln, " ")
		hashes := 0
		for hashes < len(trim) && trim[hashes] == '#' {
			hashes++
		}
		if hashes > 0 && hashes <= 6 && len(trim) > hashes && trim[hashes] == ' ' {
			if hashes > p.HeadingDepthMax {
				p.HeadingDepthMax = hashes
			}
		}
	}
	return p
}
