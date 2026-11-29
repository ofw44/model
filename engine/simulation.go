package engine

import (
	"math"
	"math/rand"
)

type Coordinate struct {
	X int8
	Y int8
}

// SimRandom выполняет случайную последовательную расстановку ферзей.
// На каждом шаге равномерно выбирается одна из свободных клеток.
// Выбор сделан резервуарной выборкой, чтобы не выделять срез всех
// свободных клеток на каждом шаге.
func (b *Board) SimRandom(rng *rand.Rand) *Board {
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	for int(b.Step) < len(b.Cells) {
		free := 0
		var choose Coordinate
		for y, row := range b.Cells {
			for x, cell := range row {
				if cell != 0 {
					continue
				}
				free++
				if rng.Intn(free) == 0 {
					choose = Coordinate{X: int8(x), Y: int8(y)}
				}
			}
		}
		if free == 0 {
			break
		}
		b.Step++
		b.Set(choose.X, choose.Y, b.Step)
		b.DrawAttackedLine(int(choose.X), int(choose.Y))
	}
	return b
}

// SimAnnealing ищет расстановку методом имитации отжига.
// Метод не используется в основном эксперименте и оставлен как отдельный решатель.
func (b *Board) SimAnnealing(
	rng *rand.Rand,
	iterations int,
) *Board {
	startTemp := float64(2)
	endTemp := 0.01
	n := len(b.Cells)
	if n == 0 || iterations <= 0 || rng == nil {
		return b
	}

	rows := make([]int, n)
	for col := range rows {
		rows[col] = rng.Intn(n)
	}

	bestRows := append([]int(nil), rows...)
	bestConflicts := countConflicts(rows)
	currentConflicts := bestConflicts

	for i := range iterations {
		progress := float64(i) / float64(iterations-1)
		if iterations == 1 {
			progress = 1
		}
		temp := startTemp * math.Pow(endTemp/startTemp, progress)

		col := rng.Intn(n)
		oldRow := rows[col]

		newRow := rng.Intn(n - 1)
		if newRow >= oldRow {
			newRow++
		}

		rows[col] = newRow
		newConflicts := countConflicts(rows)
		delta := newConflicts - currentConflicts

		accept := delta <= 0
		if !accept {
			probability := math.Exp(-float64(delta) / temp)
			accept = rng.Float64() < probability
		}

		if accept {
			currentConflicts = newConflicts
		} else {
			rows[col] = oldRow
		}

		if currentConflicts < bestConflicts {
			bestConflicts = currentConflicts
			copy(bestRows, rows)
		}

		if bestConflicts == 0 {
			break
		}
	}

	b.Step = 0
	b.Ranking = nil
	for y := range b.Cells {
		for x := range b.Cells[y] {
			b.Cells[y][x] = 0
		}
	}

	for col, row := range bestRows {
		safe := true
		for _, queen := range b.Ranking {
			qx, qy := int(queen.X), int(queen.Y)
			if qy == row || abs(col-qx) == abs(row-qy) {
				safe = false
				break
			}
		}
		if safe {
			b.Step++
			b.Set(int8(col), int8(row), b.Step)
		}
	}

	for _, queen := range b.Ranking {
		b.DrawAttackedLine(int(queen.X), int(queen.Y))
	}

	return b
}

func countConflicts(rows []int) int {
	conflicts := 0
	for col1 := range len(rows) {
		for col2 := col1 + 1; col2 < len(rows); col2++ {
			sameRow := rows[col1] == rows[col2]
			sameDiagonal := abs(col1-col2) == abs(rows[col1]-rows[col2])
			if sameRow || sameDiagonal {
				conflicts++
			}
		}
	}
	return conflicts
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
