package bank

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"

	"github.com/thinkes/llmray/pkg/extract"
)

// FeatureShift highlights one concrete behavioral change between two clusters or snapshots.
type FeatureShift struct {
	Feature string  `json:"feature"` // e.g. "S10 (terminal_emulators)" or "code.loop"
	GroupA  string  `json:"group_a"` // Dominant value & share in A
	GroupB  string  `json:"group_b"` // Dominant value & share in B
	Score   float64 `json:"score"`   // Divergence in [0, 1]
}

// PurityReport summarizes whether a single collected sample batch appears homogeneous (single model)
// or bimodal (contaminated by an A/B rollout / canary split such as neon -> neon2).
type PurityReport struct {
	ModelID            string         `json:"model_id"`
	SampleCount        int            `json:"sample_count"`
	Status             string         `json:"status"` // "PURE", "MIXED_SUSPECTED", "INSUFFICIENT_SAMPLES"
	MixedDetected      bool           `json:"mixed_detected"`
	Silhouette         float64        `json:"silhouette"`
	NullSilhouetteMean float64        `json:"null_silhouette_mean"`
	SeparationZ        float64        `json:"separation_z"`
	PValue             float64        `json:"p_value"`
	ClusterASize       int            `json:"cluster_a_size"`
	ClusterBSize       int            `json:"cluster_b_size"`
	ClusterAShare      float64        `json:"cluster_a_share"`
	ClusterBShare      float64        `json:"cluster_b_share"`
	ClusterAIndices    []int          `json:"cluster_a_indices,omitempty"`
	ClusterBIndices    []int          `json:"cluster_b_indices,omitempty"`
	TopDivergent       []FeatureShift `json:"top_divergent,omitempty"`
	Summary            string         `json:"summary"`
}

// DriftReport compares two snapshots or two collected record batches (e.g. Week 1 vs Week 2)
// to detect silent backend upgrades or model swaps.
type DriftReport struct {
	BaseLabel      string         `json:"base_label"`
	TargetLabel    string         `json:"target_label"`
	BaseSamples    int            `json:"base_samples"`
	TargetSamples  int            `json:"target_samples"`
	Status         string         `json:"status"` // "STABLE", "MINOR_DRIFT", "SIGNIFICANT_DRIFT"
	DriftDetected  bool           `json:"drift_detected"`
	CompositeScore float64        `json:"composite_score"` // Weighted multi-view divergence in [0, 1+]
	EntityJSD      float64        `json:"entity_jsd"`
	CodeJSD        float64        `json:"code_jsd"`
	NumericJSD     float64        `json:"numeric_jsd"`
	EffortDelta    float64        `json:"effort_delta"` // TargetTrapMean - BaseTrapMean
	PValue         float64        `json:"p_value"`      // Exact permutation p-value when raw batches are provided (-1 if snapshot-only)
	TopShifts      []FeatureShift `json:"top_shifts,omitempty"`
	Summary        string         `json:"summary"`
}

// CalibrateOptions controls multi-snapshot retention, bank merging, and rollout purity gating.
type CalibrateOptions struct {
	GroupByDate bool           // Preserve separate chronological snapshots per CapturedAt date
	MergeWith   *ReferenceBank // Optional base bank to merge calibrated models into (overrides matching ModelID)
	CheckPurity bool           // Run A/B rollout bimodality check on every calibrated batch
}

// CalibrationSummary captures diagnostics emitted during calibration.
type CalibrationSummary struct {
	Bank           *ReferenceBank `json:"-"`
	TotalRecords   int            `json:"total_records"`
	ModelsUpdated  int            `json:"models_updated"`
	SnapshotsBuilt int            `json:"snapshots_built"`
	PurityReports  []PurityReport `json:"purity_reports,omitempty"`
	SnapshotDrifts []DriftReport  `json:"snapshot_drifts,omitempty"`
}

