package model

import (
	"fmt"
	"modul/engine"
	"sort"
	"time"
)

func RunSimulationsTree(model *WeightModel, size, count int) error {
	if model == nil {
		return fmt.Errorf("model не должен быть nil")
	}
	return runSimulationsWith(model, "Последовательный выбор (PlaceQueens)", size, count, model.PlaceQueens)
}

// RunSimulationsQuadTree запускает count симуляций с иерархическим выбором по квадрантам.
func RunSimulationsQuadTree(model *WeightModel, size, count int) error {
	if model == nil {
		return fmt.Errorf("model не должен быть nil")
	}
	return runSimulationsWith(model, "Иерархический выбор (PlaceQueensQuadTree)", size, count, model.PlaceQueensQuadTree)
}

// runSimulationsWith выполняет симуляции для переданного алгоритма расстановки и печатает статистику.
func runSimulationsWith(
	model *WeightModel,
	strategyName string,
	size, count int,
	placeFn func(int) (*engine.Board, int, time.Duration),
) error {
	if size <= 0 || count < 0 {
		return fmt.Errorf("size должен быть больше 0, count — не меньше 0")
	}
	if len(model.weights) != size {
		return fmt.Errorf("размер модели (%d) не совпадает с размером доски (%d)", len(model.weights), size)
	}

	s := &SimulationStats{
		outcomes: make(map[int8]uint64),
		unique:   make(map[string]struct{}),
	}

	var totalElapsed time.Duration

	for i := 0; i < count; i++ {
		board, queens, elapsed := placeFn(size)
		totalElapsed += elapsed

		s.BoardCount.Add(1)
		s.outcomes[int8(queens)]++

		if queens == size {
			s.SuccessCount.Add(1)
		}

		if key, ok := canonicalQueenKey(board, size); ok {
			s.unique[key] = struct{}{}
		}
	}

	steps := make([]int, 0, len(s.outcomes))
	for step := range s.outcomes {
		steps = append(steps, int(step))
	}
	sort.Ints(steps)

	fmt.Printf("Стратегия: %s\n", strategyName)
	fmt.Printf("Размер доски: %d\n", size)
	fmt.Printf("Всего симуляций: %d\n", s.BoardCount.Load())
	fmt.Printf("Успешных симуляций: %d\n", s.SuccessCount.Load())
	fmt.Printf("Уникальных расстановок с учётом симметрий: %d\n", s.uniqueCount())
	fmt.Printf("Общее время расстановок: %v\n", totalElapsed)
	fmt.Println("\nРезультаты по количеству ферзей:")
	for _, step := range steps {
		fmt.Printf("Ферзей: %d\tЗапусков: %d\n", step, s.outcomes[int8(step)])
	}

	return nil
}

// PlaceQueensQuadTree выбирает клетку иерархически: рекурсивно делит доску на 4 квадранта,
// суммирует веса свободных клеток в каждом, выбирает квадрант пропорционально его весу
// и спускается до конкретной клетки (аналог выборки по квадродереву).
func (m *WeightModel) PlaceQueensQuadTree(size int) (*engine.Board, int, time.Duration) {
	start := time.Now()
	board := engine.InitBoard(size)

	// Небольшой базовый вес (epsilon), чтобы обнуленные после вычитания клетки
	// всё равно могли быть выбраны, если других вариантов не осталось.
	const minEpsilon = 1e-4

	for {
		chosen, ok := m.pickCellQuadTree(board, 0, 0, size, size, minEpsilon)
		if !ok {
			break
		}

		board.Step++
		board.Set(chosen.X, chosen.Y, board.Step)
		board.DrawAttackedLine(int(chosen.X), int(chosen.Y))
	}

	elapsed := time.Since(start)
	return board, int(board.Step), elapsed
}

// pickCellQuadTree рекурсивно делит область [x0..x1) x [y0..y1) на 4 квадранта
// и выбирает свободную клетку пропорционально весам.
func (m *WeightModel) pickCellQuadTree(
	board *engine.Board,
	x0, y0, x1, y1 int,
	epsilon float64,
) (engine.Coordinate, bool) {
	w := x1 - x0
	h := y1 - y0
	if w <= 0 || h <= 0 {
		return engine.Coordinate{}, false
	}

	// Базовый случай: область сжалась до 1x1 клетки.
	if w == 1 && h == 1 {
		if board.Cells[y0][x0] == 0 {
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

	// Формируем до 4 непустых подобластей (учитываем нечетные размеры доски).
	candidates := [4]region{
		{x0, y0, midX, midY, 0}, // верхний левый
		{midX, y0, x1, midY, 0}, // верхний правый
		{x0, midY, midX, y1, 0}, // нижний левый
		{midX, midY, x1, y1, 0}, // нижний правый
	}

	var active []region
	totalWeight := 0.0

	for _, reg := range candidates {
		if reg.x0 >= reg.x1 || reg.y0 >= reg.y1 {
			continue
		}
		sum := m.regionAvailableWeight(board, reg.x0, reg.y0, reg.x1, reg.y1, epsilon)
		if sum > 0 {
			reg.weight = sum
			active = append(active, reg)
			totalWeight += sum
		}
	}

	if len(active) == 0 || totalWeight == 0 {
		return engine.Coordinate{}, false
	}

	// Выбираем один из квадрантов пропорционально сумме весов в нём.
	threshold := m.rng.Float64() * totalWeight
	acc := 0.0
	chosenReg := active[len(active)-1]

	for _, reg := range active {
		acc += reg.weight
		if acc >= threshold {
			chosenReg = reg
			break
		}
	}

	// Рекурсивно спускаемся в выбранный квадрант.
	return m.pickCellQuadTree(board, chosenReg.x0, chosenReg.y0, chosenReg.x1, chosenReg.y1, epsilon)
}

// regionAvailableWeight считает сумму весов только свободных (не атакованных) клеток в области.
func (m *WeightModel) regionAvailableWeight(
	board *engine.Board,
	x0, y0, x1, y1 int,
	epsilon float64,
) float64 {
	sum := 0.0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if board.Cells[y][x] == 0 {
				w := m.weights[y][x]
				if w < epsilon {
					w = epsilon
				}
				sum += w
			}
		}
	}
	return sum
}
