package bank_test

import (
	"fmt"
	"testing"

	"github.com/thinkes/llmray/pkg/bank"
)

func makeSimulatedBatch(modelID, displayName, family, tier, capturedAt string, count int, seedPrefix string) []bank.RawSampleRecord {
	recs := make([]bank.RawSampleRecord, 0, count)
	for i := 0; i < count; i++ {
		seed := fmt.Sprintf("%s%04x", seedPrefix, i+1)
		feat := bank.SimulateModelFeatures(modelID, seed, false)
		recs = append(recs, bank.RawSampleRecord{
			ModelID:     modelID,
			DisplayName: displayName,
			Family:      family,
			Tier:        tier,
			CapturedAt:  capturedAt,
			Source:      "official-api",
			ShellKind:   "json_fixture",
			Features:    feat,
		})
	}
	return recs
}

func TestPurityCheckSinglePureModelHasNoFalsePositive(t *testing.T) {
	// Pure single-model batches across multiple models must be classified as PURE
	for _, mid := range []string{"gemini-4-neon", "claude-opus-4-6", "deepseek-v3-2"} {
		batch := makeSimulatedBatch(mid, mid, "test", "frontier-reasoning", "2027-01-01", 30, mid[:2])
		rep := bank.AnalyzeBatchPurity(batch)
		if rep.MixedDetected || rep.Status != "PURE" {
			t.Fatalf("expected pure batch for %s, got status=%s sil=%.3f null=%.3f z=%.2f p=%.3f: %s",
				mid, rep.Status, rep.Silhouette, rep.NullSilhouetteMean, rep.SeparationZ, rep.PValue, rep.Summary)
		}
	}
}

func TestPurityCheckDetectsABRolloutMixture(t *testing.T) {
	// Simulate 70% gemini-4-neon + 30% gemini-4-carbon (same-family canary rollout, e.g. neon -> neon2)
	recsA := makeSimulatedBatch("gemini-4-neon", "Gemini 4 Neon", "gemini", "frontier-reasoning", "2027-01-01", 21, "aa")
	recsB := makeSimulatedBatch("gemini-4-carbon", "Gemini 4 Carbon", "gemini", "frontier-reasoning", "2027-01-01", 9, "bb")
	// Label all under the same external alias "gemini-4-neon" as a real silent A/B rollout would appear
	mixed := make([]bank.RawSampleRecord, 0, len(recsA)+len(recsB))
	mixed = append(mixed, recsA...)
	for _, r := range recsB {
		r.ModelID = "gemini-4-neon"
		mixed = append(mixed, r)
	}

	rep := bank.AnalyzeBatchPurity(mixed)
	if !rep.MixedDetected || rep.Status != "MIXED_SUSPECTED" {
		t.Fatalf("expected MIXED_SUSPECTED for 70/30 same-family rollout, got status=%s sil=%.3f null=%.3f z=%.2f p=%.3f: %s",
			rep.Status, rep.Silhouette, rep.NullSilhouetteMean, rep.SeparationZ, rep.PValue, rep.Summary)
	}
	if rep.ClusterASize < 16 || rep.ClusterBSize < 6 {
		t.Fatalf("expected cluster sizes near 21/9, got %d/%d", rep.ClusterASize, rep.ClusterBSize)
	}
	if len(rep.TopDivergent) == 0 {
		t.Fatalf("expected non-empty TopDivergent feature shifts")
	}
}

