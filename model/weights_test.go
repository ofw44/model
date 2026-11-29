package model

import (
	"math"
	"math/rand"
	"testing"

	"modul/engine"
)

func TestUniformWeights(t *testing.T) {
	set := UniformWeights(5)
	if err := set.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if set.Size != 5 || set.Steps != 5 || len(set.Data) != 5 {
		t.Fatalf("неожиданные размеры: %+v", set)
	}
	for step := range set.Data {
		for y := range set.Data[step] {
			for x, v := range set.Data[step][y] {
				if v != 1 {
					t.Fatalf("шаг %d, клетка (%d,%d): %g != 1", step+1, x, y, v)
				}
			}
		}
	}
}

func TestUpscaleProducesNormalizedWeights(t *testing.T) {
	const n = 4
	data := make([][][]float64, n)
	pattern := [][]float64{
		{0, 1, 1, 0},
		{1, 0, 0, 1},
		{1, 0, 0, 1},
		{0, 1, 1, 0},
	}
	for step := range n {
		data[step] = make([][]float64, n)
		for y := range n {
			data[step][y] = append([]float64(nil), pattern[y]...)
		}
	}

	set, err := NewWeightSet(n, n, "test", "pattern", data)
	if err != nil {
		t.Fatalf("NewWeightSet: %v", err)
	}
	up, err := set.Upscale(8)
	if err != nil {
		t.Fatalf("Upscale: %v", err)
	}
	if err := up.Validate(); err != nil {
		t.Fatalf("Upscale Validate: %v", err)
	}
	if up.Size != 8 || up.Steps != 8 || len(up.Data) != 8 {
		t.Fatalf("неожиданные размеры апскейла: %+v", up)
	}

	for step := range up.Data {
		maxV := 0.0
		for y := range up.Data[step] {
			for x, v := range up.Data[step][y] {
				if math.IsNaN(v) || v < 0 || v > 1 {
					t.Fatalf("шаг %d, клетка (%d,%d): вес %g", step+1, x, y, v)
				}
				if v > maxV {
					maxV = v
				}
			}
		}
		if maxV < 1-1e-9 {
			t.Fatalf("шаг %d: максимум %g, ожидался 1", step+1, maxV)
		}
	}

	// Паттерн симметричен, поэтому и апскейл должен быть симметричен.
	for y := range 8 {
		for x := range 8 {
			if math.Abs(up.Data[0][y][x]-up.Data[0][7-y][x]) > 1e-9 {
				t.Fatalf("нарушена симметрия по вертикали в (%d,%d)", x, y)
			}
			if math.Abs(up.Data[0][y][x]-up.Data[0][y][7-x]) > 1e-9 {
				t.Fatalf("нарушена симметрия по горизонтали в (%d,%d)", x, y)
			}
		}
	}
}

func TestWeightSetSaveLoad(t *testing.T) {
	set := UniformWeights(3)
	path := t.TempDir() + "/weights.json"
	if err := set.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := LoadWeightSet(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Size != 3 || loaded.Steps != 3 || loaded.Kind != "uniform" {
		t.Fatalf("неожиданные данные: %+v", loaded)
	}
}

func TestWeightSetRejectsOutOfRange(t *testing.T) {
	set := UniformWeights(2)
	set.Data[0][0][0] = 1.5
	if err := set.Validate(); err == nil {
		t.Fatal("ожидалась ошибка для веса 1.5")
	}
}

func TestPlaceQueensProducesValidBoard(t *testing.T) {
	set := UniformWeights(8)
	model, err := NewWeightModel(set)
	if err != nil {
		t.Fatalf("NewWeightModel: %v", err)
	}
	for seed := int64(0); seed < 50; seed++ {
		board, queens, _ := model.PlaceQueens(rand.New(rand.NewSource(seed)))
		if queens != int(board.Step) {
			t.Fatalf("queens=%d, Step=%d", queens, board.Step)
		}
		rows := make(map[int]bool)
		cols := make(map[int]bool)
		diag1 := make(map[int]bool)
		diag2 := make(map[int]bool)
		count := 0
		for y := range board.Cells {
			for x := range board.Cells[y] {
				if board.Cells[y][x] <= 0 {
					continue
				}
				count++
				if rows[y] || cols[x] || diag1[y-x] || diag2[y+x] {
					t.Fatalf("конфликт ферзей в (%d,%d)", x, y)
				}
				rows[y], cols[x], diag1[y-x], diag2[y+x] = true, true, true, true
			}
		}
		if count != queens {
			t.Fatalf("на доске %d ферзей, вернулось %d", count, queens)
		}
	}
}

func TestAllZeroWeightsUseUniformFallback(t *testing.T) {
	set := UniformWeights(6)
	for step := range set.Data {
		for y := range set.Data[step] {
			for x := range set.Data[step][y] {
				set.Data[step][y][x] = 0
			}
		}
	}
	model, err := NewWeightModel(set)
	if err != nil {
		t.Fatalf("NewWeightModel: %v", err)
	}
	for seed := int64(0); seed < 20; seed++ {
		board, queens, _ := model.PlaceQueens(rand.New(rand.NewSource(seed)))
		if queens == 0 {
			t.Fatal("при нулевых весах запасной выбор не поставил ни одного ферзя")
		}
		if queens != int(board.Step) {
			t.Fatalf("queens=%d, Step=%d", queens, board.Step)
		}
	}
}

func TestPickUniformFreeReturnsFreeCell(t *testing.T) {
	board := engine.InitBoard(4)
	board.Cells[0][0] = -1
	board.Cells[1][1] = 1
	chosen, ok := pickUniformFree(board, rand.New(rand.NewSource(1)))
	if !ok {
		t.Fatal("ожидалась свободная клетка")
	}
	if board.Cells[int(chosen.Y)][int(chosen.X)] != 0 {
		t.Fatalf("выбрана несвободная клетка (%d,%d)", chosen.X, chosen.Y)
	}
}