// CalibrateFromSamplesWithOptions builds or updates a ReferenceBank with optional multi-snapshot retention,
// base-bank merging, A/B rollout purity auditing, and cross-period snapshot drift reporting.
func CalibrateFromSamplesWithOptions(records []RawSampleRecord, opts CalibrateOptions) (*CalibrationSummary, error) {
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
	if len(order) == 0 {
		return nil, fmt.Errorf("no valid sample records with model_id provided")
	}
	sort.Strings(order)

	var b *ReferenceBank
	if opts.MergeWith != nil {
		b = cloneBank(opts.MergeWith)
	} else {
		b = &ReferenceBank{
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
	}

	existingIdx := make(map[string]int, len(b.Models))
	for i := range b.Models {
		existingIdx[b.Models[i].ModelID] = i
	}

	summary := &CalibrationSummary{
		Bank:         b,
		TotalRecords: len(records),
	}

	// Track raw batches corresponding to each newly built snapshot so conformal envelopes can be fit after global priors are updated.
	type pendingFit struct {
		modelID string
		snapIdx int
		recs    []RawSampleRecord
	}
	var fits []pendingFit

	for _, mid := range order {
		recs := grouped[mid]
		first := recs[0]

		var batches [][]RawSampleRecord
		if opts.GroupByDate {
			batches = splitRecordsByDate(recs)
		} else {
			batches = [][]RawSampleRecord{recs}
		}

		var builtSnaps []ModelSnapshot
		for _, batch := range batches {
			if opts.CheckPurity {
				pr := AnalyzeBatchPurity(batch)
				if opts.GroupByDate && batch[0].CapturedAt != "" {
					pr.ModelID = mid + "@" + batch[0].CapturedAt
				}
				summary.PurityReports = append(summary.PurityReports, pr)
			}
			snap := fitSnapshotFromRecords(batch)
			builtSnaps = append(builtSnaps, snap)
		}

		// Compare consecutive chronological batches for silent version drift
		for k := 1; k < len(batches); k++ {
			dr := CompareRecordBatches(
				mid+"@"+firstNonEmpty(batches[k-1][0].CapturedAt, "prev"),
				batches[k-1],
				mid+"@"+firstNonEmpty(batches[k][0].CapturedAt, "curr"),
				batches[k],
			)
			summary.SnapshotDrifts = append(summary.SnapshotDrifts, dr)
		}

		if idx, ok := existingIdx[mid]; ok {
			prof := &b.Models[idx]
			if first.DisplayName != "" {
				prof.DisplayName = first.DisplayName
			}
			if first.Family != "" && first.Family != "unknown" {
				prof.Family = first.Family
			}
			if first.Tier != "" {
				prof.Tier = first.Tier
			}
			// If existing model only had a bootstrap-calibrated placeholder, replace it; otherwise append new dated snapshots.
			if len(prof.Snapshots) == 1 && prof.Snapshots[0].Source == "bootstrap-calibrated" {
				prof.Snapshots = builtSnaps
				for j := range builtSnaps {
					fits = append(fits, pendingFit{modelID: mid, snapIdx: j, recs: batches[j]})
				}
			} else if opts.GroupByDate {
				prevSnap := prof.Latest()
				if prevSnap != nil && len(builtSnaps) > 0 && prevSnap.CapturedAt != builtSnaps[0].CapturedAt {
					dr := CompareSnapshots(
						mid+"@"+firstNonEmpty(prevSnap.CapturedAt, "existing"),
						prevSnap,
						mid+"@"+firstNonEmpty(builtSnaps[0].CapturedAt, "new"),
						&builtSnaps[0],
					)
					summary.SnapshotDrifts = append(summary.SnapshotDrifts, dr)
				}
				baseOffset := len(prof.Snapshots)
				prof.Snapshots = append(prof.Snapshots, builtSnaps...)
				for j := range builtSnaps {
					fits = append(fits, pendingFit{modelID: mid, snapIdx: baseOffset + j, recs: batches[j]})
				}
			} else {
				prof.Snapshots = builtSnaps
				for j := range builtSnaps {
					fits = append(fits, pendingFit{modelID: mid, snapIdx: j, recs: batches[j]})
				}
			}
			prof.ActiveSnapshot = len(prof.Snapshots) - 1
		} else {
			prof := ModelProfile{
				ModelID:        mid,
				DisplayName:    firstNonEmpty(first.DisplayName, mid),
				Family:         firstNonEmpty(first.Family, "unknown"),
				Tier:           firstNonEmpty(first.Tier, "balanced-pro"),
				ActiveSnapshot: len(builtSnaps) - 1,
				Snapshots:      builtSnaps,
			}
			existingIdx[mid] = len(b.Models)
			b.Models = append(b.Models, prof)
			for j := range builtSnaps {
				fits = append(fits, pendingFit{modelID: mid, snapIdx: j, recs: batches[j]})
			}
		}

		summary.ModelsUpdated++
		summary.SnapshotsBuilt += len(builtSnaps)
	}

	b.EnsureGlobalPriors()

	for _, pf := range fits {
		idx := existingIdx[pf.modelID]
		fitConformalEnvelope(b, &b.Models[idx].Snapshots[pf.snapIdx], pf.recs)
	}

	// Calibrate Softmax temperature via Leave-One-Out Negative Log-Likelihood minimization
	if len(order) >= 2 && len(records) >= 10 {
		b.Temperature = fitOptimalTemperature(b, grouped, order)
	}

	return summary, nil
}

// fitOptimalTemperature performs Leave-One-Out NLL Temperature Scaling over all calibrated samples
// against the full bank so predicted posteriors are sharply calibrated rather than artificially flat.
func fitOptimalTemperature(b *ReferenceBank, grouped map[string][]RawSampleRecord, calibratedIDs []string) float64 {
	w := b.Weights
	nModels := len(b.Models)
	if nModels < 2 {
		return b.Temperature
	}
	modelIdx := make(map[string]int, nModels)
	for i, m := range b.Models {
		modelIdx[m.ModelID] = i
	}

	type scoredSample struct {
		trueIdx int
		scores  []float64
	}
	var allScored []scoredSample
	for _, mid := range calibratedIDs {
		tIdx, ok := modelIdx[mid]
		if !ok {
			continue
		}
		recs := grouped[mid]
		nRecs := len(recs)
		looScale := 1.0
		if nRecs > 2 {
			looScale = math.Min(1.22, float64(nRecs)/float64(nRecs-1))
		}
		for i := range recs {
			row := make([]float64, nModels)
			for mIdx := range b.Models {
				snap := b.Models[mIdx].Latest()
				if snap == nil {
					row[mIdx] = -1e9
					continue
				}
				d := b.ComputeViewDiscrepancies(snap, &recs[i].Features)
				if mIdx == tIdx {
					// Apply LOO inflation on own entity & code NLL to prevent optimistic self-fit bias
					d[0] *= looScale
					d[4] *= looScale
				}
				row[mIdx] = -(w.Entity*d[0] + w.Quantile*d[1] + w.LastDigit*d[2] + w.Numerics*d[3] + w.Code*d[4])
			}
			allScored = append(allScored, scoredSample{trueIdx: tIdx, scores: row})
		}
	}
	if len(allScored) < 10 {
		return b.Temperature
	}

	grid := []float64{0.12, 0.14, 0.16, 0.18, 0.20, 0.24, 0.28, 0.35, 0.45, 0.60, 0.80, 1.00, 1.25}
	bestTau := 0.20
	bestNLL := math.Inf(1)

	for _, tau := range grid {
		nll := 0.0
		for _, s := range allScored {
			maxL := -1e18
			for _, sc := range s.scores {
				if sc/tau > maxL {
					maxL = sc / tau
				}
			}
			sumExp := 0.0
			for _, sc := range s.scores {
				sumExp += math.Exp(sc/tau - maxL)
			}
			logProb := (s.scores[s.trueIdx]/tau - maxL) - math.Log(sumExp)
			nll += -logProb
		}
		nll /= float64(len(allScored))
		if nll < bestNLL {
			bestNLL = nll
			bestTau = tau
		}
	}
	return bestTau
}

func cloneBank(src *ReferenceBank) *ReferenceBank {
	out := *src
	out.Models = make([]ModelProfile, len(src.Models))
	for i, m := range src.Models {
		mc := m
		mc.Snapshots = append([]ModelSnapshot(nil), m.Snapshots...)
		out.Models[i] = mc
	}
	return &out
}

func splitRecordsByDate(recs []RawSampleRecord) [][]RawSampleRecord {
	byDate := make(map[string][]RawSampleRecord)
	var dates []string
	for _, r := range recs {
		d := firstNonEmpty(strings.TrimSpace(r.CapturedAt), "undated")
		if _, ok := byDate[d]; !ok {
			dates = append(dates, d)
		}
		byDate[d] = append(byDate[d], r)
	}
	sort.Strings(dates)
	out := make([][]RawSampleRecord, 0, len(dates))
	for _, d := range dates {
		out = append(out, byDate[d])
	}
	return out
}

// compactSample is a fast normalized view of one RawSampleRecord for clustering and permutation tests.
type compactSample struct {
	shell    string
	entities [24]string
	code     [8]string
	hasCode  bool
	qBins    [8]float64
	ldBins   [10]float64
	hasNum   bool
	odd      float64
	prime    float64
	jump     float64
	trap     float64
	hasTrap  bool
}

var canonicalSlotIDs = [24]string{
	"S01", "S02", "S03", "S04", "S05", "S06", "S07", "S08",
	"S09", "S10", "S11", "S12", "S13", "S14", "S15", "S16",
	"S17", "S18", "S19", "S20", "S21", "S22", "S23", "S24",
}

var canonicalCodeKeys = [8]string{
	"indent", "types", "doc", "loop", "guard", "split", "var", "quote",
}

func toCompactSample(f extract.ExtractedFeatures, shell string) compactSample {
	var cs compactSample
	cs.shell = shell
	slotIdx := make(map[string]int, 24)
	for i, id := range canonicalSlotIDs {
		slotIdx[id] = i
	}
	for _, s := range f.Slots {
		if idx, ok := slotIdx[s.SlotID]; ok {
			ent := s.NormEntity
			if s.RawEntity != "" {
				ent = extract.NormalizeEntity(s.RawEntity)
			}
			if ent != "" {
				cs.entities[idx] = ent
			}
		}
	}
	if f.Code.Present {
		cs.hasCode = true
		cs.code = [8]string{
			f.Code.IndentStyle,
			fmt.Sprintf("%v", f.Code.HasTypeHints),
			f.Code.DocStyle,
			f.Code.LoopIdiom,
			fmt.Sprintf("%v", f.Code.HasEarlyGuard),
			f.Code.SplitMaxArg,
			f.Code.IterVarName,
			f.Code.QuotePref,
		}
	}
	if f.Numeric.ValidCount >= 8 {
		cs.hasNum = true
		cs.qBins = f.Numeric.QuantileBins
		cs.ldBins = f.Numeric.LastDigits
		cs.odd = f.Numeric.OddRatio
		cs.prime = f.Numeric.PrimeRatio
		cs.jump = f.Numeric.MeanJump
	}
	if f.Effort.EvaluatedOK > 0 {
		cs.hasTrap = true
		cs.trap = f.Effort.TrapScore
	}
	return cs
}

func samplePairDistance(a, b compactSample) float64 {
	// 1. Entity slot Hamming mismatch (weight 0.52)
	entDiff, entTot := 0, 0
	for k := 0; k < 24; k++ {
		if a.entities[k] != "" && b.entities[k] != "" {
			entTot++
			if a.entities[k] != b.entities[k] {
				entDiff++
			}
		}
	}
	entDist := 0.5
	if entTot > 0 {
		entDist = float64(entDiff) / float64(entTot)
	}

	// 2. Code micro-decision Hamming mismatch (weight 0.28)
	codeDist := 0.0
	codeWeight := 0.0
	if a.hasCode && b.hasCode {
		cd := 0
		for k := 0; k < 8; k++ {
			if a.code[k] != b.code[k] {
				cd++
			}
		}
		codeDist = float64(cd) / 8.0
		codeWeight = 0.28
	}

	// 3. Numeric distribution distance (weight 0.12)
	numDist := 0.0
	numWeight := 0.0
	if a.hasNum && b.hasNum {
		q := jsdSlice(a.qBins[:], b.qBins[:])
		ld := jsdSlice(a.ldBins[:], b.ldBins[:])
		m := (math.Abs(a.odd-b.odd) + math.Abs(a.prime-b.prime) + math.Abs(a.jump-b.jump)) / 3.0
		numDist = math.Min(1.0, 0.45*q+0.45*ld+0.4*m)
		numWeight = 0.12
	}

	// 4. Effort score distance (weight 0.08)
	trapDist := 0.0
	trapWeight := 0.0
	if a.hasTrap && b.hasTrap {
		trapDist = math.Min(1.0, math.Abs(a.trap-b.trap)/100.0)
		trapWeight = 0.08
	}

	wSum := 0.52 + codeWeight + numWeight + trapWeight
	return (0.52*entDist + codeWeight*codeDist + numWeight*numDist + trapWeight*trapDist) / wSum
}

func buildDistanceMatrix(samples []compactSample) [][]float64 {
	n := len(samples)
	dist := make([][]float64, n)
	for i := 0; i < n; i++ {
		dist[i] = make([]float64, n)
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			d := samplePairDistance(samples[i], samples[j])
			dist[i][j] = d
			dist[j][i] = d
		}
	}
	return dist
}

