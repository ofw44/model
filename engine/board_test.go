package engine

import (
	"math/rand"
	"testing"
)

func validatePlacement(t *testing.T, b *Board) {
	t.Helper()
	n := len(b.Cells)
	seenRows := make(map[int]bool)
	seenCols := make(map[int]bool)
	seenDown := make(map[int]bool)
	seenUp := make(map[int]bool)
	queens := 0

	for y := range n {
		for x := range n {
			if b.Cells[y][x] <= 0 {
				continue
			}
			queens++
			if seenRows[y] {
				t.Fatalf("две ферзя в строке %d", y)
			}
			if seenCols[x] {
				t.Fatalf("две ферзя в столбце %d", x)
			}
			if seenDown[y-x+n] {
				t.Fatalf("две ферзя на диагонали y-x=%d", y-x)
			}
			if seenUp[y+x] {
				t.Fatalf("две ферзя на диагонали y+x=%d", y+x)
			}
			seenRows[y] = true
			seenCols[x] = true
			seenDown[y-x+n] = true
			seenUp[y+x] = true
		}
	}
	if queens != len(b.Ranking) {
		t.Fatalf("ферзей на доске %d, в Ranking %d", queens, len(b.Ranking))
	}
	if queens != int(b.Step) {
		t.Fatalf("ферзей %d, Step %d", queens, b.Step)
	}
}

func TestSimRandomProducesValidPartialPlacements(t *testing.T) {
	for seed := int64(0); seed < 20; seed++ {
		board := InitBoard(12)
		board.SimRandom(rand.New(rand.NewSource(seed)))
		validatePlacement(t, board)
		if board.Step > 12 {
			t.Fatalf("Step=%d больше размера доски", board.Step)
		}
	}
}

func TestEmptyCellsCountDoesNotOverflow(t *testing.T) {
	board := InitBoard(20)
	if got := board.EmptyCellsCount(); got != 400 {
		t.Fatalf("свободных клеток %d, ожидалось 400", got)
	}
}
