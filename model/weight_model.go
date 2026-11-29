package model

import (
	"math/rand"
	"modul/engine"
	"sort"
	"time"
)

// WeightModel — вероятностная модель расстановки по пошаговым весам.
//
// Динамической нижней границы больше нет: веса используются как есть.
// Если среди свободных клеток не осталось ни одной клетки с положительным
// весом, выполняется равномерный выбор только по этим свободным клеткам.
// Такой запасной вариант не искажает карту, пока у неё есть сигнал.
type WeightModel struct {
	Set *WeightSet
}

func NewWeightModel(set *WeightSet) (*WeightModel, error) {
	if err := set.Validate(); err != nil {
		return nil, err
	}
	return &WeightModel{Set: set}, nil
}

// PlaceQueens выполняет одну расстановку плоским взвешенным выбором.
func (m *WeightModel) PlaceQueens(rng *rand.Rand) (*engine.Board, int, time.Duration) {
	start := time.Now()
	size := m.Set.Size
	board := engine.InitBoard(size)
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}

	total := size * size
	cand := make([]engine.Coordinate, 0, total)
	cum := make([]float64, 0, total)

	for step := 1; step <= size; step++ {
		if board.EmptyCellsCount() == 0 {
			break
		}
		weights := m.Set.WeightsForStep(step)

		cand = cand[:0]
		cum = cum[:0]
		totalWeight := 0.0

		for y := range size {
			for x := range size {
				if board.Cells[y][x] != 0 {
					continue
				}
				w := weights[y][x]
				if w <= 0 {
					continue
				}
				totalWeight += w
				cand = append(cand, engine.Coordinate{X: int8(x), Y: int8(y)})
				cum = append(cum, totalWeight)
			}
		}

		var chosen engine.Coordinate
		ok := false
		if len(cand) > 0 && totalWeight > 0 {
			r := rng.Float64() * totalWeight
			idx := sort.SearchFloat64s(cum, r)
			if idx >= len(cand) {
				idx = len(cand) - 1
			}
			chosen = cand[idx]
			ok = true
		}
		if !ok {
			// Все доступные веса нулевые: не блокируем расстановку,
			// а равномерно выбираем среди оставшихся свободных клеток.
			chosen, ok = pickUniformFree(board, rng)
		}
		if !ok {
			break
		}

		board.Step++
		board.Set(chosen.X, chosen.Y, board.Step)
		board.DrawAttackedLine(int(chosen.X), int(chosen.Y))
	}

	return board, int(board.Step), time.Since(start)
}

// pickUniformFree выбирает равномерно свободную клетку резервуарной выборкой.
func pickUniformFree(board *engine.Board, rng *rand.Rand) (engine.Coordinate, bool) {
	free := 0
	var chosen engine.Coordinate
	for y, row := range board.Cells {
		for x, cell := range row {
			if cell != 0 {
				continue
			}
			free++
			if rng.Intn(free) == 0 {
				chosen = engine.Coordinate{X: int8(x), Y: int8(y)}
			}
		}
	}
	if free == 0 {
		return engine.Coordinate{}, false
	}
	return chosen, true
}