// clusterTwoMedoids partitions n points into 2 clusters (each with size >= minSize) maximizing average silhouette.
func clusterTwoMedoids(dist [][]float64, minSize int) (assign []int, bestSil float64) {
	n := len(dist)
	assign = make([]int, n)
	bestSil = -1.0
	if n < 2*minSize {
		return assign, 0
	}

	// For moderate N (typical 10..120), evaluate medoid pairs directly; for larger N subsample candidate medoids.
	candidates := make([]int, n)
	for i := 0; i < n; i++ {
		candidates[i] = i
	}
	if n > 64 {
		// Deterministic stride subsample of 48 candidates
		sub := make([]int, 0, 48)
		for k := 0; k < 48; k++ {
			sub = append(sub, (k*n)/48)
		}
		candidates = sub
	}

	curAssign := make([]int, n)
	for ci := 0; ci < len(candidates); ci++ {
		m0 := candidates[ci]
		for cj := ci + 1; cj < len(candidates); cj++ {
			m1 := candidates[cj]
			c0, c1 := 0, 0
			for p := 0; p < n; p++ {
				if dist[p][m0] <= dist[p][m1] {
					curAssign[p] = 0
					c0++
				} else {
					curAssign[p] = 1
					c1++
				}
			}
			if c0 < minSize || c1 < minSize {
				continue
			}
			sil := averageSilhouette(dist, curAssign, c0, c1)
			if sil > bestSil {
				bestSil = sil
				copy(assign, curAssign)
			}
		}
	}
	if bestSil < -0.5 {
		return assign, 0
	}
	return assign, bestSil
}

