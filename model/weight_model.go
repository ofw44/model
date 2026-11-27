package model

import (
	"fmt"
	"math/rand"
	"modul/analytics"
	"modul/engine"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// WeightModel хранит карту весов и генератор случайных чисел.
type WeightModel struct {
	weights [][]float64 // [y][x] ∈ [0,1]
	rng     *rand.Rand
}

// NewWeightModel создаёт модель из готового HeatMap.
// maxCount – максимальное значение в ячейке (нормализационный коэффициент).
func NewWeightModel(h *analytics.HeatMap) *WeightModel {
	size := len(h.Cells)
	weights := make([][]float64, size)

	// Находим глобальный максимум.
	var max uint64
	for _, row := range h.Cells {
		for _, cell := range row {
			if v := cell.Load(); v > max {
				max = v
			}
		}
	}
	if max == 0 {
		max = 1 // защита от деления на 0
	}

	// Заполняем весами от 0 до 1.
	for y := 0; y < size; y++ {
		weights[y] = make([]float64, size)
		for x := 0; x < size; x++ {
			weights[y][x] = float64(h.Cells[y][x].Load()) / float64(max)
		}
	}
	return &WeightModel{
		weights: weights,
		rng:     rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// PlaceQueens использует веса для последовательного размещения ферзей.
// Возвращает готовую доску, количество поставленных ферзей и затраченное время.
func (m *WeightModel) PlaceQueens(size int) (*engine.Board, int, time.Duration) {
	start := time.Now()
	board := engine.InitBoard(size)

	for {
		// Список безопасных и свободных клеток.
		cand := []engine.Coordinate{}
		totalWeight := 0.0
		for y, row := range board.Cells {
			for x, v := range row {
				if v != 0 { // занята или атакована
					continue
				}
				w := m.weights[y][x]
				if w > 0 {
					cand = append(cand, engine.Coordinate{int8(x), int8(y)})
					totalWeight += w
				}
			}
		}
		if len(cand) == 0 || totalWeight == 0 {
			break
		}

		// Выбор пропорционально весу.
		threshold := m.rng.Float64() * totalWeight
		acc := 0.0
		chosen := cand[len(cand)-1] // защита от погрешности float64 и попадания в {0,0}
		for _, c := range cand {
			acc += m.weights[int(c.Y)][int(c.X)]
			if acc >= threshold {
				chosen = c
				break
			}
		}

		// Размещение ферзя.
		board.Step++
		board.Set(chosen.X, chosen.Y, board.Step)
		board.DrawAttackedLine(int(chosen.X), int(chosen.Y))
	}

	elapsed := time.Since(start)
	return board, int(board.Step), elapsed
}

type SimulationStats struct {
	BoardCount   atomic.Uint64
	SuccessCount atomic.Uint64
	outcomes     map[int8]uint64
	unique       map[string]struct{}
}

func (s *SimulationStats) uniqueCount() int {
	return len(s.unique)
}

// RunSimulations запускает count симуляций и печатает сводную статистику.
func RunSimulations(model *WeightModel, size, count int) error {
	if model == nil {
		return fmt.Errorf("model не должен быть nil")
	}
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

	for i := 0; i < count; i++ {
		board, queens, _ := model.PlaceQueens(size)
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

	fmt.Printf("Размер доски: %d\n", size)
	fmt.Printf("Всего симуляций: %d\n", s.BoardCount.Load())
	fmt.Printf("Успешных симуляций: %d\n", s.SuccessCount.Load())
	fmt.Printf("Уникальных расстановок с учётом симметрий: %d\n", s.uniqueCount())
	fmt.Println("\nРезультаты по количеству ферзей:")
	for _, step := range steps {
		fmt.Printf("Ферзей: %d\tЗапусков: %d\n", step, s.outcomes[int8(step)])
	}

	return nil
}

// canonicalQueenKey возвращает общий ключ для всех поворотов и отражений
// одной и той же расстановки.
func canonicalQueenKey(board *engine.Board, size int) (string, bool) {
	if board == nil || len(board.Cells) < size {
		return "", false
	}

	positions := make([]engine.Coordinate, 0, size)
	for y := 0; y < size; y++ {
		if len(board.Cells[y]) < size {
			return "", false
		}
		for x := 0; x < size; x++ {
			value := board.Cells[y][x]
			if value > 0 && int(value) <= size {
				positions = append(positions, engine.Coordinate{
					X: int8(x),
					Y: int8(y),
				})
			}
		}
	}

	if len(positions) == 0 {
		return "", false
	}

	var best string
	for transform := 0; transform < 8; transform++ {
		coords := make([]string, 0, len(positions))
		for _, p := range positions {
			x, y := int(p.X), int(p.Y)

			switch transform {
			case 1:
				x = size - 1 - x
			case 2:
				y = size - 1 - y
			case 3:
				x, y = size-1-x, size-1-y
			case 4:
				x, y = y, x
			case 5:
				x, y = size-1-y, size-1-x
			case 6:
				x, y = y, size-1-x
			case 7:
				x, y = size-1-y, x
			}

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
