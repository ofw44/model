package analytics

import (
	"encoding/json"
	"fmt"
	"modul/engine"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
)

const differenceScale uint64 = 100_000

type HeatMap struct {
	Cells [][]atomic.Uint64
}

func NewHeatMap(size int) *HeatMap {
	cells := make([][]atomic.Uint64, size)
	for i := range cells {
		cells[i] = make([]atomic.Uint64, size)
	}
	return &HeatMap{Cells: cells}
}

func (h *HeatMap) AddBoard(board *engine.Board) {
	for y, row := range board.Cells {
		for x, value := range row {
			if value > 0 {
				h.Cells[y][x].Add(1)
			}
		}
	}
}

func (h *HeatMap) AddFirstQueen(board *engine.Board) {
	for y, row := range board.Cells {
		for x, value := range row {
			if value == 1 {
				h.Cells[y][x].Add(1)
				return
			}
		}
	}
}

func (h *HeatMap) Normalize() [][]float64 {
	normalized := make([][]float64, len(h.Cells))
	var max uint64

	for y := range h.Cells {
		normalized[y] = make([]float64, len(h.Cells[y]))
		for x := range h.Cells[y] {
			if value := h.Cells[y][x].Load(); value > max {
				max = value
			}
		}
	}

	if max == 0 {
		return normalized
	}

	maxFloat := float64(max)
	for y := range h.Cells {
		for x := range h.Cells[y] {
			normalized[y][x] = float64(h.Cells[y][x].Load()) / maxFloat
		}
	}

	return normalized
}

func (h *HeatMap) Save() error {
	if err := os.MkdirAll("./model", 0755); err != nil {
		return fmt.Errorf("create model directory: %w", err)
	}

	data := make([][]uint64, len(h.Cells))
	for y := range h.Cells {
		data[y] = make([]uint64, len(h.Cells[y]))
		for x := range h.Cells[y] {
			data[y][x] = h.Cells[y][x].Load()
		}
	}

	file, err := os.Create(filepath.Join(".", "model", "heatmap.json"))
	if err != nil {
		return fmt.Errorf("create heatmap file: %w", err)
	}
	defer file.Close()

	if err := json.NewEncoder(file).Encode(data); err != nil {
		return fmt.Errorf("encode heatmap: %w", err)
	}

	return nil
}

func (h *HeatMap) Upload() error {
	file, err := os.Open(filepath.Join(".", "model", "heatmap.json"))
	if err != nil {
		return fmt.Errorf("open heatmap file: %w", err)
	}
	defer file.Close()

	var data [][]uint64
	if err := json.NewDecoder(file).Decode(&data); err != nil {
		return fmt.Errorf("decode heatmap: %w", err)
	}

	cells := make([][]atomic.Uint64, len(data))
	for y := range data {
		cells[y] = make([]atomic.Uint64, len(data[y]))
		for x, value := range data[y] {
			cells[y][x].Store(value)
		}
	}

	h.Cells = cells
	return nil
}

type Simulation struct {
	Name              string
	HeatMap           *HeatMap // все ферзи всех запусков
	SuccessfulHeatMap *HeatMap // ферзи успешных запусков
	FailedHeatMap     *HeatMap // ферзи неудачных запусков
	FirstQueenSuccess *HeatMap // первый ферзь успешных запусков
	Unique            sync.Map

	BoardCount   atomic.Uint64
	SuccessCount atomic.Uint64

	outcomesMu sync.Mutex
	outcomes   map[int8]uint64
}

func NewSimulation(name string, size int) *Simulation {
	return &Simulation{
		Name:              name,
		HeatMap:           NewHeatMap(size),
		SuccessfulHeatMap: NewHeatMap(size),
		FailedHeatMap:     NewHeatMap(size),
		FirstQueenSuccess: NewHeatMap(size),
		outcomes:          make(map[int8]uint64),
	}
}