func averageSilhouette(dist [][]float64, assign []int, c0, c1 int) float64 {
	n := len(dist)
	if c0 <= 1 || c1 <= 1 {
		return 0
	}
	total := 0.0
	for i := 0; i < n; i++ {
		ci := assign[i]
		sumIn, sumOut := 0.0, 0.0
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			if assign[j] == ci {
				sumIn += dist[i][j]
			} else {
				sumOut += dist[i][j]
			}
		}
		var a, b float64
		if ci == 0 {
			a = sumIn / float64(c0-1)
			b = sumOut / float64(c1)
		} else {
			a = sumIn / float64(c1-1)
			b = sumOut / float64(c0)
		}
		denom := math.Max(a, b)
		if denom > 1e-9 {
			total += (b - a) / denom
		}
	}
	return total / float64(n)
}

// permuteColumns independently shuffles each orthogonal feature column across runs,
// stratified by ShellKind when multiple stealth shells are present.
// Stratification preserves any prompt-wording shift across shells in the null distribution
// while destroying true latent 2-model coupling (such as a silent A/B rollout within each shell).
func permuteColumns(src []compactSample, rng *rand.Rand) []compactSample {
	n := len(src)
	out := make([]compactSample, n)
	copy(out, src)

	// Group sample indices by shell stratum (fall back to single stratum if shell is missing/unique)
	stratumMap := make(map[string][]int)
	var strata [][]int
	for i, s := range src {
		key := s.shell
		if key == "" {
			key = "default"
		}
		stratumMap[key] = append(stratumMap[key], i)
	}
	var keys []string
	for k := range stratumMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		strata = append(strata, stratumMap[k])
	}

	shuffleWithin := func(apply func(dstIdx, srcIdx int)) {
		for _, idxs := range strata {
			if len(idxs) <= 1 {
				continue
			}
			perm := make([]int, len(idxs))
			copy(perm, idxs)
			rng.Shuffle(len(perm), func(i, j int) { perm[i], perm[j] = perm[j], perm[i] })
			for k, dstIdx := range idxs {
				apply(dstIdx, perm[k])
			}
		}
	}

	for slot := 0; slot < 24; slot++ {
		sIdx := slot
		shuffleWithin(func(d, s int) { out[d].entities[sIdx] = src[s].entities[sIdx] })
	}
	for ck := 0; ck < 8; ck++ {
		cIdx := ck
		shuffleWithin(func(d, s int) { out[d].code[cIdx] = src[s].code[cIdx] })
	}
	shuffleWithin(func(d, s int) {
		out[d].hasNum = src[s].hasNum
		out[d].qBins = src[s].qBins
		out[d].ldBins = src[s].ldBins
		out[d].odd = src[s].odd
		out[d].prime = src[s].prime
		out[d].jump = src[s].jump
	})
	shuffleWithin(func(d, s int) {
		out[d].hasTrap = src[s].hasTrap
		out[d].trap = src[s].trap
	})
	return out
}

