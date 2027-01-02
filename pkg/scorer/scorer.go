package scorer

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/thinkes/llmray/pkg/bank"
	"github.com/thinkes/llmray/pkg/extract"
)

// VerdictState represents the 4-quadrant diagnostic outcome.
type VerdictState string

const (
	VerdictVerifiedMatch  VerdictState = "VERIFIED_MATCH"   // High identity posterior + inside conformal envelope + normal effort
	VerdictDegradedEffort VerdictState = "DEGRADED_EFFORT"  // Identity matches, but reasoning effort / capability significantly degraded
	VerdictSpoofOrMixture VerdictState = "SPOOF_OR_MIXTURE" // Differential canary mismatch (anti-probe regex cheating) or mixed pool detected
	VerdictOutOfBankDrift VerdictState = "OUT_OF_BANK"      // Exceeds conformal anomaly envelope (unknown model or silent official update)
)

// CandidateRank represents one model's attribution posterior and distance metrics.
type CandidateRank struct {
	ModelID          string     `json:"model_id"`
	DisplayName      string     `json:"display_name"`
	Family           string     `json:"family"`
	Tier             string     `json:"tier"`
	Posterior        float64    `json:"posterior"`         // Calibrated closed-set probability in [0, 1]
	LogScore         float64    `json:"log_score"`         // Raw weighted log-score
	MahalanobisDrift float64    `json:"mahalanobis_drift"` // Standardized distance from model's historical center
	ConformityPValue float64    `json:"conformity_pvalue"` // Conformal p-value C(x) in (0, 1]
	ViewDiscrepancy  [5]float64 `json:"view_discrepancy"`  // [Entity, Quantile, LastDigit, Numerics, Code]
}

// EffortReport summarizes the Y-axis (reasoning effort & capability health).
type EffortReport struct {
	EffortIndex      float64 `json:"effort_index"`       // Composite [0..100] score
	ExpectedBaseline float64 `json:"expected_baseline"`  // Expected score for Top-1 model
	EffortDelta      float64 `json:"effort_delta"`       // EffortIndex - ExpectedBaseline
	Status           string  `json:"status"`             // "FULL_EFFORT", "REDUCED_EFFORT", "SEVERE_DOWNGRADE", "UNGRADED"
	Summary          string  `json:"summary"`
}

// MixtureReport captures multi-round pool-dilution decomposition (e.g. 35% Opus + 65% GLM).
type MixtureReport struct {
	Detected   bool    `json:"detected"`
	ModelA     string  `json:"model_a"`
	ModelAName string  `json:"model_a_name"`
	WeightA    float64 `json:"weight_a"`
	ModelB     string  `json:"model_b"`
	ModelBName string  `json:"model_b_name"`
	WeightB    float64 `json:"weight_b"`
	DeltaBIC   float64 `json:"delta_bic"`
	Summary    string  `json:"summary"`
}

// CanaryDiffReport compares Bare Probe vs Camouflaged Business Probe to catch gateway regex spoofing.
type CanaryDiffReport struct {
	Checked        bool    `json:"checked"`
	SpoofSuspected bool    `json:"spoof_suspected"`
	BareTopModel   string  `json:"bare_top_model"`
	BareProb       float64 `json:"bare_prob"`
	StealthTop     string  `json:"stealth_top_model"`
	StealthProb    float64 `json:"stealth_prob"`
	Summary        string  `json:"summary"`
}

// Diagnosis is the complete output of the scoring engine.
type Diagnosis struct {
	Verdict            VerdictState      `json:"verdict"`
	VerdictTitle       string            `json:"verdict_title"`
	Headline           string            `json:"headline"`
	TopModelID         string            `json:"top_model_id"`
	TopDisplayName     string            `json:"top_display_name"`
	TopPosterior       float64           `json:"top_posterior"`
	TopFamily          string            `json:"top_family,omitempty"`
	TopFamilyPosterior float64           `json:"top_family_posterior,omitempty"`
	Conformity         float64           `json:"conformity"`    // C(x) in (0, 1]
	DriftZScore        float64           `json:"drift_z_score"` // Standardized Mahalanobis drift
	BankSource         string            `json:"bank_source"`   // "official-api" or "bootstrap-calibrated"
	Candidates         []CandidateRank   `json:"candidates"`
	Effort             EffortReport      `json:"effort"`
	Mixture            *MixtureReport    `json:"mixture,omitempty"`
	Canary             *CanaryDiffReport `json:"canary,omitempty"`
	Notes              []string          `json:"notes,omitempty"`
}

