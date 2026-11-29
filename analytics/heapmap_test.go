package analytics

import (
	"testing"
)

func TestHeatMapWeightsAreNormalized(t *testing.T) {
	sim := NewSimulation("test", 4)

	// Полное решение 4 ферзей: по одному ферзю на строку и столбец.
	solution := [][2]int{{0, 1}, {1, 3}, {2, 0}, {3, 2}}
	for range 2 {
		for step, cell := range solution {
			sim.SuccessSteps.Add(step+1, cell[0], cell[1])
		}
	}
	sim.SuccessCount.Store(2)

	// Неудачная доска: два ферзя, дальше расстановка оборвалась.
	sim.FailedSteps.Add(1, 0, 0)
	sim.FailedSteps.Add(2, 1, 2)
	sim.BoardCount.Store(3)

	success, err := sim.SuccessWeights()
	if err != nil {
		t.Fatalf("SuccessWeights: %v", err)
	}
	if len(success) != 4 {
		t.Fatalf("len(success)=%d", len(success))
	}
	for step := range success {
		maxV := 0.0
		for y := range success[step] {
			for x := range success[step][y] {
				v := success[step][y][x]
				if v < 0 || v > 1 {
					t.Fatalf("шаг %d, клетка (%d,%d): вес %g вне [0,1]", step+1, x, y, v)
				}
				if v > maxV {
					maxV = v
				}
			}
		}
		if maxV < 1-1e-9 {
			t.Fatalf("шаг %d: максимум веса %g, ожидался 1", step+1, maxV)
		}
	}

	diff, err := sim.DifferenceWeights(1)
	if err != nil {
		t.Fatalf("DifferenceWeights: %v", err)
	}
	if len(diff) != 4 {
		t.Fatalf("len(diff)=%d", len(diff))
	}
	for step := range diff {
		maxV := 0.0
		for y := range diff[step] {
			for x := range diff[step][y] {
				v := diff[step][y][x]
				if v < 0 || v > 1 {
					t.Fatalf("diff шаг %d, клетка (%d,%d): вес %g вне [0,1]", step+1, x, y, v)
				}
				if v > maxV {
					maxV = v
				}
			}
		}
		if maxV < 1-1e-9 {
			t.Fatalf("diff шаг %d: максимум веса %g, ожидался 1", step+1, maxV)
		}
	}

	// На шаге 3 неудачных досок уже нет, поэтому используется шаг 2.
	for y := range 4 {
		for x := range 4 {
			if diff[2][y][x] != diff[1][y][x] {
				t.Fatalf("шаг 3 должен повторять шаг 2 в клетке (%d,%d)", x, y)
			}
		}
	}
}

func TestDifferenceWeightsRequiresBothGroups(t *testing.T) {
	sim := NewSimulation("test", 4)
	sim.SuccessCount.Store(1)
	sim.BoardCount.Store(1)
	if _, err := sim.DifferenceWeights(1); err == nil {
		t.Fatal("ожидалась ошибка при отсутствии неудачных прогонов")
	}
}