// AnalyzeBatchPurity tests whether a collected sample batch for one ModelID is pure (single model)
// or contaminated by an A/B rollout / canary split (two latent behavioral clusters).
// Uses 2-medoid clustering calibrated against an exact column-permutation null distribution.
func AnalyzeBatchPurity(records []RawSampleRecord) PurityReport {
	mid := "unknown"
	if len(records) > 0 && records[0].ModelID != "" {
		mid = records[0].ModelID
	}
	n := len(records)
	rep := PurityReport{
		ModelID:     mid,
		SampleCount: n,
		PValue:      1.0,
	}
	if n < 8 {
		rep.Status = "INSUFFICIENT_SAMPLES"
		rep.Summary = fmt.Sprintf("样本数仅 %d 条（至少需要 8 条，建议 20~40 条），暂无法进行灰度分流纯度检验。", n)
		return rep
	}

	samples := make([]compactSample, n)
	for i, r := range records {
		samples[i] = toCompactSample(r.Features, r.ShellKind)
	}

	minCluster := int(math.Ceil(float64(n) * 0.15))
	if minCluster < 3 {
		minCluster = 3
	}
	if 2*minCluster > n {
		minCluster = n / 2
	}

	dist := buildDistanceMatrix(samples)
	assign, obsSil := clusterTwoMedoids(dist, minCluster)

	// Column-permutation null test (deterministic seed for reproducibility)
	const perms = 80
	rng := rand.New(rand.NewSource(42071 + int64(n)*997))
	nullSils := make([]float64, perms)
	geCount := 0
	for b := 0; b < perms; b++ {
		pSamples := permuteColumns(samples, rng)
		pDist := buildDistanceMatrix(pSamples)
		_, pSil := clusterTwoMedoids(pDist, minCluster)
		nullSils[b] = pSil
		if pSil >= obsSil-1e-9 {
			geCount++
		}
	}
	nullMean, nullStd := meanStd(nullSils, 0.05, 0.02)
	if nullStd < 0.012 {
		nullStd = 0.012
	}
	zScore := (obsSil - nullMean) / nullStd
	pVal := float64(1+geCount) / float64(perms+1)

	var idxA, idxB []int
	for i, c := range assign {
		if c == 0 {
			idxA = append(idxA, i)
		} else {
			idxB = append(idxB, i)
		}
	}
	// Make Cluster A always the majority cluster
	if len(idxB) > len(idxA) {
		idxA, idxB = idxB, idxA
	}

	rep.Silhouette = round3(obsSil)
	rep.NullSilhouetteMean = round3(nullMean)
	rep.SeparationZ = round2(zScore)
	rep.PValue = round3(pVal)
	rep.ClusterASize = len(idxA)
	rep.ClusterBSize = len(idxB)
	rep.ClusterAShare = round3(float64(len(idxA)) / float64(n))
	rep.ClusterBShare = round3(float64(len(idxB)) / float64(n))
	rep.ClusterAIndices = idxA
	rep.ClusterBIndices = idxB

	// Compute top divergent features between cluster A and B
	recsA := subsetRecords(records, idxA)
	recsB := subsetRecords(records, idxB)
	snapA := fitSnapshotFromRecords(recsA)
	snapB := fitSnapshotFromRecords(recsB)
	rep.TopDivergent = topSnapshotShifts(&snapA, &snapB, 5)

	// Detection rule: must beat permutation null significantly (p <= 0.025 and z >= 2.6) AND show non-trivial effect size
	if pVal <= 0.025 && zScore >= 2.6 && obsSil >= 0.09 && (obsSil-nullMean) >= 0.045 {
		rep.MixedDetected = true
		rep.Status = "MIXED_SUSPECTED"
		rep.Summary = fmt.Sprintf(
			"🚨 疑似混入灰度分流/双模型 [%s]：检测到显著双簇分离 (Silhouette=%.3f vs 单模型零假设 %.3f, Z=+%.1f, p=%.3f)，疑似约 %.0f%% (%d条) vs %.0f%% (%d条) 两路模型混杂！",
			mid, obsSil, nullMean, zScore, pVal, rep.ClusterAShare*100, rep.ClusterASize, rep.ClusterBShare*100, rep.ClusterBSize,
		)
	} else {
		rep.MixedDetected = false
		rep.Status = "PURE"
		rep.Summary = fmt.Sprintf(
			"✅ 样本批次纯度正常 [%s] (%d条)：未检测到显著双峰分裂 (Silhouette=%.3f vs 零假设 %.3f, Z=%+.1f, p=%.3f)。",
			mid, n, obsSil, nullMean, zScore, pVal,
		)
	}
	return rep
}

