package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"modul/analytics"
	"modul/engine"
	"modul/model"
)

type Config struct {
	Size        int     `json:"size"`
	Runs        int     `json:"runs"`
	Workers     int     `json:"workers"`
	Seed        int64   `json:"seed"`
	Alpha       float64 `json:"alpha"`
	Series      []int   `json:"series"`
	UpscaleTo   int     `json:"upscale_to"`
	UpscaleRuns int     `json:"upscale_runs"`
	Reuse       bool    `json:"reuse_weights"`
}

type RandomStats struct {
	Boards         int            `json:"boards"`
	Success        int            `json:"success"`
	SuccessRate    float64        `json:"success_rate"`
	Unique         int            `json:"unique"`
	ElapsedSeconds float64        `json:"elapsed_seconds"`
	Outcomes       map[int]uint64 `json:"outcomes"`
}

type SeriesEntry struct {
	Count          int            `json:"count"`
	Strategy       string         `json:"strategy"`
	WeightKind     string         `json:"weight_kind"`
	Success        int            `json:"success"`
	SuccessRate    float64        `json:"success_rate"`
	MeanQueens     float64        `json:"mean_queens"`
	MedianQueens   int            `json:"median_queens"`
	P90Queens      int            `json:"p90_queens"`
	MinQueens      int            `json:"min_queens"`
	MaxQueens      int            `json:"max_queens"`
	ElapsedSeconds float64        `json:"elapsed_seconds"`
	Outcomes       map[int]uint64 `json:"outcomes"`
}

type UpscaleOutput struct {
	From        int              `json:"from"`
	To          int              `json:"to"`
	WeightsFile string           `json:"weights_file"`
	Evaluations []model.RunStats `json:"evaluations"`
}

type Output struct {
	Config      Config         `json:"config"`
	Random      *RandomStats   `json:"random,omitempty"`
	WeightFiles []string       `json:"weight_files"`
	Series      []SeriesEntry  `json:"series"`
	Upscale     *UpscaleOutput `json:"upscale,omitempty"`
	Notes       []string       `json:"notes,omitempty"`
}