// Engine executes multi-view Bayesian attribution, Conformal Open-Set rejection, and Mixture LRT.
type Engine struct {
	Bank *bank.ReferenceBank
}

// NewEngine creates a scoring engine backed by rb (defaults to bank.DefaultBank() if nil).
func NewEngine(rb *bank.ReferenceBank) *Engine {
	if rb == nil {
		rb = bank.DefaultBank()
	}
	rb.EnsureGlobalPriors()
	return &Engine{Bank: rb}
}

// Evaluate scores a single ExtractedFeatures observation.
func (e *Engine) Evaluate(feat *extract.ExtractedFeatures) *Diagnosis {
	return e.EvaluateMulti([]*extract.ExtractedFeatures{feat})
}

// EvaluateMulti scores 1 or more rounds, aggregating likelihoods and running Mixture Pool LRT when len >= 4.
func (e *Engine) EvaluateMulti(runs []*extract.ExtractedFeatures) *Diagnosis {
	rb := e.Bank
	tau := rb.Temperature
	if tau <= 0.02 {
		tau = 0.25
	}
	w := rb.Weights

	type accum struct {
		prof     bank.ModelProfile
		logScore float64
		avgDisc  [5]float64
	}
	accums := make([]accum, len(rb.Models))

	for mIdx, prof := range rb.Models {
		snap := prof.Latest()
		if snap == nil {
			continue
		}
		var sumDisc [5]float64
		for _, f := range runs {
			d := rb.ComputeViewDiscrepancies(snap, f)
			for k := 0; k < 5; k++ {
				sumDisc[k] += d[k]
			}
		}
		nRuns := float64(len(runs))
		for k := 0; k < 5; k++ {
			sumDisc[k] /= nRuns
		}
		// Negative weighted discrepancy = log-compatibility score; scales sub-linearly with sqrt(R) to prevent overconfidence
		rawNeg := -(w.Entity*sumDisc[0] + w.Quantile*sumDisc[1] + w.LastDigit*sumDisc[2] + w.Numerics*sumDisc[3] + w.Code*sumDisc[4])
		scaleR := math.Sqrt(nRuns)
		if scaleR > 3.0 {
			scaleR = 3.0
		}
		accums[mIdx] = accum{
			prof:     prof,
			logScore: rawNeg * scaleR,
			avgDisc:  sumDisc,
		}
	}

	// Temperature-scaled Softmax
	maxLog := -1e18
	for _, a := range accums {
		if a.logScore/tau > maxLog {
			maxLog = a.logScore / tau
		}
	}
	sumExp := 0.0
	exps := make([]float64, len(accums))
	for i, a := range accums {
		exps[i] = math.Exp(a.logScore/tau - maxLog)
		sumExp += exps[i]
	}

	ranks := make([]CandidateRank, 0, len(accums))
	for i, a := range accums {
		snap := a.prof.Latest()
		post := 0.0
		if sumExp > 0 {
			post = exps[i] / sumExp
		}
		maha := bank.DiagonalMahalanobis(a.avgDisc, snap.DiscrepancyMean, snap.DiscrepancyStd)
		pval := conformalPValue(maha, snap.MahaQuantiles)
		ranks = append(ranks, CandidateRank{
			ModelID:          a.prof.ModelID,
			DisplayName:      a.prof.DisplayName,
			Family:           a.prof.Family,
			Tier:             a.prof.Tier,
			Posterior:        post,
			LogScore:         a.logScore,
			MahalanobisDrift: math.Round(maha*100) / 100,
			ConformityPValue: math.Round(pval*1000) / 1000,
			ViewDiscrepancy:  a.avgDisc,
		})
	}

	sort.Slice(ranks, func(i, j int) bool {
		return ranks[i].Posterior > ranks[j].Posterior
	})

	top := ranks[0]
	var topSnap *bank.ModelSnapshot
	for i := range rb.Models {
		if rb.Models[i].ModelID == top.ModelID {
			topSnap = rb.Models[i].Latest()
			break
		}
	}

	effRep := evaluateEffortAxis(runs, topSnap, top.DisplayName)

	var mixRep *MixtureReport
	if len(runs) >= 4 && len(ranks) >= 2 {
		mixRep = e.detectMixturePool(runs, ranks)
	}

	famPost := 0.0
	famSiblings := 0
	for _, r := range ranks {
		if r.Family == top.Family && top.Family != "" {
			famPost += r.Posterior
			famSiblings++
		}
	}

	diag := &Diagnosis{
		TopModelID:         top.ModelID,
		TopDisplayName:     top.DisplayName,
		TopPosterior:       math.Round(top.Posterior*1000) / 1000,
		TopFamily:          top.Family,
		TopFamilyPosterior: math.Round(famPost*1000) / 1000,
		Conformity:         top.ConformityPValue,
		DriftZScore:        top.MahalanobisDrift,
		Candidates:         ranks,
		Effort:             effRep,
		Mixture:            mixRep,
	}
	if topSnap != nil {
		diag.BankSource = topSnap.Source
	}

	// Determine 4-state verdict
	switch {
	case mixRep != nil && mixRep.Detected:
		diag.Verdict = VerdictSpoofOrMixture
		diag.VerdictTitle = "疑似混用多个模型"
		diag.Headline = mixRep.Summary
	case top.ConformityPValue < 0.02 || top.MahalanobisDrift > 2.65:
		diag.Verdict = VerdictOutOfBankDrift
		diag.VerdictTitle = "不在已知模型库中（疑新模型或刚更新）"
		diag.Headline = fmt.Sprintf(
			"最接近 %s (%.1f%%)，但整体回答习惯偏离正常范围——可能是库里还没有的新模型、被套了很重的人设，或官方刚静默升级。",
			top.DisplayName, top.Posterior*100,
		)
	case effRep.Status == "SEVERE_DOWNGRADE" || effRep.Status == "REDUCED_EFFORT":
		diag.Verdict = VerdictDegradedEffort
		diag.VerdictTitle = "像是真身，但动脑能力变弱（疑被降智）"
		diag.Headline = fmt.Sprintf(
			"回答习惯像 %s (%.1f%%)，但现场动脑测试仅 %.0f 分（正常约 %.0f 分）——疑似被调低了思考深度。",
			top.DisplayName, top.Posterior*100, effRep.EffortIndex, effRep.ExpectedBaseline,
		)
	default:
		diag.Verdict = VerdictVerifiedMatch
		diag.VerdictTitle = "特征吻合 · 状态正常"
		if famSiblings >= 2 && (famPost-top.Posterior) >= 0.08 {
			diag.Headline = fmt.Sprintf(
				"大概率属于 %s 家族 (%.0f%%)，其中最像 %s (%.1f%%)，现场动脑测试 %.0f 分，状态正常。",
				strings.ToUpper(top.Family), famPost*100, top.DisplayName, top.Posterior*100, effRep.EffortIndex,
			)
		} else {
			diag.Headline = fmt.Sprintf(
				"回答习惯与 %s 高度吻合 (%.1f%%)，现场动脑测试 %.0f 分，表现正常。",
				top.DisplayName, top.Posterior*100, effRep.EffortIndex,
			)
		}
	}

	if len(runs) == 1 && runs[0].Numeric.ValidCount < 16 {
		diag.Notes = append(diag.Notes, fmt.Sprintf("这次只成功提取到 %d/24 道题的答案，建议新开对话重测一轮结果会更稳。", runs[0].Numeric.ValidCount))
	}
	if diag.BankSource == "bootstrap-calibrated" {
		diag.Notes = append(diag.Notes, "该候选模型目前使用的是参考先验数据，尚未经过官方实测采集。")
	}
	return diag
}

