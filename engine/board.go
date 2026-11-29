package engine

import (
	"fmt"
)

// Board хранит расстановку ферзей.
//
// Соглашение о значениях клеток:
//
//	0  — клетка свободна;
//
// -1  — клетка атакована;
// >0  — номер хода, которым в клетку поставлен ферзь.
type Board struct {
	Cells   [][]int8
	Step    int8
	Ranking []Coordinate
}

// InitBoard создаёт пустую доску size×size.
func InitBoard(size int) *Board {
	b := &Board{}
	b.Cells = make([][]int8, size)
	for i := range b.Cells {
		b.Cells[i] = make([]int8, size)
	}
	return b
}

// Print печатает доску в терминал.
func (b *Board) Print() {
	for _, row := range b.Cells {
		fmt.Println("")
		fmt.Print("|")
		for _, col := range row {
			switch {
			case col == 0:
				fmt.Print(" |")
			case col == -1:
				fmt.Print("x|")
			default:
				fmt.Printf("%d|", col)
			}
		}
	}
	fmt.Println()
}

// Set записывает значение в клетку и добавляет ферзя в Ranking.
func (b *Board) Set(x, y, value int8) {
	b.Cells[y][x] = value
	if value > 0 {
		b.Ranking = append(b.Ranking, Coordinate{x, y})
	}
}

// DrawAttackedLine помечает строку, столбец и диагонали, которые атакует ферзь.
func (b *Board) DrawAttackedLine(x, y int) {
	n := len(b.Cells)

	for j := range n {
		if j != x {
			b.Cells[y][j] = -1
		}
	}
	for i := range n {
		if i != y {
			b.Cells[i][x] = -1
		}
	}

	for i, j := y+1, x+1; i < n && j < n; i, j = i+1, j+1 {
		b.Cells[i][j] = -1
	}
	for i, j := y-1, x+1; i >= 0 && j < n; i, j = i-1, j+1 {
		b.Cells[i][j] = -1
	}
	for i, j := y-1, x-1; i >= 0 && j >= 0; i, j = i-1, j-1 {
		b.Cells[i][j] = -1
	}
	for i, j := y+1, x-1; i < n && j >= 0; i, j = i+1, j-1 {
		b.Cells[i][j] = -1
	}
}

// EmptyCellsCount возвращает число свободных клеток.
// Возвращается int, потому что на доске 20×20 свободных клеток до 400,
// а int8 переполняется уже на 128.
func (b *Board) EmptyCellsCount() int {
	count := 0
	for _, row := range b.Cells {
		for _, cell := range row {
			if cell == 0 {
				count++
			}
		}
	}
	return count
}

// EmptyCells возвращает список свободных клеток в порядке обхода строк.
func (b *Board) EmptyCells() []Coordinate {
	crd := make([]Coordinate, 0, len(b.Cells)*len(b.Cells))
	for y, row := range b.Cells {
		for x, cell := range row {
			if cell == 0 {
				crd = append(crd, Coordinate{int8(x), int8(y)})
			}
		}
	}
	return crd
}