// CompareSnapshots computes behavioral divergence between two fitted ModelSnapshots (e.g. historical vs latest).
func CompareSnapshots(baseLabel string, base *ModelSnapshot, targetLabel string, target *ModelSnapshot) DriftReport {
	rep := DriftReport{
		BaseLabel:     baseLabel,
		TargetLabel:   targetLabel,
		BaseSamples:   base.SampleRuns,
		TargetSamples: target.SampleRuns,
		PValue:        -1,
	}

	entJSD := meanEntityJSD(base.EntityPriors, target.EntityPriors)
	codeJSD := meanCodeJSD(base.CodePriors, target.CodePriors)
	qJSD := jsdSlice(base.QuantileHist[:], target.QuantileHist[:])
	ldJSD := jsdSlice(base.LastDigitHist[:], target.LastDigitHist[:])
	numJSD := 0.5 * (qJSD + ldJSD)
	effDelta := target.TrapScoreMean - base.TrapScoreMean

	composite := 0.50*entJSD + 0.30*codeJSD + 0.12*numJSD + 0.08*math.Min(1.0, math.Abs(effDelta)/50.0)

	rep.EntityJSD = round3(entJSD)
	rep.CodeJSD = round3(codeJSD)
	rep.NumericJSD = round3(numJSD)
	rep.EffortDelta = round1(effDelta)
	rep.CompositeScore = round3(composite)
	rep.TopShifts = topSnapshotShifts(base, target, 6)

	switch {
	case composite >= 0.24 || entJSD >= 0.30 || codeJSD >= 0.35 || math.Abs(effDelta) >= 22.0:
		rep.DriftDetected = true
		rep.Status = "SIGNIFICANT_DRIFT"
		rep.Summary = fmt.Sprintf(
			"🚨 显著分布漂移 [%s → %s]：综合偏移=%.3f (实体JSD=%.3f, 代码JSD=%.3f, 数值JSD=%.3f, 出力差=%+.1f)——高度疑似后端模型已静默升级或切流。",
			baseLabel, targetLabel, composite, entJSD, codeJSD, numJSD, effDelta,
		)
	case composite >= 0.14 || entJSD >= 0.18 || codeJSD >= 0.20:
		rep.DriftDetected = false
		rep.Status = "MINOR_DRIFT"
		rep.Summary = fmt.Sprintf(
			"⚠️ 轻微分布偏移 [%s → %s]：综合偏移=%.3f (实体JSD=%.3f, 代码JSD=%.3f, 出力差=%+.1f)——建议增加样本量复测观察。",
			baseLabel, targetLabel, composite, entJSD, codeJSD, effDelta,
		)
	default:
		rep.DriftDetected = false
		rep.Status = "STABLE"
		rep.Summary = fmt.Sprintf(
			"✅ 跨期行为稳定 [%s → %s]：综合偏移=%.3f (实体JSD=%.3f, 代码JSD=%.3f, 出力差=%+.1f)，未发现模型静默更换迹象。",
			baseLabel, targetLabel, composite, entJSD, codeJSD, effDelta,
		)
	}
	return rep
}