// Run выполняет count независимых запусков.
// makeBoard должен каждый раз создавать новую доску.
func (s *Simulation) Run(
	count int,
	workers int,
	makeBoard func() *engine.Board,
	simulate func(*engine.Board),
) {
	if count <= 0 || workers <= 0 {
		return
	}

	jobs := make(chan struct{}, workers)
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for range jobs {
				board := makeBoard()
				simulate(board)

				s.BoardCount.Add(1)

				s.outcomesMu.Lock()
				s.outcomes[board.Step]++
				s.outcomesMu.Unlock()

				if int(board.Step) == len(board.Cells) {
					s.SuccessCount.Add(1)
					s.SuccessfulHeatMap.AddBoard(board)
					s.FirstQueenSuccess.AddFirstQueen(board)
				} else {
					s.FailedHeatMap.AddBoard(board)
				}

				s.HeatMap.AddBoard(board)

				key := canonicalKey(board)
				s.Unique.LoadOrStore(key, struct{}{})
			}
		}()
	}

	for i := 0; i < count; i++ {
		jobs <- struct{}{}
	}

	close(jobs)
	wg.Wait()
}

// DifferenceHeatMap отдельно нормализует карты успешных и неудачных запусков,
// затем вычитает неудачную карту из успешной.
//
// Нормализованные значения лежат в диапазоне [0, 1].
// Отрицательная разность обрезается до 0, так как результат хранится в uint64.
// Для сохранения дробной части разность умножается на differenceScale.
func (s *Simulation) DifferenceHeatMap() [][]uint64 {
	totalRuns := s.BoardCount.Load()
	successRuns := s.SuccessCount.Load()
	failedRuns := totalRuns - successRuns

	size := len(s.SuccessfulHeatMap.Cells)
	rawDiff := make([][]float64, size)

	if successRuns == 0 || failedRuns == 0 {
		return make([][]uint64, size)
	}

	var minDiff, maxDiff float64
	first := true

	for y := 0; y < size; y++ {
		rowSize := len(s.SuccessfulHeatMap.Cells[y])
		rawDiff[y] = make([]float64, rowSize)

		for x := 0; x < rowSize; x++ {
			successProb := float64(s.SuccessfulHeatMap.Cells[y][x].Load()) / float64(successRuns)
			failedProb := float64(s.FailedHeatMap.Cells[y][x].Load()) / float64(failedRuns)

			diff := successProb - failedProb
			rawDiff[y][x] = diff

			if first || diff < minDiff {
				minDiff = diff
			}
			if first || diff > maxDiff {
				maxDiff = diff
			}
			first = false
		}
	}

	result := make([][]uint64, size)
	span := maxDiff - minDiff

	// baseline ∈ (0, 1): насколько сильно мы доверяем разнице.
	// 0.3 означает, что даже самая «неудачная» клетка получит вес 0.3, а лучшая — 1.0.
	const baseline = 0.3

	for y := 0; y < size; y++ {
		rowSize := len(rawDiff[y])
		result[y] = make([]uint64, rowSize)

		for x := 0; x < rowSize; x++ {
			var norm float64
			if span > 0 {
				// Переводим diff из [minDiff, maxDiff] в [baseline, 1.0]
				norm = baseline + (1.0-baseline)*((rawDiff[y][x]-minDiff)/span)
			} else {
				norm = 1.0
			}
			result[y][x] = uint64(norm*float64(differenceScale) + 0.5)
		}
	}

	return result
}
func DifferenceToHeatMap(diff [][]uint64) *HeatMap {
	hm := NewHeatMap(len(diff))

	for y, row := range diff {
		if y >= len(hm.Cells) {
			break
		}
		if len(row) != len(hm.Cells[y]) {
			hm.Cells[y] = make([]atomic.Uint64, len(row))
		}
		for x, value := range row {
			hm.Cells[y][x].Store(value)
		}
	}

	return hm
}
func canonicalKey(board *engine.Board) string {
	n := len(board.Cells)
	var best string

	for transform := 0; transform < 8; transform++ {
		cells := make([]byte, n*n)

		for y, row := range board.Cells {
			for x, value := range row {
				if value <= 0 {
					continue
				}

				tx, ty := transformCoord(x, y, n, transform)
				cells[ty*n+tx] = 1
			}
		}

		key := string(cells)
		if transform == 0 || key < best {
			best = key
		}
	}

	return best
}

func transformCoord(x, y, n, transform int) (int, int) {
	switch transform {
	case 0: // исходная
		return x, y
	case 1: // поворот 90°
		return n - 1 - y, x
	case 2: // поворот 180°
		return n - 1 - x, n - 1 - y
	case 3: // поворот 270°
		return y, n - 1 - x
	case 4: // отражение по вертикали
		return n - 1 - x, y
	case 5:
		return n - 1 - y, n - 1 - x
	case 6: // отражение по горизонтали
		return x, n - 1 - y
	default:
		return y, x
	}
}

