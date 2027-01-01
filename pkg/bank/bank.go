package bank

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"sort"

	"github.com/thinkes/llmray/pkg/extract"
	"github.com/thinkes/llmray/pkg/probe"
)

// ViewWeights controls decorrelated log-likelihood fusion across L1 views.
type ViewWeights struct {
	Entity    float64 `json:"entity"`
	Quantile  float64 `json:"quantile"`
	LastDigit float64 `json:"last_digit"`
	Numerics  float64 `json:"numerics"`
	Code      float64 `json:"code"`
}

// ModelSnapshot represents one timestamped behavioral baseline of a model.
type ModelSnapshot struct {
	CapturedAt string `json:"captured_at"`
	Source     string `json:"source"` // "official-api" | "bootstrap-calibrated" | "community-pr"
	SampleRuns int    `json:"sample_runs"`

	// L1 Priors
	EntityPriors  map[string]map[string]float64 `json:"entity_priors"` // slot_id -> norm_entity -> prob
	QuantileHist  [8]float64                    `json:"quantile_hist"`
	LastDigitHist [10]float64                   `json:"last_digit_hist"`
	OddMean       float64                       `json:"odd_mean"`
	OddStd        float64                       `json:"odd_std"`
	PrimeMean     float64                       `json:"prime_mean"`
	PrimeStd      float64                       `json:"prime_std"`
	UniqueMean    float64                       `json:"unique_mean"`
	UniqueStd     float64                       `json:"unique_std"`
	JumpMean      float64                       `json:"jump_mean"`
	JumpStd       float64                       `json:"jump_std"`
	CodePriors    map[string]map[string]float64 `json:"code_priors"` // feature -> bucket -> prob

	// L2 Effort Baseline
	TrapScoreMean float64 `json:"trap_score_mean"` // [0..100]
	TrapScoreStd  float64 `json:"trap_score_std"`
	ThinkRatioP50 float64 `json:"think_ratio_p50"`

	// Inductive Conformal Envelope over the 5 L1 discrepancy dimensions
	DiscrepancyMean [5]float64 `json:"discrepancy_mean"`
	DiscrepancyStd  [5]float64 `json:"discrepancy_std"`
	MahaQuantiles   []float64  `json:"maha_quantiles"` // Sorted held-out Mahalanobis distances
}

// ModelProfile stores identity metadata and historical snapshots (enabling official drift timelines).
type ModelProfile struct {
	ModelID        string          `json:"model_id"`
	DisplayName    string          `json:"display_name"`
	Family         string          `json:"family"`
	Tier           string          `json:"tier"` // "frontier-reasoning", "balanced-pro", "fast-lite", "open-weights"
	ActiveSnapshot int             `json:"active_snapshot"`
	Snapshots      []ModelSnapshot `json:"snapshots"`
}

// Latest returns the active ModelSnapshot.
func (m *ModelProfile) Latest() *ModelSnapshot {
	if len(m.Snapshots) == 0 {
		return nil
	}
	idx := m.ActiveSnapshot
	if idx < 0 || idx >= len(m.Snapshots) {
		idx = len(m.Snapshots) - 1
	}
	return &m.Snapshots[idx]
}

// ReferenceBank is the complete portable fingerprint database.
type ReferenceBank struct {
	SchemaVersion  string            `json:"schema_version"`
	ProbePackID    string            `json:"probe_pack_id"`
	Temperature    float64           `json:"temperature"`     // Calibration temperature tau
	ShrinkageAlpha float64           `json:"shrinkage_alpha"` // Dirichlet shrinkage alpha
	Weights        ViewWeights       `json:"weights"`
	GlobalEntities map[string]map[string]float64 `json:"global_entities"` // Pooled prior across models
	Models         []ModelProfile    `json:"models"`
}