// CompareRecordBatches compares two raw collected batches using both multi-view JSD and an exact
// two-sample permutation test (randomly reassigning batch labels) to rigorously separate real model upgrades
// from finite-sample sampling noise.
func CompareRecordBatches(baseLabel string, baseRecs []RawSampleRecord, targetLabel string, targetRecs []RawSampleRecord) DriftReport {
	snapA := fitSnapshotFromRecords(baseRecs)
	snapB := fitSnapshotFromRecords(targetRecs)
	rep := CompareSnapshots(baseLabel, &snapA, targetLabel, &snapB)

	nA, nB := len(baseRecs), len(targetRecs)
	if nA < 4 || nB < 4 {
		return rep
	}

	// Build pooled pairwise distance matrix once; compute energy/between-minus-within distance test statistic
	all := make([]compactSample, 0, nA+nB)
	for _, r := range baseRecs {
		all = append(all, toCompactSample(r.Features, r.ShellKind))
	}
	for _, r := range targetRecs {
		all = append(all, toCompactSample(r.Features, r.ShellKind))
	}
	dist := buildDistanceMatrix(all)
	nTot := nA + nB

	labels := make([]int, nTot)
	for i := nA; i < nTot; i++ {
		labels[i] = 1
	}
	obsStat := twoSampleEnergyStat(dist, labels, nA, nB)

	const perms = 200
	rng := rand.New(rand.NewSource(91813 + int64(nA)*131 + int64(nB)*257))
	permLabels := make([]int, nTot)
	copy(permLabels, labels)
	ge := 0
	for b := 0; b < perms; b++ {
		rng.Shuffle(nTot, func(i, j int) { permLabels[i], permLabels[j] = permLabels[j], permLabels[i] })
		st := twoSampleEnergyStat(dist, permLabels, nA, nB)
		if st >= obsStat-1e-12 {
			ge++
		}
	}
	pVal := float64(1+ge) / float64(perms+1)
	rep.PValue = round3(pVal)

	// Refine status using exact permutation p-value so small-sample variance never creates false drift alarms
	switch {
	case pVal <= 0.01 && (rep.CompositeScore >= 0.08 || math.Abs(rep.EffortDelta) >= 15.0):
		rep.DriftDetected = true
		rep.Status = "SIGNIFICANT_DRIFT"
		rep.Summary = fmt.Sprintf(
			"🚨 显著分布漂移 [%s (%d条) → %s (%d条)]：置换检验 p=%.3f，综合偏移=%.3f (实体JSD=%.3f, 代码JSD=%.3f, 出力差=%+.1f)——统计显著确认底层行为已变（疑似静默切版/灰度换模）。",
			baseLabel, nA, targetLabel, nB, pVal, rep.CompositeScore, rep.EntityJSD, rep.CodeJSD, rep.EffortDelta,
		)
	case pVal <= 0.05 && rep.CompositeScore >= 0.06:
		rep.DriftDetected = false
		rep.Status = "MINOR_DRIFT"
		rep.Summary = fmt.Sprintf(
			"⚠️ 边缘漂移信号 [%s (%d条) → %s (%d条)]：置换检验 p=%.3f，综合偏移=%.3f (实体JSD=%.3f, 代码JSD=%.3f)——建议补采样本复核。",
			baseLabel, nA, targetLabel, nB, pVal, rep.CompositeScore, rep.EntityJSD, rep.CodeJSD,
		)
	default:
		rep.DriftDetected = false
		rep.Status = "STABLE"
		rep.Summary = fmt.Sprintf(
			"✅ 两批样本分布一致 [%s (%d条) → %s (%d条)]：置换检验 p=%.3f，综合偏移=%.3f (实体JSD=%.3f, 代码JSD=%.3f, 出力差=%+.1f)，属于同一模型正常采样波动。",
			baseLabel, nA, targetLabel, nB, pVal, rep.CompositeScore, rep.EntityJSD, rep.CodeJSD, rep.EffortDelta,
		)
	}
	return rep
}

