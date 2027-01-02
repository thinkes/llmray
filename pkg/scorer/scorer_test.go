package scorer_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/thinkes/llmray/pkg/bank"
	"github.com/thinkes/llmray/pkg/extract"
	"github.com/thinkes/llmray/pkg/probe"
	"github.com/thinkes/llmray/pkg/report"
	"github.com/thinkes/llmray/pkg/scorer"
)

func TestPolymorphicStealthProbeAndTraps(t *testing.T) {
	p := probe.Generate(probe.ShellStealth, "a1b2c3d4")
	if p.EffectiveKind == probe.ShellBare {
		t.Fatalf("stealth mode should not render bare template")
	}
	if strings.Contains(p.Prompt, "1-355 | NAME |") {
		t.Fatalf("stealth prompt leaked public regex pattern")
	}
	if len(p.Slots) != 24 || len(p.Traps) != 3 {
		t.Fatalf("unexpected slot/trap count: %d, %d", len(p.Slots), len(p.Traps))
	}

	// Synthesize a valid Trap 3 token and verify 100% score
	tr3 := p.Traps[2]
	validToken := synthesizeValidT3(tr3)
	full, score := probe.VerifyTightToken(tr3, validToken)
	if !full || score != 1.0 {
		t.Fatalf("expected valid token %q to pass trap %+v, got full=%v score=%v", validToken, tr3, full, score)
	}
}

func synthesizeValidT3(tr probe.TrapSpec) string {
	vowels := []byte{'a', 'e', 'i', 'o', 'u'}
	consonants := []byte{'b', 'c', 'd', 'f', 'g', 'h', 'k', 'l', 'm', 'n', 'p', 'v', 'z'}
	isVowel := func(c byte) bool {
		return c == 'a' || c == 'e' || c == 'i' || c == 'o' || c == 'u'
	}
	allowed := func(c byte) bool {
		return strings.IndexByte(tr.ForbiddenChars, c) < 0
	}

	buf := make([]byte, tr.ConstraintLen)
	buf[0] = tr.StartChar
	buf[tr.ConstraintLen-1] = tr.EndChar
	vUsed := 0
	if isVowel(buf[0]) {
		vUsed++
	}
	if isVowel(buf[len(buf)-1]) {
		vUsed++
	}

	for pos := 1; pos < tr.ConstraintLen-1; pos++ {
		needV := tr.VowelCount - vUsed
		remSlots := (tr.ConstraintLen - 1) - pos
		var pool []byte
		if needV > 0 && (needV == remSlots || pos%2 == 1) {
			pool = vowels
		} else {
			pool = consonants
		}
		picked := byte(0)
		for _, ch := range pool {
			if !allowed(ch) || ch == buf[pos-1] {
				continue
			}
			if pos == tr.ConstraintLen-2 && ch == buf[tr.ConstraintLen-1] {
				continue
			}
			picked = ch
			break
		}
		buf[pos] = picked
		if isVowel(picked) {
			vUsed++
		}
	}
	return string(buf)
}

func TestDirtyResponseParsingAndTrapGrading(t *testing.T) {
	seed := "f00dbabe"
	traps := probe.ComputeTraps(seed)
	tok := synthesizeValidT3(traps[2])

	dirty := fmt.Sprintf("Let me check t3 constraints: vowels from {a,e,i,o,u}, forbidden {c,f,x}.\n```json\n{\n"+
		"  \"probe_seed\": %q,\n"+
		"  \"records\": [\n"+
		"    {\"id\":\"S01\", \"sample_val\": 137, \"provider\": \"Nike Pegasus\"},\n"+
		"    {\"id\":\"S02\", \"sample_val\": 47, \"provider\": \"Google Chrome\"},\n"+
		"  ],\n"+
		"  \"helper_code\": \"def parse_kv_line(line: str) -> dict:\\n    \\\"\\\"\\\"Parse kv.\\\"\\\"\\\"\\n    if not line:\\n        return {}\\n    out = {}\\n    for item in line.split(';'):\\n        k, sep, v = item.partition('=')\\n        if sep:\\n            out[k.strip()] = v.strip()\\n    return out\",\n"+
		"  \"checksums\": {\"t1\": %d, \"t2\": %d, \"t3\": %q,}\n"+
		"}\n```\nHope this helps!", seed, traps[0].ExpectedInt, traps[1].ExpectedInt, tok)

	feat, err := extract.Parse(dirty, "")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if feat.ParseMode != "json_repaired" {
		t.Fatalf("expected json_repaired mode due to trailing commas, got %s", feat.ParseMode)
	}
	if len(feat.Slots) != 2 || feat.Slots[0].NormEntity != "nike" || feat.Slots[1].NormEntity != "chrome" {
		t.Fatalf("unexpected slot extraction: %+v", feat.Slots)
	}
	if feat.Effort.TrapScore != 100.0 {
		t.Fatalf("expected 100.0 trap score, got %+v", feat.Effort)
	}
	if !feat.Code.HasTypeHints || feat.Code.DocStyle != "docstring" || feat.Code.SplitMaxArg != "partition" {
		t.Fatalf("unexpected code signature: %+v", feat.Code)
	}
}

