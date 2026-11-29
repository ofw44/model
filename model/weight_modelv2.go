package model

import (
	"math/rand"
	"modul/engine"
	"time"
)

// PlaceQueensQuadTree — условно «свёрточный» иерархический выбор:
// доска рекурсивно делится на четыре квадранта, для каждого считается
// сумма весов свободных клеток, квадрант выбирается пропорционально сумме,
// затем спуск повторяется внутри выбранного квадранта.
//
// По распределению это тот же взвешенный выбор, что и PlaceQueens:
// P(клетка) = w(cell) / W. Если положительных весов нет, используется
// равномерный запасной выбор по свободным клеткам.
func (m *WeightModel) PlaceQueensQuadTree(rng *rand.Rand) (*engine.Board, int, time.Duration) {
	start := time.Now()
	size := m.Set.Size
	board := engine.InitBoard(size)
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}

	for step := 1; step <= size; step++ {
		if board.EmptyCellsCount() == 0 {
			break
		}
		weights := m.Set.WeightsForStep(step)

		chosen, ok := m.pickCellQuadTree(board, 0, 0, size, size, weights, rng)
		if !ok {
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

func (m *WeightModel) pickCellQuadTree(
	board *engine.Board,
	x0, y0, x1, y1 int,
	weights [][]float64,
	rng *rand.Rand,
) (engine.Coordinate, bool) {
	w := x1 - x0
	h := y1 - y0
	if w <= 0 || h <= 0 {
		return engine.Coordinate{}, false
	}

	if w == 1 && h == 1 {
		if board.Cells[y0][x0] == 0 && weights[y0][x0] > 0 {
			return engine.Coordinate{X: int8(x0), Y: int8(y0)}, true
		}
		return engine.Coordinate{}, false
	}

	midX := x0 + w/2
	midY := y0 + h/2

	type region struct {
		x0, y0, x1, y1 int
		weight         float64
	}
	candidates := [4]region{
		{x0, y0, midX, midY, 0},
		{midX, y0, x1, midY, 0},
		{x0, midY, midX, y1, 0},
		{midX, midY, x1, y1, 0},
	}

	active := make([]region, 0, 4)
	totalWeight := 0.0
	for _, reg := range candidates {
		if reg.x0 >= reg.x1 || reg.y0 >= reg.y1 {
			continue
		}
		sum := m.regionAvailableWeight(board, reg.x0, reg.y0, reg.x1, reg.y1, weights)
		if sum > 0 {
			reg.weight = sum
			active = append(active, reg)
			totalWeight += sum
		}
	}
	if len(active) == 0 || totalWeight <= 0 {
		return engine.Coordinate{}, false
	}

	threshold := rng.Float64() * totalWeight
	acc := 0.0
	chosenReg := active[len(active)-1]
	for _, reg := range active {
		acc += reg.weight
		if acc >= threshold {
			chosenReg = reg
			break
		}
	}

	return m.pickCellQuadTree(board, chosenReg.x0, chosenReg.y0, chosenReg.x1, chosenReg.y1, weights, rng)
}

func (m *WeightModel) regionAvailableWeight(
	board *engine.Board,
	x0, y0, x1, y1 int,
	weights [][]float64,
) float64 {
	sum := 0.0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if board.Cells[y][x] != 0 {
				continue
			}
			if w := weights[y][x]; w > 0 {
				sum += w
			}
		}
	}
	return sum
}
