package model

import (
	"fmt"
	"math"
	"math/rand"
	"modul/engine"
	"sort"
	"strings"
	"sync"
	"time"
)

type RunConfig struct {
	Name          string
	Strategy      string // "flat" или "tree"
	Size          int
	Runs          int
	Workers       int
	Seed          int64
	Weights       *WeightSet
	ComputeUnique bool
}

type RunStats struct {
	Name           string         `json:"name"`
	Strategy       string         `json:"strategy"`
	Size           int            `json:"size"`
	Runs           int            `json:"runs"`
	Workers        int            `json:"workers"`
	Seed           int64          `json:"seed"`
	Success        int            `json:"success"`
	SuccessRate    float64        `json:"success_rate"`
	MeanQueens     float64        `json:"mean_queens"`
	MedianQueens   int            `json:"median_queens"`
	P90Queens      int            `json:"p90_queens"`
	MinQueens      int            `json:"min_queens"`
	MaxQueens      int            `json:"max_queens"`
	ElapsedSeconds float64        `json:"elapsed_seconds"`
	Outcomes       map[int]uint64 `json:"outcomes"`
	Unique         int            `json:"unique,omitempty"`
	WeightKind     string         `json:"weight_kind"`
}

// RunStrategy выполняет cfg.Runs расстановок параллельно.
// Каждый воркер использует собственный rng, поэтому гонок за генератор нет.
func RunStrategy(cfg RunConfig) (RunStats, error) {
	if cfg.Weights == nil {
		return RunStats{}, fmt.Errorf("веса не должны быть nil")
	}
	if err := cfg.Weights.Validate(); err != nil {
		return RunStats{}, err
	}
	if cfg.Size != cfg.Weights.Size {
		return RunStats{}, fmt.Errorf("размер доски %d не совпадает с размером весов %d", cfg.Size, cfg.Weights.Size)
	}
	if cfg.Runs <= 0 {
		return RunStats{}, fmt.Errorf("число прогонов должно быть положительным")
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 1
	}
	if cfg.Workers > cfg.Runs {
		cfg.Workers = cfg.Runs
	}
	if cfg.Strategy == "" {
		cfg.Strategy = "flat"
	}
	if cfg.Strategy != "flat" && cfg.Strategy != "tree" {
		return RunStats{}, fmt.Errorf("неизвестная стратегия: %s", cfg.Strategy)
	}
	model, err := NewWeightModel(cfg.Weights)
	if err != nil {
		return RunStats{}, err
	}

	type workerStats struct {
		outcomes []uint64
		unique   map[string]struct{}
		success  int
	}

	jobs := make(chan int)
	results := make(chan workerStats, cfg.Workers)

	var wg sync.WaitGroup
	for worker := range cfg.Workers {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			local := workerStats{
				outcomes: make([]uint64, cfg.Size+1),
				unique:   make(map[string]struct{}),
			}

			for index := range jobs {
				// Сид зависит от номера прогона, а не от воркера:
				// при фиксированном seed результат воспроизводим.
				rng := rand.New(rand.NewSource(cfg.Seed + int64(index)*2654435761))
				var board *engine.Board
				var queens int
				if cfg.Strategy == "tree" {
					board, queens, _ = model.PlaceQueensQuadTree(rng)
				} else {
					board, queens, _ = model.PlaceQueens(rng)
				}
				if queens < 0 {
					queens = 0
				}
				if queens > cfg.Size {
					queens = cfg.Size
				}
				local.outcomes[queens]++
				if queens == cfg.Size {
					local.success++
					if cfg.ComputeUnique {
						if key, ok := canonicalQueenKey(board, cfg.Size); ok {
							local.unique[key] = struct{}{}
						}
					}
				}
			}
			results <- local
		}(worker)
	}

	start := time.Now()
	go func() {
		for i := range cfg.Runs {
			jobs <- i
		}
		close(jobs)
	}()

	go func() {
		wg.Wait()
		close(results)
	}()

	outcomes := make([]uint64, cfg.Size+1)
	unique := make(map[string]struct{})
	success := 0
	for local := range results {
		success += local.success
		for i, count := range local.outcomes {
			outcomes[i] += count
		}
		for key := range local.unique {
			unique[key] = struct{}{}
		}
	}

	elapsed := time.Since(start)
	stats := RunStats{
		Name:           cfg.Name,
		Strategy:       cfg.Strategy,
		Size:           cfg.Size,
		Runs:           cfg.Runs,
		Workers:        cfg.Workers,
		Seed:           cfg.Seed,
		Success:        success,
		SuccessRate:    float64(success) / float64(cfg.Runs),
		ElapsedSeconds: elapsed.Seconds(),
		Outcomes:       make(map[int]uint64),
		WeightKind:     cfg.Weights.Kind,
	}

	var sum uint64
	minQueens := -1
	maxQueens := 0
	for queens, count := range outcomes {
		if count == 0 {
			continue
		}
		stats.Outcomes[queens] = count
		sum += uint64(queens) * count
		if minQueens == -1 || queens < minQueens {
			minQueens = queens
		}
		if queens > maxQueens {
			maxQueens = queens
		}
	}
	if minQueens >= 0 {
		stats.MinQueens = minQueens
	}
	stats.MaxQueens = maxQueens
	stats.MeanQueens = float64(sum) / float64(cfg.Runs)
	stats.MedianQueens = quantile(outcomes, cfg.Runs, 0.5)
	stats.P90Queens = quantile(outcomes, cfg.Runs, 0.9)
	if cfg.ComputeUnique {
		stats.Unique = len(unique)
	}
	return stats, nil
}

func quantile(outcomes []uint64, runs int, q float64) int {
	if runs <= 0 {
		return 0
	}
	target := int(math.Ceil(q * float64(runs)))
	if target < 1 {
		target = 1
	}
	cumulative := 0
	for queens, count := range outcomes {
		cumulative += int(count)
		if cumulative >= target {
			return queens
		}
	}
	return len(outcomes) - 1
}

// canonicalQueenKey возвращает общий ключ для всех поворотов и отражений
// одной и той же расстановки.
func canonicalQueenKey(board *engine.Board, size int) (string, bool) {
	if board == nil || len(board.Cells) < size {
		return "", false
	}

	positions := make([]engine.Coordinate, 0, size)
	for y := range size {
		if len(board.Cells[y]) < size {
			return "", false
		}
		for x := range size {
			value := board.Cells[y][x]
			if value > 0 && int(value) <= size {
				positions = append(positions, engine.Coordinate{X: int8(x), Y: int8(y)})
			}
		}
	}
	if len(positions) == 0 {
		return "", false
	}

	var best string
	for transform := range 8 {
		coords := make([]string, 0, len(positions))
		for _, p := range positions {
			x, y := transformCoord(int(p.X), int(p.Y), size, transform)
			coords = append(coords, fmt.Sprintf("%d,%d", x, y))
		}
		sort.Strings(coords)
		key := strings.Join(coords, ";")
		if best == "" || key < best {
			best = key
		}
	}
	return best, true
}
