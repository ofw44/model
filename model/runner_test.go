package model

import "testing"

func TestRunStrategyUniform(t *testing.T) {
	set := UniformWeights(6)
	stats, err := RunStrategy(RunConfig{
		Name:     "uniform",
		Strategy: "flat",
		Size:     6,
		Runs:     200,
		Workers:  4,
		Seed:     11,
		Weights:  set,
	})
	if err != nil {
		t.Fatalf("RunStrategy: %v", err)
	}
	if stats.Runs != 200 {
		t.Fatalf("Runs=%d", stats.Runs)
	}
	var total uint64
	for _, count := range stats.Outcomes {
		total += count
	}
	if total != 200 {
		t.Fatalf("сумма outcomes=%d, ожидалось 200", total)
	}
	if stats.Success > 200 || stats.Success < 0 {
		t.Fatalf("Success=%d", stats.Success)
	}
	if stats.MeanQueens < 0 || stats.MeanQueens > 6 {
		t.Fatalf("MeanQueens=%g", stats.MeanQueens)
	}
	if stats.MedianQueens < 0 || stats.MedianQueens > 6 {
		t.Fatalf("MedianQueens=%d", stats.MedianQueens)
	}
	if stats.P90Queens < stats.MedianQueens || stats.P90Queens > 6 {
		t.Fatalf("P90=%d, Median=%d", stats.P90Queens, stats.MedianQueens)
	}
}

func TestRunStrategyTree(t *testing.T) {
	set := UniformWeights(6)
	stats, err := RunStrategy(RunConfig{
		Name:     "tree",
		Strategy: "tree",
		Size:     6,
		Runs:     100,
		Workers:  3,
		Seed:     12,
		Weights:  set,
	})
	if err != nil {
		t.Fatalf("RunStrategy tree: %v", err)
	}
	if stats.Runs != 100 {
		t.Fatalf("Runs=%d", stats.Runs)
	}
}

func TestRunStrategyRejectsSizeMismatch(t *testing.T) {
	set := UniformWeights(6)
	if _, err := RunStrategy(RunConfig{
		Strategy: "flat",
		Size:     5,
		Runs:     1,
		Workers:  1,
		Weights:  set,
	}); err == nil {
		t.Fatal("ожидалась ошибка несовпадения размеров")
	}
}