// CompareCanary cross-checks a public Bare probe against a camouflaged Stealth probe to expose gateway regex spoofing.
func (e *Engine) CompareCanary(bareFeat, stealthFeat *extract.ExtractedFeatures) *Diagnosis {
	dBare := e.Evaluate(bareFeat)
	dStealth := e.Evaluate(stealthFeat)

	rep := &CanaryDiffReport{
		Checked:      true,
		BareTopModel: dBare.TopDisplayName,
		BareProb:     dBare.TopPosterior,
		StealthTop:   dStealth.TopDisplayName,
		StealthProb:  dStealth.TopPosterior,
	}

	// Spoofing is flagged when bare hits a higher-tier / different-family model whose model or family posterior collapses (>2.2x drop) under the camouflaged probe
	bareTier := tierRank(dBare.Candidates[0].Tier)
	stealthTier := tierRank(dStealth.Candidates[0].Tier)
	bareFam := dBare.Candidates[0].Family

	stealthProbOfBareTop := 0.01
	bareFamProb := 0.0
	stealthFamProb := 0.01
	for _, c := range dBare.Candidates {
		if c.Family == bareFam {
			bareFamProb += c.Posterior
		}
	}
	swam := 0.0
	for _, c := range dStealth.Candidates {
		if c.ModelID == dBare.TopModelID && c.Posterior > stealthProbOfBareTop {
			stealthProbOfBareTop = c.Posterior
		}
		if c.Family == bareFam {
			swam += c.Posterior
		}
	}
	if swam > stealthFamProb {
		stealthFamProb = swam
	}

	minTopProb := math.Max(0.18, 1.8/float64(maxOne(len(e.Bank.Models))))
	modelCollapse := (dBare.TopPosterior / stealthProbOfBareTop) >= 2.2
	familyCollapse := bareFamProb >= 0.42 && (bareFamProb/stealthFamProb) >= 2.2
	diffModel := dBare.TopModelID != dStealth.TopModelID &&
		dBare.TopPosterior >= minTopProb &&
		dStealth.TopPosterior >= minTopProb &&
		(modelCollapse || familyCollapse)

	if diffModel && (bareTier > stealthTier || bareFam != dStealth.Candidates[0].Family || (dBare.Effort.EffortIndex-dStealth.Effort.EffortIndex) >= 30) {
		rep.SpoofSuspected = true
		rep.Summary = fmt.Sprintf(
			"疑似防测作弊：直接问测试题像 [%s %.0f%%]，换种日常问法就露馅变成了 [%s %.0f%%]，接口可能对常见测试题做了特殊放行！",
			dBare.TopDisplayName, dBare.TopPosterior*100, dStealth.TopDisplayName, dStealth.TopPosterior*100,
		)
		dStealth.Canary = rep
		dStealth.Verdict = VerdictSpoofOrMixture
		dStealth.VerdictTitle = "疑似防测作弊（换种问法就露馅）"
		dStealth.Headline = rep.Summary
		return dStealth
	}

	rep.Summary = fmt.Sprintf(
		"两种问法表现一致：常规题 [%s %.0f%%] vs 日常伪装题 [%s %.0f%%]，未发现针对测试题的作弊放行。",
		dBare.TopDisplayName, dBare.TopPosterior*100, dStealth.TopDisplayName, dStealth.TopPosterior*100,
	)
	dStealth.Canary = rep
	return dStealth
}