func main() {
	n := flag.Int("n", 20, "размер доски источника")
	runs := flag.Int("runs", 1_000_000, "случайных прогонов для сбора карт")
	workers := flag.Int("workers", runtime.NumCPU(), "число воркеров")
	seed := flag.Int64("seed", 42, "базовый сид")
	alpha := flag.Float64("alpha", 1.0, "сглаживание при вычитании карт")
	seriesFlag := flag.String("series", "1000,10000,100000,1000000,10000000", "размеры серии прогонов через запятую")
	upscaleTo := flag.Int("upscale-to", 100, "целевой размер апскейла; 0 отключает")
	upscaleRuns := flag.Int("upscale-runs", 5000, "прогонов на оценку целевого размера")
	reuse := flag.Bool("reuse-weights", false, "использовать сохранённые веса")
	printHeatmaps := flag.Bool("print-heatmaps", false, "печатать агрегированные карты в stdout")
	outDir := flag.String("out", "results", "каталог результатов")
	flag.Parse()

	if *n <= 0 || *n > 127 {
		log.Fatalf("n должно быть в диапазоне 1..127, получено %d", *n)
	}
	if *workers <= 0 {
		*workers = runtime.NumCPU()
	}
	if *workers > *runs {
		*workers = *runs
	}
	counts, err := parseCounts(*seriesFlag)
	if err != nil {
		log.Fatalf("series: %v", err)
	}
	if *upscaleTo < 0 || *upscaleTo > 127 {
		log.Fatalf("upscale-to должно быть в диапазоне 0..127")
	}

	weightsDir := filepath.Join(*outDir, "weights")
	if err := os.MkdirAll(weightsDir, 0755); err != nil {
		log.Fatalf("создать каталог результатов: %v", err)
	}

	cfg := Config{
		Size:        *n,
		Runs:        *runs,
		Workers:     *workers,
		Seed:        *seed,
		Alpha:       *alpha,
		Series:      counts,
		UpscaleTo:   *upscaleTo,
		UpscaleRuns: *upscaleRuns,
		Reuse:       *reuse,
	}
	out := Output{
		Config:      cfg,
		WeightFiles: make([]string, 0, 4),
		Series:      make([]SeriesEntry, 0, len(counts)*4),
		Notes: []string{
			"Динамическая нижняя граница веса удалена: веса используются как есть.",
			"Если среди свободных клеток нет положительного веса, выполняется равномерный запасной выбор по свободным клеткам.",
			"Карты считаются по шагам; дополнительно проверяется агрегированная карта успехов без границы.",
			"Серия 1000…10 000 000 прогонов использует одни и те же сохранённые веса.",
		},
	}

	successPath := filepath.Join(weightsDir, fmt.Sprintf("success_%d.json", *n))
	aggPath := filepath.Join(weightsDir, fmt.Sprintf("aggregated_success_%d.json", *n))
	diffPath := filepath.Join(weightsDir, fmt.Sprintf("difference_%d.json", *n))

	var successSet, aggSet, diffSet *model.WeightSet

	if *reuse {
		if set, err := model.LoadWeightSet(successPath); err == nil {
			successSet = set
			out.WeightFiles = append(out.WeightFiles, successPath)
			log.Printf("загружены пошаговые веса успехов: %s", successPath)
		}
		if set, err := model.LoadWeightSet(aggPath); err == nil {
			aggSet = set
			out.WeightFiles = append(out.WeightFiles, aggPath)
			log.Printf("загружены агрегированные веса успехов: %s", aggPath)
		}
		if set, err := model.LoadWeightSet(diffPath); err == nil {
			diffSet = set
			out.WeightFiles = append(out.WeightFiles, diffPath)
			log.Printf("загружены разностные веса: %s", diffPath)
		}
		if successSet == nil && aggSet == nil && diffSet == nil {
			log.Printf("сохранённых весов нет, выполняется сбор карт")
			*reuse = false
		}
	}

	if !*reuse {
		sim := analytics.NewSimulation("random", *n)
		start := time.Now()
		err := sim.Run(
			*runs,
			*workers,
			*seed,
			func() *engine.Board { return engine.InitBoard(*n) },
			func(board *engine.Board, rng *rand.Rand) { board.SimRandom(rng) },
		)
		if err != nil {
			log.Fatalf("случайная симуляция: %v", err)
		}
		elapsed := time.Since(start)

		out.Random = &RandomStats{
			Boards:         int(sim.BoardCount.Load()),
			Success:        int(sim.SuccessCount.Load()),
			SuccessRate:    float64(sim.SuccessCount.Load()) / float64(sim.BoardCount.Load()),
			Unique:         int(sim.UniqueCount()),
			ElapsedSeconds: elapsed.Seconds(),
			Outcomes:       sim.Outcomes(),
		}
		log.Printf("случайных прогонов: %d, успешных: %d (%.4f%%), за %s",
			out.Random.Boards, out.Random.Success, 100*out.Random.SuccessRate, elapsed.Round(time.Millisecond))
		if *printHeatmaps {
			sim.Print()
		}

		if data, err := sim.SuccessWeights(); err != nil {
			log.Printf("пошаговые веса успехов не построены: %v", err)
		} else {
			set, err := model.NewWeightSet(*n, *n, "success", "random-success", data)
			if err != nil {
				log.Fatalf("пошаговые веса успехов: %v", err)
			}
			if err := set.Save(successPath); err != nil {
				log.Fatalf("сохранить пошаговые веса: %v", err)
			}
			successSet = set
			out.WeightFiles = append(out.WeightFiles, successPath)
			log.Printf("пошаговые веса успехов сохранены: %s", successPath)
		}

		if aggSet, err = aggregatedSuccessSet(sim); err != nil {
			log.Printf("агрегированные веса успехов не построены: %v", err)
		} else {
			if err := aggSet.Save(aggPath); err != nil {
				log.Fatalf("сохранить агрегированные веса: %v", err)
			}
			out.WeightFiles = append(out.WeightFiles, aggPath)
			log.Printf("агрегированные веса успехов сохранены: %s", aggPath)
		}

		if data, err := sim.DifferenceWeights(*alpha); err != nil {
			log.Printf("разностные веса не построены: %v", err)
		} else {
			set, err := model.NewWeightSet(*n, *n, "difference", "success-minus-failure", data)
			if err != nil {
				log.Fatalf("разностные веса: %v", err)
			}
			if err := set.Save(diffPath); err != nil {
				log.Fatalf("сохранить разностные веса: %v", err)
			}
			diffSet = set
			out.WeightFiles = append(out.WeightFiles, diffPath)
			log.Printf("разностные веса сохранены: %s", diffPath)
		}
	}

	uniformSet := model.UniformWeights(*n)
	strategies := []struct {
		name string
		set  *model.WeightSet
	}{
		{"uniform", uniformSet},
		{"aggregated_success", aggSet},
		{"success", successSet},
		{"difference", diffSet},
	}

	log.Printf("серия прогонов: %v", counts)
	for countIndex, count := range counts {
		for _, strat := range strategies {
			if strat.set == nil {
				continue
			}
			start := time.Now()
			stats, err := model.RunStrategy(model.RunConfig{
				Name:          fmt.Sprintf("%s_%d", strat.name, count),
				Strategy:      "flat",
				Size:          *n,
				Runs:          count,
				Workers:       *workers,
				Seed:          *seed + int64(countIndex)*10007,
				Weights:       strat.set,
				ComputeUnique: false,
			})
			if err != nil {
				log.Fatalf("%s при %d прогонах: %v", strat.name, count, err)
			}
			out.Series = append(out.Series, SeriesEntry{
				Count:          count,
				Strategy:       strat.name,
				WeightKind:     strat.set.Kind,
				Success:        stats.Success,
				SuccessRate:    stats.SuccessRate,
				MeanQueens:     stats.MeanQueens,
				MedianQueens:   stats.MedianQueens,
				P90Queens:      stats.P90Queens,
				MinQueens:      stats.MinQueens,
				MaxQueens:      stats.MaxQueens,
				ElapsedSeconds: stats.ElapsedSeconds,
				Outcomes:       stats.Outcomes,
			})
			log.Printf("%-20s %9d: успех %.4f%%, среднее %.3f, %s",
				strat.name, count, 100*stats.SuccessRate, stats.MeanQueens, time.Since(start).Round(time.Millisecond))
		}
	}

	if *upscaleTo > 0 && diffSet != nil && *upscaleTo != *n {
		log.Printf("апскейл разностной карты %d->%d", *n, *upscaleTo)
		upscaled, err := diffSet.Upscale(*upscaleTo)
		if err != nil {
			log.Printf("апскейл не выполнен: %v", err)
		} else {
			upPath := filepath.Join(weightsDir, fmt.Sprintf("difference_%d_up_%d.json", *n, *upscaleTo))
			if err := upscaled.Save(upPath); err != nil {
				log.Fatalf("сохранить апскейленную карту: %v", err)
			}
			out.WeightFiles = append(out.WeightFiles, upPath)
			log.Printf("апскейленная карта сохранена: %s", upPath)

			targetUniform := model.UniformWeights(*upscaleTo)
			upOut := UpscaleOutput{
				From:        *n,
				To:          *upscaleTo,
				WeightsFile: upPath,
				Evaluations: make([]model.RunStats, 0, 2),
			}
			evalTarget := func(name string, set *model.WeightSet) {
				stats, err := model.RunStrategy(model.RunConfig{
					Name:     name,
					Strategy: "flat",
					Size:     *upscaleTo,
					Runs:     *upscaleRuns,
					Workers:  *workers,
					Seed:     *seed + 500_000,
					Weights:  set,
				})
				if err != nil {
					log.Printf("%s: %v", name, err)
					return
				}
				upOut.Evaluations = append(upOut.Evaluations, stats)
				log.Printf("%s: успех %.4f%%, среднее %.3f", name, 100*stats.SuccessRate, stats.MeanQueens)
			}
			evalTarget("uniform_target", targetUniform)
			evalTarget("difference_upscaled", upscaled)
			out.Upscale = &upOut
		}
	}

	resultsPath := filepath.Join(*outDir, "results.json")
	if err := saveJSON(resultsPath, out); err != nil {
		log.Fatalf("сохранить results.json: %v", err)
	}
	if err := saveJSON(filepath.Join(*outDir, "series.json"), out.Series); err != nil {
		log.Fatalf("сохранить series.json: %v", err)
	}
	log.Printf("результаты сохранены: %s", resultsPath)
}