func (s *Simulation) Print() {
	size := len(s.HeatMap.Cells)

	fmt.Printf("Симуляция: %s\n", s.Name)
	fmt.Printf("Размер доски: %d\n", size)
	fmt.Printf("Всего симуляций: %d\n", s.BoardCount.Load())
	fmt.Printf("Успешных симуляций: %d\n", s.SuccessCount.Load())
	fmt.Printf("Уникальных расстановок с учётом симметрий: %d\n", s.uniqueCount())

	fmt.Println("\nHeatmap — число попаданий ферзя в клетку:")

	printHeatMap("Все ферзи во всех запусках:", s.HeatMap)
	printHeatMap("Все ферзи в успешных запусках:", s.SuccessfulHeatMap)
	printHeatMap("Все ферзи в неудачных запусках:", s.FailedHeatMap)
	printDifferenceHeatMap(
		"Разность нормализованных карт: успешные минус неудачные:",
		s.DifferenceHeatMap(),
	)
	printHeatMap("Первый ферзь в успешных запусках:", s.FirstQueenSuccess)

	s.outcomesMu.Lock()
	outcomes := make(map[int8]uint64, len(s.outcomes))
	for step, count := range s.outcomes {
		outcomes[step] = count
	}
	s.outcomesMu.Unlock()

	steps := make([]int, 0, len(outcomes))
	for step := range outcomes {
		steps = append(steps, int(step))
	}
	sort.Ints(steps)

	fmt.Println("\nРезультаты по количеству ферзей:")
	for _, step := range steps {
		count := outcomes[int8(step)]
		fmt.Printf("Ферзей: %d\tЗапусков: %d\n", step, count)
	}
}

func (s *Simulation) uniqueCount() uint64 {
	var count uint64

	s.Unique.Range(func(_, _ any) bool {
		count++
		return true
	})

	return count
}

func heatColor(t float64) (r, g, b int) {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}

	stops := [][3]int{
		{40, 80, 220},
		{30, 200, 220},
		{255, 220, 40},
		{230, 40, 30},
	}

	position := t * float64(len(stops)-1)
	index := int(position)

	if index >= len(stops)-1 {
		last := stops[len(stops)-1]
		return last[0], last[1], last[2]
	}

	fraction := position - float64(index)
	left := stops[index]
	right := stops[index+1]

	r = int(float64(left[0]) + fraction*float64(right[0]-left[0]))
	g = int(float64(left[1]) + fraction*float64(right[1]-left[1]))
	b = int(float64(left[2]) + fraction*float64(right[2]-left[2]))

	return r, g, b
}

func printHeatMap(title string, h *HeatMap) {
	fmt.Println("\n" + title)

	maxCount := uint64(0)
	cellWidth := 1

	for _, row := range h.Cells {
		for _, cell := range row {
			value := cell.Load()
			if value > maxCount {
				maxCount = value
			}
			if width := len(fmt.Sprint(value)); width > cellWidth {
				cellWidth = width
			}
		}
	}

	useColor := os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"

	for _, row := range h.Cells {
		for x, cell := range row {
			if x > 0 {
				fmt.Print(" ")
			}

			value := cell.Load()
			text := fmt.Sprintf("%*d", cellWidth, value)

			if useColor && maxCount > 0 {
				r, g, b := heatColor(float64(value) / float64(maxCount))
				fmt.Printf("\x1b[38;2;%d;%d;%dm%s\x1b[0m", r, g, b, text)
			} else {
				fmt.Print(text)
			}
		}
		fmt.Println()
	}
}

func printDifferenceHeatMap(title string, cells [][]uint64) {
	fmt.Println("\n" + title)

	cellWidth := 1
	var maxVal uint64

	for _, row := range cells {
		for _, value := range row {
			if value > maxVal {
				maxVal = value
			}
			if width := len(fmt.Sprint(value)); width > cellWidth {
				cellWidth = width
			}
		}
	}

	useColor := os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"

	for _, row := range cells {
		for x, value := range row {
			if x > 0 {
				fmt.Print(" ")
			}

			text := fmt.Sprintf("%*d", cellWidth, value)

			if useColor {
				var intensity float64
				if maxVal > 0 {
					intensity = float64(value) / float64(maxVal)
				}
				r, g, b := heatColor(intensity)
				fmt.Printf("\x1b[38;2;%d;%d;%dm%s\x1b[0m", r, g, b, text)
			} else {
				fmt.Print(text)
			}
		}
		fmt.Println()
	}
}