func TestCompareRecordBatchesStableVsSilentUpgrade(t *testing.T) {
	week1 := makeSimulatedBatch("gemini-4-neon", "Gemini 4 Neon", "gemini", "frontier-reasoning", "2026-12-25", 20, "w1")
	week2Same := makeSimulatedBatch("gemini-4-neon", "Gemini 4 Neon", "gemini", "frontier-reasoning", "2027-01-01", 20, "w2")

	stableRep := bank.CompareRecordBatches("neon@2026-12-25", week1, "neon@2027-01-01", week2Same)
	if stableRep.DriftDetected || stableRep.Status == "SIGNIFICANT_DRIFT" {
		t.Fatalf("expected stable report for same model across weeks, got %+v", stableRep)
	}

	// Simulate silent 100% upgrade to a different backend model under the same alias
	week2Upgraded := makeSimulatedBatch("gemini-4-carbon", "Gemini 4 Neon", "gemini", "frontier-reasoning", "2027-01-01", 20, "u2")
	for i := range week2Upgraded {
		week2Upgraded[i].ModelID = "gemini-4-neon"
	}

	driftRep := bank.CompareRecordBatches("neon@2026-12-25", week1, "neon@2027-01-01", week2Upgraded)
	if !driftRep.DriftDetected || driftRep.Status != "SIGNIFICANT_DRIFT" || driftRep.PValue > 0.01 {
		t.Fatalf("expected SIGNIFICANT_DRIFT (p<=0.01) for silent backend swap, got status=%s p=%.3f score=%.3f: %s",
			driftRep.Status, driftRep.PValue, driftRep.CompositeScore, driftRep.Summary)
	}
	if len(driftRep.TopShifts) == 0 {
		t.Fatalf("expected TopShifts explaining the drift")
	}
}

func TestCalibrateMultiSnapshotsAndMergeDefault(t *testing.T) {
	w1 := makeSimulatedBatch("gemini-4-neon", "Gemini 4 Neon", "gemini", "frontier-reasoning", "2026-12-25", 16, "m1")
	w2 := makeSimulatedBatch("gemini-4-carbon", "Gemini 4 Neon", "gemini", "frontier-reasoning", "2027-01-01", 16, "m2")
	for i := range w2 {
		w2[i].ModelID = "gemini-4-neon"
	}
	all := append(w1, w2...)

	summary, err := bank.CalibrateFromSamplesWithOptions(all, bank.CalibrateOptions{
		GroupByDate: true,
		MergeWith:   bank.DefaultBank(),
		CheckPurity: true,
	})
	if err != nil {
		t.Fatalf("CalibrateFromSamplesWithOptions failed: %v", err)
	}
	if len(summary.Bank.Models) < 10 {
		t.Fatalf("expected merged bank to keep all default models, got %d", len(summary.Bank.Models))
	}
	var neonProf *bank.ModelProfile
	for i := range summary.Bank.Models {
		if summary.Bank.Models[i].ModelID == "gemini-4-neon" {
			neonProf = &summary.Bank.Models[i]
			break
		}
	}
	if neonProf == nil {
		t.Fatalf("gemini-4-neon not found in merged bank")
	}
	if len(neonProf.Snapshots) != 2 {
		t.Fatalf("expected 2 chronological snapshots for gemini-4-neon, got %d", len(neonProf.Snapshots))
	}
	if neonProf.ActiveSnapshot != 1 || neonProf.Latest().CapturedAt != "2027-01-01" {
		t.Fatalf("expected active snapshot to point to latest date 2027-01-01, got idx=%d date=%s",
			neonProf.ActiveSnapshot, neonProf.Latest().CapturedAt)
	}
	if len(summary.SnapshotDrifts) != 1 || !summary.SnapshotDrifts[0].DriftDetected {
		t.Fatalf("expected 1 detected snapshot drift between 2026-12-25 and 2027-01-01, got %+v", summary.SnapshotDrifts)
	}
}

func TestCalibrateAutoFitsTemperatureScaling(t *testing.T) {
	a := makeSimulatedBatch("gemini-4-neon", "Gemini 4 Neon", "gemini", "frontier-reasoning", "2027-01-01", 15, "ta")
	b := makeSimulatedBatch("claude-opus-4-6", "Claude Opus 4.6", "claude", "frontier-reasoning", "2027-01-01", 15, "tb")
	all := append(a, b...)

	summary, err := bank.CalibrateFromSamplesWithOptions(all, bank.CalibrateOptions{
		MergeWith: bank.DefaultBank(),
	})
	if err != nil {
		t.Fatalf("calibrate failed: %v", err)
	}
	if summary.Bank.Temperature <= 0.05 || summary.Bank.Temperature >= 0.80 {
		t.Fatalf("expected LOO-NLL calibrated temperature in (0.05, 0.80), got %.3f", summary.Bank.Temperature)
	}
}