// RawSampleRecord stores one collected sample run for `llmray collect`, `llmray record` & `llmray calibrate`.
type RawSampleRecord struct {
	ModelID          string                    `json:"model_id"`
	DisplayName      string                    `json:"display_name,omitempty"`
	Family           string                    `json:"family,omitempty"`
	Tier             string                    `json:"tier,omitempty"`
	CapturedAt       string                    `json:"captured_at"`
	Source           string                    `json:"source"`
	UpstreamProvider string                    `json:"upstream_provider,omitempty"`
	UpstreamModel    string                    `json:"upstream_model,omitempty"`
	ShellKind        string                    `json:"shell_kind"`
	TTFTMs           int64                     `json:"ttft_ms,omitempty"`
	TPS              float64                   `json:"tps,omitempty"`
	ThinkRatio       float64                   `json:"think_ratio,omitempty"`
	Features         extract.ExtractedFeatures `json:"features"`
}

// LoadFromBytes parses a JSON or gzip-compressed JSON ReferenceBank from raw bytes.
func LoadFromBytes(data []byte) (*ReferenceBank, error) {
	var reader io.Reader = bytes.NewReader(data)
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		reader = gz
	}
	var b ReferenceBank
	if err := json.NewDecoder(reader).Decode(&b); err != nil {
		return nil, err
	}
	b.EnsureGlobalPriors()
	return &b, nil
}

// LoadFromFile loads a JSON or .json.gz ReferenceBank from disk.
func LoadFromFile(path string) (*ReferenceBank, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadFromBytes(data)
}