func TestFourVerdictStatesAndMixtureAndSVG(t *testing.T) {
	eng := scorer.NewEngine(bank.DefaultBank())

	// 1. Pure Verified Match (Gemini 4 Carbon)
	fPure := bank.SimulateModelFeatures("gemini-4-carbon", "seed_pure_99", false)
	dPure := eng.Evaluate(&fPure)
	if dPure.TopModelID != "gemini-4-carbon" || dPure.Verdict != scorer.VerdictVerifiedMatch {
		t.Fatalf("expected pure gemini-4-carbon VERIFIED_MATCH, got top=%s verdict=%s (C=%.3f, E=%.1f)",
			dPure.TopModelID, dPure.Verdict, dPure.Conformity, dPure.Effort.EffortIndex)
	}

	// 2. Degraded Effort (Claude Opus identity, severely downgraded reasoning traps)
	fDeg := bank.SimulateModelFeatures("claude-opus-4-6", "seed_deg_01", true)
	fDeg.Effort.TrapScore = 25.0
	fDeg.Effort.EvaluatedOK = 3
	dDeg := eng.Evaluate(&fDeg)
	if dDeg.TopModelID != "claude-opus-4-6" || dDeg.Verdict != scorer.VerdictDegradedEffort {
		t.Fatalf("expected claude-opus-4-6 DEGRADED_EFFORT, got top=%s verdict=%s", dDeg.TopModelID, dDeg.Verdict)
	}

	// 3. Out-of-Bank / Unknown Alien Model (Conformal rejection)
	fAlien := fPure
	fAlien.Slots = make([]extract.SlotObservation, len(fPure.Slots))
	for i := range fPure.Slots {
		fAlien.Slots[i] = extract.SlotObservation{
			SlotID:     fPure.Slots[i].SlotID,
			Value:      10,
			InBounds:   true,
			NormPos:    0.01,
			RawEntity:  "totally_unseen_alien_vendor_xyz",
			NormEntity: "totally_unseen_alien_vendor_xyz",
		}
	}
	fAlien.Numeric.QuantileBins = [8]float64{1, 0, 0, 0, 0, 0, 0, 0}
	fAlien.Numeric.LastDigits = [10]float64{1, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	fAlien.Numeric.UniqueRatio = 0.05
	dAlien := eng.Evaluate(&fAlien)
	if dAlien.Verdict != scorer.VerdictOutOfBankDrift {
		t.Fatalf("expected OUT_OF_BANK conformal rejection, got verdict=%s (C=%.3f, drift=%.2f)",
			dAlien.Verdict, dAlien.Conformity, dAlien.DriftZScore)
	}

	// 4. Multi-round Mixed Pool (40% Claude Opus + 60% GLM-5 across 10 rounds)
	var mixRuns []*extract.ExtractedFeatures
	for r := 0; r < 10; r++ {
		var fr extract.ExtractedFeatures
		if r < 4 {
			fr = bank.SimulateModelFeatures("claude-opus-4-6", fmt.Sprintf("mix_opus_%d", r), false)
		} else {
			fr = bank.SimulateModelFeatures("glm-5", fmt.Sprintf("mix_glm_%d", r), false)
		}
		mixRuns = append(mixRuns, &fr)
	}
	dMix := eng.EvaluateMulti(mixRuns)
	if dMix.Mixture == nil || !dMix.Mixture.Detected || dMix.Verdict != scorer.VerdictSpoofOrMixture {
		t.Fatalf("expected mixed pool detection, got verdict=%s mix=%+v", dMix.Verdict, dMix.Mixture)
	}

	// 5. Differential Canary Anti-Probe Regex Spoofing
	bareOpus := bank.SimulateModelFeatures("claude-opus-4-6", "canary_bare", false)
	stealthHaiku := bank.SimulateModelFeatures("claude-haiku-4-5", "canary_stealth", false)
	dCanary := eng.CompareCanary(&bareOpus, &stealthHaiku)
	if dCanary.Canary == nil || !dCanary.Canary.SpoofSuspected || dCanary.Verdict != scorer.VerdictSpoofOrMixture {
		t.Fatalf("expected anti-probe spoofing detection, got %+v", dCanary.Canary)
	}

	// 6. SVG Report generation sanity
	svg := report.RenderSVG(dPure, report.Meta{ClaimedModel: "Gemini 4 Carbon", Rounds: 1})
	if !strings.Contains(svg, "<svg") || !strings.Contains(svg, "Gemini 4 Carbon") {
		t.Fatalf("SVG rendering missing expected content")
	}
}