// twoSampleEnergyStat computes the exact Energy Distance statistic: 2*E[d(X,Y)] - E[d(X,X')] - E[d(Y,Y')].
// It is zero iff the two distributions are identical and strictly positive whenever they differ.
func twoSampleEnergyStat(dist [][]float64, labels []int, nA, nB int) float64 {
	var sumAB, sumAA, sumBB float64
	n := len(labels)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if labels[i] != labels[j] {
				sumAB += dist[i][j]
			} else if labels[i] == 0 {
				sumAA += dist[i][j]
			} else {
				sumBB += dist[i][j]
			}
		}
	}
	meanAB := sumAB / float64(nA*nB)
	meanAA := 0.0
	if nA > 1 {
		meanAA = (2.0 * sumAA) / float64(nA*(nA-1))
	}
	meanBB := 0.0
	if nB > 1 {
		meanBB = (2.0 * sumBB) / float64(nB*(nB-1))
	}
	return 2.0*meanAB - meanAA - meanBB
}

func meanEntityJSD(a, b map[string]map[string]float64) float64 {
	sum := 0.0
	cnt := 0
	for _, slotID := range canonicalSlotIDs {
		da := a[slotID]
		db := b[slotID]
		if len(da) == 0 && len(db) == 0 {
			continue
		}
		sum += jsdMap(da, db)
		cnt++
	}
	if cnt == 0 {
		return 0
	}
	return sum / float64(cnt)
}

func meanCodeJSD(a, b map[string]map[string]float64) float64 {
	sum := 0.0
	cnt := 0
	for _, key := range canonicalCodeKeys {
		da := a[key]
		db := b[key]
		if len(da) == 0 && len(db) == 0 {
			continue
		}
		sum += jsdMap(da, db)
		cnt++
	}
	if cnt == 0 {
		return 0
	}
	return sum / float64(cnt)
}

func jsdMap(a, b map[string]float64) float64 {
	keys := make(map[string]struct{}, len(a)+len(b))
	for k := range a {
		keys[k] = struct{}{}
	}
	for k := range b {
		keys[k] = struct{}{}
	}
	if len(keys) == 0 {
		return 0
	}
	p := make([]float64, 0, len(keys))
	q := make([]float64, 0, len(keys))
	for k := range keys {
		p = append(p, a[k])
		q = append(q, b[k])
	}
	return jsdSlice(p, q)
}

func topSnapshotShifts(a, b *ModelSnapshot, limit int) []FeatureShift {
	var shifts []FeatureShift
	for _, slotID := range canonicalSlotIDs {
		da := a.EntityPriors[slotID]
		db := b.EntityPriors[slotID]
		if len(da) == 0 && len(db) == 0 {
			continue
		}
		score := jsdMap(da, db)
		if score > 0.04 {
			shifts = append(shifts, FeatureShift{
				Feature: slotID,
				GroupA:  dominantLabel(da),
				GroupB:  dominantLabel(db),
				Score:   round3(score),
			})
		}
	}
	for _, key := range canonicalCodeKeys {
		da := a.CodePriors[key]
		db := b.CodePriors[key]
		if len(da) == 0 && len(db) == 0 {
			continue
		}
		score := jsdMap(da, db)
		if score > 0.04 {
			shifts = append(shifts, FeatureShift{
				Feature: "code." + key,
				GroupA:  dominantLabel(da),
				GroupB:  dominantLabel(db),
				Score:   round3(score),
			})
		}
	}
	if math.Abs(b.TrapScoreMean-a.TrapScoreMean) >= 10.0 {
		shifts = append(shifts, FeatureShift{
			Feature: "effort.trap_score",
			GroupA:  fmt.Sprintf("%.1f/100", a.TrapScoreMean),
			GroupB:  fmt.Sprintf("%.1f/100", b.TrapScoreMean),
			Score:   round3(math.Min(1.0, math.Abs(b.TrapScoreMean-a.TrapScoreMean)/50.0)),
		})
	}
	sort.Slice(shifts, func(i, j int) bool {
		if shifts[i].Score != shifts[j].Score {
			return shifts[i].Score > shifts[j].Score
		}
		return shifts[i].Feature < shifts[j].Feature
	})
	if len(shifts) > limit {
		shifts = shifts[:limit]
	}
	return shifts
}

func dominantLabel(dist map[string]float64) string {
	bestK := "-"
	bestV := -1.0
	for k, v := range dist {
		if v > bestV || (v == bestV && k < bestK) {
			bestK = k
			bestV = v
		}
	}
	if bestV < 0 {
		return "-"
	}
	return fmt.Sprintf("%s (%.0f%%)", bestK, bestV*100)
}

func subsetRecords(recs []RawSampleRecord, idxs []int) []RawSampleRecord {
	out := make([]RawSampleRecord, 0, len(idxs))
	for _, i := range idxs {
		if i >= 0 && i < len(recs) {
			out = append(out, recs[i])
		}
	}
	return out
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