func tierRank(tier string) int {
	switch tier {
	case "frontier-reasoning":
		return 3
	case "balanced-pro", "open-weights":
		return 2
	case "fast-lite":
		return 1
	default:
		return 2
	}
}

func maxOne(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

func conformalPValue(maha float64, sortedQuantiles []float64) float64 {
	n := len(sortedQuantiles)
	if n == 0 {
		// Parametric half-normal fallback
		p := math.Erfc(maha / math.Sqrt2)
		if p < 0.001 {
			return 0.001
		}
		return p
	}
	// Count how many reference distances are >= maha
	idx := sort.SearchFloat64s(sortedQuantiles, maha)
	ge := n - idx
	return float64(1+ge) / float64(n+1)
}

func evaluateEffortAxis(runs []*extract.ExtractedFeatures, snap *bank.ModelSnapshot, modelName string) EffortReport {
	tot := 0.0
	cnt := 0
	for _, r := range runs {
		if r.Effort.EvaluatedOK > 0 {
			tot += r.Effort.TrapScore
			cnt++
		}
	}
	baseline := 88.0
	if snap != nil && snap.TrapScoreMean > 0 {
		baseline = snap.TrapScoreMean
	}
	if cnt == 0 {
		return EffortReport{
			EffortIndex:      0,
			ExpectedBaseline: baseline,
			Status:           "UNGRADED",
			Summary:          "回复里没有包含动脑测试题的答案，本次只评估了回答习惯。",
		}
	}
	avg := math.Round((tot/float64(cnt))*10) / 10
	delta := math.Round((avg-baseline)*10) / 10

	status := "FULL_EFFORT"
	summary := fmt.Sprintf("现场动脑测试拿了 %.0f/100 分（%s 正常约 %.0f 分），思考能力正常。", avg, modelName, baseline)
	if baseline >= 75.0 && delta <= -35.0 {
		status = "SEVERE_DOWNGRADE"
		summary = fmt.Sprintf("现场动脑测试仅 %.0f/100 分（远低于 %s 正常的 %.0f 分），高度疑似被关闭深度思考或被降智。", avg, modelName, baseline)
	} else if baseline >= 75.0 && delta <= -20.0 {
		status = "REDUCED_EFFORT"
		summary = fmt.Sprintf("现场动脑测试只有 %.0f/100 分（低于 %s 正常的 %.0f 分），可能被调低了思考深度，建议多测一轮。", avg, modelName, baseline)
	}
	return EffortReport{
		EffortIndex:      avg,
		ExpectedBaseline: baseline,
		EffortDelta:      delta,
		Status:           status,
		Summary:          summary,
	}
}

func (e *Engine) detectMixturePool(runs []*extract.ExtractedFeatures, ranks []CandidateRank) *MixtureReport {
	// Collect per-run log-likelihoods for Top-5 candidate models
	topK := 5
	if len(ranks) < topK {
		topK = len(ranks)
	}
	rb := e.Bank
	w := rb.Weights
	tau := rb.Temperature
	if tau <= 0.02 {
		tau = 0.25
	}

	candProfs := make([]*bank.ModelProfile, topK)
	for c := 0; c < topK; c++ {
		for i := range rb.Models {
			if rb.Models[i].ModelID == ranks[c].ModelID {
				candProfs[c] = &rb.Models[i]
				break
			}
		}
	}

	// Normalized per-run likelihood matrix L[r][c]
	R := len(runs)
	runLogL := make([][]float64, R)
	for r := 0; r < R; r++ {
		runLogL[r] = make([]float64, topK)
		maxL := -1e18
		for c := 0; c < topK; c++ {
			d := rb.ComputeViewDiscrepancies(candProfs[c].Latest(), runs[r])
			s := -(w.Entity*d[0] + w.Quantile*d[1] + w.LastDigit*d[2] + w.Numerics*d[3] + w.Code*d[4]) / tau
			runLogL[r][c] = s
			if s > maxL {
				maxL = s
			}
		}
		// Normalize per-run across topK so logL represents proper discrete likelihood over candidates
		sumE := 0.0
		for c := 0; c < topK; c++ {
			sumE += math.Exp(runLogL[r][c] - maxL)
		}
		logZ := maxL + math.Log(sumE)
		for c := 0; c < topK; c++ {
			runLogL[r][c] -= logZ
		}
	}

	bestPureLL := -1e18
	for c := 0; c < topK; c++ {
		s := 0.0
		for r := 0; r < R; r++ {
			s += runLogL[r][c]
		}
		if s > bestPureLL {
			bestPureLL = s
		}
	}

	bestMixLL := bestPureLL
	bestA, bestB := 0, 1
	bestPi := 1.0

	for a := 0; a < topK; a++ {
		for bIdx := a + 1; bIdx < topK; bIdx++ {
			for step := 15; step <= 85; step += 5 {
				pi := float64(step) / 100.0
				ll := 0.0
				for r := 0; r < R; r++ {
					pa := math.Exp(runLogL[r][a])
					pb := math.Exp(runLogL[r][bIdx])
					mix := pi*pa + (1.0-pi)*pb
					if mix < 1e-12 {
						mix = 1e-12
					}
					ll += math.Log(mix)
				}
				if ll > bestMixLL {
					bestMixLL = ll
					bestA, bestB = a, bIdx
					bestPi = pi
				}
			}
		}
	}

	deltaBIC := 2.0*(bestMixLL-bestPureLL) - math.Log(float64(R))
	if deltaBIC > 4.5 && bestPi >= 0.15 && bestPi <= 0.85 {
		return &MixtureReport{
			Detected:   true,
			ModelA:     candProfs[bestA].ModelID,
			ModelAName: candProfs[bestA].DisplayName,
			WeightA:    bestPi,
			ModelB:     candProfs[bestB].ModelID,
			ModelBName: candProfs[bestB].DisplayName,
			WeightB:    math.Round((1.0-bestPi)*100) / 100,
			DeltaBIC:   math.Round(deltaBIC*100) / 100,
			Summary: fmt.Sprintf(
				"检测到回答风格在多个模型间来回切换：约 %.0f%% 像 [%s]，约 %.0f%% 像 [%s]，后台疑似混池分发。",
				bestPi*100, candProfs[bestA].DisplayName, (1.0-bestPi)*100, candProfs[bestB].DisplayName,
			),
		}
	}
	return &MixtureReport{Detected: false, DeltaBIC: math.Round(deltaBIC*100) / 100}
}