func aggregatedSuccessSet(sim *analytics.Simulation) (*model.WeightSet, error) {
	if sim == nil || sim.Size <= 0 {
		return nil, fmt.Errorf("симуляция не инициализирована")
	}
	if sim.SuccessCount.Load() == 0 {
		return nil, fmt.Errorf("нет успешных прогонов")
	}
	agg := sim.SuccessfulHeatMap.Normalize()
	n := sim.Size
	data := make([][][]float64, n)
	for step := range n {
		data[step] = make([][]float64, n)
		for y := range n {
			data[step][y] = append([]float64(nil), agg[y]...)
		}
	}
	return model.NewWeightSet(n, n, "aggregated_success", "successful-heatmap-aggregated", data)
}

func parseCounts(value string) ([]int, error) {
	parts := strings.Split(value, ",")
	seen := make(map[int]bool)
	counts := make([]int, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		count, err := strconv.Atoi(part)
		if err != nil {
			return nil, fmt.Errorf("не число: %q", part)
		}
		if count <= 0 {
			return nil, fmt.Errorf("число прогонов должно быть положительным: %d", count)
		}
		if !seen[count] {
			seen[count] = true
			counts = append(counts, count)
		}
	}
	if len(counts) == 0 {
		return nil, fmt.Errorf("пустой список")
	}
	sort.Ints(counts)
	return counts, nil
}

func saveJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}