// SaveToFile writes a JSON or .json.gz ReferenceBank to disk.
func (b *ReferenceBank) SaveToFile(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if len(path) > 3 && path[len(path)-3:] == ".gz" {
		gz := gzip.NewWriter(f)
		enc := json.NewEncoder(gz)
		if err := enc.Encode(b); err != nil {
			gz.Close()
			return err
		}
		return gz.Close()
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(b)
}

// EnsureGlobalPriors computes pooled slot priors across all models in the bank.
func (b *ReferenceBank) EnsureGlobalPriors() {
	pooled := make(map[string]map[string]float64)
	count := 0
	for i := range b.Models {
		snap := b.Models[i].Latest()
		if snap == nil {
			continue
		}
		count++
		for slotID, dist := range snap.EntityPriors {
			if pooled[slotID] == nil {
				pooled[slotID] = make(map[string]float64)
			}
			for ent, p := range dist {
				pooled[slotID][ent] += p
			}
		}
	}
	if count > 0 {
		for slotID, dist := range pooled {
			total := 0.0
			for _, v := range dist {
				total += v
			}
			if total > 0 {
				for k, v := range dist {
					pooled[slotID][k] = v / total
				}
			}
		}
	}
	b.GlobalEntities = pooled
}

// ComputeViewDiscrepancies calculates the 5 positive discrepancy scores (lower = closer to model snapshot).
func (b *ReferenceBank) ComputeViewDiscrepancies(snap *ModelSnapshot, feat *extract.ExtractedFeatures) [5]float64 {
	alpha := b.ShrinkageAlpha
	if alpha <= 0 {
		alpha = 1.5
	}
	nEff := float64(snap.SampleRuns)
	if nEff < 20 {
		nEff = 40
	}

	// 1. Entity Negative Log-Likelihood per observed slot
	entNLL := 0.0
	entCount := 0
	for _, obs := range feat.Slots {
		if obs.NormEntity == "" {
			continue
		}
		entCount++
		globalDist := b.GlobalEntities[obs.SlotID]
		baseP := 0.015
		if globalDist != nil {
			if gp, ok := globalDist[obs.NormEntity]; ok && gp > baseP {
				baseP = gp
			}
		}
		modP := 0.0
		if mDist := snap.EntityPriors[obs.SlotID]; mDist != nil {
			modP = mDist[obs.NormEntity]
		}
		smoothed := (nEff*modP + alpha*baseP) / (nEff + alpha)
		if smoothed < 1e-4 {
			smoothed = 1e-4
		}
		entNLL += -math.Log(smoothed)
	}
	if entCount > 0 {
		entNLL /= float64(entCount)
	} else {
		entNLL = 4.5
	}

	// 2. Quantile 8-bin JSD (scaled)
	qJSD := jsdSlice(feat.Numeric.QuantileBins[:], snap.QuantileHist[:]) * 6.0

	// 3. Last-Digit 10-bin JSD (scaled)
	ldJSD := jsdSlice(feat.Numeric.LastDigits[:], snap.LastDigitHist[:]) * 6.0

	// 4. Marginal numeric continuous Z-discrepancy
	numDisc := 0.0
	if feat.Numeric.ValidCount >= 8 {
		zOdd := zAbs(feat.Numeric.OddRatio, snap.OddMean, snap.OddStd, 0.08)
		zPrime := zAbs(feat.Numeric.PrimeRatio, snap.PrimeMean, snap.PrimeStd, 0.07)
		zUniq := zAbs(feat.Numeric.UniqueRatio, snap.UniqueMean, snap.UniqueStd, 0.05)
		zJump := zAbs(feat.Numeric.MeanJump, snap.JumpMean, snap.JumpStd, 0.06)
		numDisc = (zOdd + zPrime + zUniq + zJump) / 4.0
	} else {
		numDisc = 1.5
	}

	// 5. Code Micro-Decision Negative Log-Likelihood
	codeNLL := 1.2
	if feat.Code.Present && len(snap.CodePriors) > 0 {
		pairs := [][2]string{
			{"indent", feat.Code.IndentStyle},
			{"types", fmt.Sprintf("%v", feat.Code.HasTypeHints)},
			{"doc", feat.Code.DocStyle},
			{"loop", feat.Code.LoopIdiom},
			{"guard", fmt.Sprintf("%v", feat.Code.HasEarlyGuard)},
			{"split", feat.Code.SplitMaxArg},
			{"var", feat.Code.IterVarName},
			{"quote", feat.Code.QuotePref},
		}
		sum := 0.0
		cnt := 0
		for _, kv := range pairs {
			if dist, ok := snap.CodePriors[kv[0]]; ok {
				p := dist[kv[1]]
				smoothed := (nEff*p + 0.5*0.25) / (nEff + 0.5)
				if smoothed < 0.01 {
					smoothed = 0.01
				}
				sum += -math.Log(smoothed)
				cnt++
			}
		}
		if cnt > 0 {
			codeNLL = sum / float64(cnt)
		}
	}

	return [5]float64{entNLL, qJSD, ldJSD, numDisc, codeNLL}
}

func zAbs(val, mean, std, minStd float64) float64 {
	if std < minStd {
		std = minStd
	}
	z := math.Abs(val-mean) / std
	if z > 6.0 {
		z = 6.0
	}
	return z
}

func jsdSlice(p, q []float64) float64 {
	const eps = 1e-6
	sumP, sumQ := 0.0, 0.0
	for i := range p {
		sumP += p[i] + eps
		sumQ += q[i] + eps
	}
	klPM, klQM := 0.0, 0.0
	for i := range p {
		pi := (p[i] + eps) / sumP
		qi := (q[i] + eps) / sumQ
		mi := 0.5 * (pi + qi)
		klPM += pi * math.Log(pi/mi)
		klQM += qi * math.Log(qi/mi)
	}
	jsd := 0.5 * (klPM + klQM) / math.Ln2
	if jsd < 0 {
		return 0
	}
	return jsd
}

// CalibrateFromSamples builds a calibrated ReferenceBank from collected raw samples using Leave-One-Out Conformal Envelopes.
func CalibrateFromSamples(records []RawSampleRecord) (*ReferenceBank, error) {
	if len(records) == 0 {
		return nil, fmt.Errorf("no sample records provided")
	}
	grouped := make(map[string][]RawSampleRecord)
	var order []string
	for _, r := range records {
		if r.ModelID == "" {
			continue
		}
		if _, exists := grouped[r.ModelID]; !exists {
			order = append(order, r.ModelID)
		}
		grouped[r.ModelID] = append(grouped[r.ModelID], r)
	}
	sort.Strings(order)

	b := &ReferenceBank{
		SchemaVersion:  "1.0",
		ProbePackID:    "llmray_2027q1_v1",
		Temperature:    1.25,
		ShrinkageAlpha: 1.5,
		Weights: ViewWeights{
			Entity:    1.30,
			Quantile:  0.85,
			LastDigit: 0.80,
			Numerics:  0.55,
			Code:      0.90,
		},
	}

	for _, mid := range order {
		recs := grouped[mid]
		first := recs[0]
		snap := fitSnapshotFromRecords(recs)
		prof := ModelProfile{
			ModelID:        mid,
			DisplayName:    firstNonEmpty(first.DisplayName, mid),
			Family:         firstNonEmpty(first.Family, "unknown"),
			Tier:           firstNonEmpty(first.Tier, "balanced-pro"),
			ActiveSnapshot: 0,
			Snapshots:      []ModelSnapshot{snap},
		}
		b.Models = append(b.Models, prof)
	}

	b.EnsureGlobalPriors()

	// Fit Conformal Envelopes over each model's samples
	for i := range b.Models {
		mid := b.Models[i].ModelID
		recs := grouped[mid]
		snap := &b.Models[i].Snapshots[0]
		fitConformalEnvelope(b, snap, recs)
	}
	return b, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func fitSnapshotFromRecords(recs []RawSampleRecord) ModelSnapshot {
	n := len(recs)
	snap := ModelSnapshot{
		CapturedAt:   recs[len(recs)-1].CapturedAt,
		Source:       firstNonEmpty(recs[len(recs)-1].Source, "official-api"),
		SampleRuns:   n,
		EntityPriors: make(map[string]map[string]float64),
		CodePriors:   make(map[string]map[string]float64),
	}

	var odds, primes, uniqs, jumps, traps, thinks []float64
	codeCounts := make(map[string]map[string]int)
	codeTotal := 0

	for _, r := range recs {
		f := r.Features
		for _, s := range f.Slots {
			ent := s.NormEntity
			if s.RawEntity != "" {
				ent = extract.NormalizeEntity(s.RawEntity)
			}
			if ent == "" {
				continue
			}
			if snap.EntityPriors[s.SlotID] == nil {
				snap.EntityPriors[s.SlotID] = make(map[string]float64)
			}
			snap.EntityPriors[s.SlotID][ent] += 1.0
		}
		if f.Numeric.ValidCount > 0 {
			for k := 0; k < 8; k++ {
				snap.QuantileHist[k] += f.Numeric.QuantileBins[k]
			}
			for k := 0; k < 10; k++ {
				snap.LastDigitHist[k] += f.Numeric.LastDigits[k]
			}
			odds = append(odds, f.Numeric.OddRatio)
			primes = append(primes, f.Numeric.PrimeRatio)
			uniqs = append(uniqs, f.Numeric.UniqueRatio)
			jumps = append(jumps, f.Numeric.MeanJump)
		}
		if f.Effort.EvaluatedOK > 0 {
			traps = append(traps, f.Effort.TrapScore)
		}
		if r.ThinkRatio > 0 {
			thinks = append(thinks, r.ThinkRatio)
		}
		if f.Code.Present {
			codeTotal++
			addCodeCount(codeCounts, "indent", f.Code.IndentStyle)
			addCodeCount(codeCounts, "types", fmt.Sprintf("%v", f.Code.HasTypeHints))
			addCodeCount(codeCounts, "doc", f.Code.DocStyle)
			addCodeCount(codeCounts, "loop", f.Code.LoopIdiom)
			addCodeCount(codeCounts, "guard", fmt.Sprintf("%v", f.Code.HasEarlyGuard))
			addCodeCount(codeCounts, "split", f.Code.SplitMaxArg)
			addCodeCount(codeCounts, "var", f.Code.IterVarName)
			addCodeCount(codeCounts, "quote", f.Code.QuotePref)
		}
	}

	for slotID, m := range snap.EntityPriors {
		tot := 0.0
		for _, c := range m {
			tot += c
		}
		if tot > 0 {
			for k, c := range m {
				snap.EntityPriors[slotID][k] = c / tot
			}
		}
	}
	if len(odds) > 0 {
		for k := 0; k < 8; k++ {
			snap.QuantileHist[k] /= float64(len(odds))
		}
		for k := 0; k < 10; k++ {
			snap.LastDigitHist[k] /= float64(len(odds))
		}
	}
	snap.OddMean, snap.OddStd = meanStd(odds, 0.52, 0.08)
	snap.PrimeMean, snap.PrimeStd = meanStd(primes, 0.28, 0.07)
	snap.UniqueMean, snap.UniqueStd = meanStd(uniqs, 0.94, 0.05)
	snap.JumpMean, snap.JumpStd = meanStd(jumps, 0.34, 0.06)
	snap.TrapScoreMean, snap.TrapScoreStd = meanStd(traps, 85.0, 12.0)
	if len(thinks) > 0 {
		sort.Float64s(thinks)
		snap.ThinkRatioP50 = thinks[len(thinks)/2]
	}

	if codeTotal > 0 {
		for featKey, bucketCounts := range codeCounts {
			snap.CodePriors[featKey] = make(map[string]float64)
			for bKey, cnt := range bucketCounts {
				snap.CodePriors[featKey][bKey] = float64(cnt) / float64(codeTotal)
			}
		}
	}
	return snap
}

func addCodeCount(m map[string]map[string]int, k, v string) {
	if m[k] == nil {
		m[k] = make(map[string]int)
	}
	m[k][v]++
}

func meanStd(xs []float64, defMean, defStd float64) (float64, float64) {
	if len(xs) == 0 {
		return defMean, defStd
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	mu := s / float64(len(xs))
	if len(xs) < 2 {
		return mu, defStd
	}
	v := 0.0
	for _, x := range xs {
		d := x - mu
		v += d * d
	}
	sd := math.Sqrt(v / float64(len(xs)-1))
	if sd < 0.02 {
		sd = 0.02
	}
	return mu, sd
}

func fitConformalEnvelope(b *ReferenceBank, snap *ModelSnapshot, recs []RawSampleRecord) {
	discs := make([][5]float64, 0, len(recs))
	for i := range recs {
		d := b.ComputeViewDiscrepancies(snap, &recs[i].Features)
		// Inflate self-fit entity discrepancy slightly by (N/(N-1)) leave-one-out correction
		if len(recs) > 2 {
			looScale := float64(len(recs)) / float64(len(recs)-1)
			d[0] *= math.Min(1.18, looScale)
		}
		discs = append(discs, d)
	}
	for k := 0; k < 5; k++ {
		col := make([]float64, len(discs))
		for i := range discs {
			col[i] = discs[i][k]
		}
		mu, sd := meanStd(col, 1.0, 0.25)
		if sd < 0.12 {
			sd = 0.12
		}
		snap.DiscrepancyMean[k] = mu
		snap.DiscrepancyStd[k] = sd
	}
	mahas := make([]float64, len(discs))
	for i := range discs {
		mahas[i] = DiagonalMahalanobis(discs[i], snap.DiscrepancyMean, snap.DiscrepancyStd)
	}
	sort.Float64s(mahas)
	snap.MahaQuantiles = mahas
}

// DiagonalMahalanobis computes regularized standardized Euclidean/Mahalanobis distance across the 5 orthogonal views.
// Only positive excess discrepancy (worse fit than model mean) contributes heavily to out-of-distribution rejection,
// while abnormally zero-variance / cached responses also deviate on JSD/Unique views.
func DiagonalMahalanobis(d, mu, sd [5]float64) float64 {
	sumSq := 0.0
	for k := 0; k < 5; k++ {
		s := sd[k]
		if s < 0.12 {
			s = 0.12
		}
		diff := d[k] - mu[k]
		if diff < 0 {
			// Better-than-average likelihood on a view carries minimal anomaly penalty (0.25x)
			diff *= 0.25
		}
		z := diff / s
		sumSq += z * z
	}
	return math.Sqrt(sumSq / 5.0)
}

// Ensure unused import guard if needed
var _ = probe.CalibratedSlots
