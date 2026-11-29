package analytics

import (
	"fmt"
	"math"
	"math/rand"
	"modul/engine"
	"os"
	"sort"
	"sync"
	"sync/atomic"
)

// HeatMap — агрегированная карта попаданий ферзей в клетки.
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

func (h *HeatMap) AddCell(x, y int) {
	h.Cells[y][x].Add(1)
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

// Normalize возвращает карту, нормированную на максимум.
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

// StepCounts хранит счётчики попаданий по шагам.
//
// counts[(step-1)*n*n + y*n + x] — сколько раз клетка (x,y) была занята
// ровно на шаге step. reach[step-1] — сколько досок вообще дошли до шага step.
// Такая схема позволяет считать условные вероятности p(cell | step), а не
// смешивать шаги с разным числом поставленных ферзей.
type StepCounts struct {
	size   int
	steps  int
	counts []atomic.Uint64
	reach  []atomic.Uint64
}

func NewStepCounts(size int) *StepCounts {
	if size < 0 {
		size = 0
	}
	return &StepCounts{
		size:   size,
		steps:  size,
		counts: make([]atomic.Uint64, size*size*size),
		reach:  make([]atomic.Uint64, size),
	}
}

func (s *StepCounts) Size() int  { return s.size }
func (s *StepCounts) Steps() int { return s.steps }

func (s *StepCounts) Add(step, x, y int) {
	if s == nil || step < 1 || step > s.steps || x < 0 || x >= s.size || y < 0 || y >= s.size {
		return
	}
	idx := (step-1)*s.size*s.size + y*s.size + x
	s.counts[idx].Add(1)
	s.reach[step-1].Add(1)
}

func (s *StepCounts) Count(step, x, y int) uint64 {
	if s == nil || step < 1 || step > s.steps || x < 0 || x >= s.size || y < 0 || y >= s.size {
		return 0
	}
	return s.counts[(step-1)*s.size*s.size+y*s.size+x].Load()
}

func (s *StepCounts) Reach(step int) uint64 {
	if s == nil || step < 1 || step > s.steps {
		return 0
	}
	return s.reach[step-1].Load()
}

type Simulation struct {
	Name              string
	Size              int
	HeatMap           *HeatMap
	SuccessfulHeatMap *HeatMap
	FailedHeatMap     *HeatMap
	FirstQueenSuccess *HeatMap
	SuccessSteps      *StepCounts
	FailedSteps       *StepCounts
	Unique            sync.Map

	BoardCount   atomic.Uint64
	SuccessCount atomic.Uint64

	outcomesMu sync.Mutex
	outcomes   map[int]uint64
}

func NewSimulation(name string, size int) *Simulation {
	return &Simulation{
		Name:              name,
		Size:              size,
		HeatMap:           NewHeatMap(size),
		SuccessfulHeatMap: NewHeatMap(size),
		FailedHeatMap:     NewHeatMap(size),
		FirstQueenSuccess: NewHeatMap(size),
		SuccessSteps:      NewStepCounts(size),
		FailedSteps:       NewStepCounts(size),
		outcomes:          make(map[int]uint64),
	}
}

// Run выполняет count независимых случайных расстановок.
//
// simulate обязан использовать переданный rng: это делает прогон
// воспроизводимым и не создаёт гонок за глобальный rand.
func (s *Simulation) Run(
	count int,
	workers int,
	seed int64,
	makeBoard func() *engine.Board,
	simulate func(*engine.Board, *rand.Rand),
) error {
	if count <= 0 || workers <= 0 {
		return fmt.Errorf("count и workers должны быть положительными")
	}
	if s == nil || s.Size <= 0 {
		return fmt.Errorf("симуляция не инициализирована")
	}
	if makeBoard == nil || simulate == nil {
		return fmt.Errorf("makeBoard и simulate не должны быть nil")
	}
	if workers > count {
		workers = count
	}

	jobs := make(chan int, workers)
	var wg sync.WaitGroup

	for w := range workers {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()

			for index := range jobs {
				// Сид зависит от номера прогона, а не от воркера:
				// результат не зависит от планировщика goroutine.
				rng := rand.New(rand.NewSource(seed + int64(index)*2654435761))
				board := makeBoard()
				simulate(board, rng)

				s.BoardCount.Add(1)
				success := int(board.Step) == len(board.Cells)

				s.outcomesMu.Lock()
				s.outcomes[int(board.Step)]++
				s.outcomesMu.Unlock()

				if success {
					s.SuccessCount.Add(1)
					s.SuccessfulHeatMap.AddBoard(board)
					if len(board.Ranking) > 0 {
						first := board.Ranking[0]
						s.FirstQueenSuccess.AddCell(int(first.X), int(first.Y))
					}
				} else {
					s.FailedHeatMap.AddBoard(board)
				}
				s.HeatMap.AddBoard(board)

				for i, queen := range board.Ranking {
					step := i + 1
					if success {
						s.SuccessSteps.Add(step, int(queen.X), int(queen.Y))
					} else {
						s.FailedSteps.Add(step, int(queen.X), int(queen.Y))
					}
				}

				if success {
					// Уникальность имеет смысл только для полных расстановок:
					// частичные доски разных прогонов слишком легко совпадают.
					s.Unique.LoadOrStore(canonicalKey(board), struct{}{})
				}
			}
		}(w)
	}

	for i := range count {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	return nil
}

// SuccessWeights возвращает пошаговые веса успешных расстановок в [0,1].
//
// p(step, cell) = count(step, cell) / reach(step).
// Деление на reach, а не на общее число прогонов, убирает смешение
// пространственного эффекта с глубиной расстановки.
func (s *Simulation) SuccessWeights() ([][][]float64, error) {
	if s == nil || s.Size <= 0 {
		return nil, fmt.Errorf("симуляция не инициализирована")
	}
	if s.SuccessCount.Load() == 0 {
		return nil, fmt.Errorf("нет успешных прогонов: веса успехов не определены")
	}

	n := s.Size
	weights := make([][][]float64, n)
	for step := 1; step <= n; step++ {
		reach := s.SuccessSteps.Reach(step)
		if reach == 0 {
			return nil, fmt.Errorf("на шаг %d не дошёл ни один успешный прогон", step)
		}
		row := make([][]float64, n)
		maxP := 0.0
		for y := range n {
			row[y] = make([]float64, n)
			for x := range n {
				p := float64(s.SuccessSteps.Count(step, x, y)) / float64(reach)
				row[y][x] = p
				if p > maxP {
					maxP = p
				}
			}
		}
		// Приводим карту шага к [0,1] с максимумом 1: без этого
		// динамическая нижняя граница веса почти полностью подавляет карту.
		if maxP > 0 {
			for y := range n {
				for x := range n {
					row[y][x] /= maxP
				}
			}
		}
		weights[step-1] = row
	}
	return weights, nil
}

// DifferenceWeights считает контраст успешных и неудачных расстановок
// и нормирует его в [0,1] отдельно для каждого шага.
//
// pS = (countS + alpha/N) / (reachS + alpha)
// pF = (countF + alpha/N) / (reachF + alpha)
// d  = pS - pF
// w  = (d - min(d)) / (max(d) - min(d))
//
// alpha — сглаживание, N = n*n. Если на шаге нет одной из групп, берутся
// веса предыдущего шага; для последнего шага это ожидаемая ситуация,
// потому что неудачный прогон не доходит до n ферзей.
func (s *Simulation) DifferenceWeights(alpha float64) ([][][]float64, error) {
	if s == nil || s.Size <= 0 {
		return nil, fmt.Errorf("симуляция не инициализирована")
	}
	if s.SuccessCount.Load() == 0 {
		return nil, fmt.Errorf("нет успешных прогонов: контраст не определен")
	}
	if failed := s.BoardCount.Load() - s.SuccessCount.Load(); failed == 0 {
		return nil, fmt.Errorf("нет неудачных прогонов: контраст не определен")
	}
	if alpha < 0 {
		return nil, fmt.Errorf("alpha не должна быть отрицательной")
	}

	n := s.Size
	weights := make([][][]float64, n)
	prev := make([][]float64, n)
	for y := range n {
		prev[y] = make([]float64, n)
	}

	for step := 1; step <= n; step++ {
		reachS := s.SuccessSteps.Reach(step)
		reachF := s.FailedSteps.Reach(step)

		if reachS == 0 || reachF == 0 {
			// Одна из групп отсутствует. Для последнего шага это норма:
			// неудачный прогон не может дойти до n ферзей. Используем
			// предыдущий шаг, чтобы не вводить произвольную карту.
			row := make([][]float64, n)
			for y := range n {
				row[y] = append([]float64(nil), prev[y]...)
			}
			weights[step-1] = row
			prev = row
			continue
		}

		row := make([][]float64, n)
		minD := math.Inf(1)
		maxD := math.Inf(-1)
		raw := make([][]float64, n)

		for y := range n {
			row[y] = make([]float64, n)
			raw[y] = make([]float64, n)
			for x := range n {
				pS := (float64(s.SuccessSteps.Count(step, x, y)) + alpha/float64(n*n)) / (float64(reachS) + alpha)
				pF := (float64(s.FailedSteps.Count(step, x, y)) + alpha/float64(n*n)) / (float64(reachF) + alpha)
				d := pS - pF
				raw[y][x] = d
				if d < minD {
					minD = d
				}
				if d > maxD {
					maxD = d
				}
			}
		}

		span := maxD - minD
		for y := range n {
			for x := range n {
				if span <= 1e-15 {
					row[y][x] = 0.5
				} else {
					row[y][x] = (raw[y][x] - minD) / span
				}
			}
		}

		weights[step-1] = row
		prev = row
	}

	return weights, nil
}

func (s *Simulation) uniqueCount() uint64 {
	var count uint64
	s.Unique.Range(func(_, _ any) bool {
		count++
		return true
	})
	return count
}

// UniqueCount — число уникальных полных расстановок с точностью до симметрий.
func (s *Simulation) UniqueCount() uint64 { return s.uniqueCount() }

// Outcomes возвращает копию распределения числа поставленных ферзей.
func (s *Simulation) Outcomes() map[int]uint64 {
	s.outcomesMu.Lock()
	defer s.outcomesMu.Unlock()
	out := make(map[int]uint64, len(s.outcomes))
	for step, count := range s.outcomes {
		out[step] = count
	}
	return out
}

func canonicalKey(board *engine.Board) string {
	n := len(board.Cells)
	var best string

	for transform := range 8 {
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
	case 0:
		return x, y
	case 1:
		return n - 1 - y, x
	case 2:
		return n - 1 - x, n - 1 - y
	case 3:
		return y, n - 1 - x
	case 4:
		return n - 1 - x, y
	case 5:
		return n - 1 - y, n - 1 - x
	case 6:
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
	fmt.Printf("Уникальных полных расстановок с учётом симметрий: %d\n", s.uniqueCount())

	fmt.Println("\nHeatmap — число попаданий ферзя в клетку:")
	printHeatMap("Все ферзи во всех запусках:", s.HeatMap)
	printHeatMap("Все ферзи в успешных запусках:", s.SuccessfulHeatMap)
	printHeatMap("Все ферзи в неудачных запусках:", s.FailedHeatMap)
	printHeatMap("Первый ферзь в успешных запусках:", s.FirstQueenSuccess)

	s.outcomesMu.Lock()
	outcomes := make(map[int]uint64, len(s.outcomes))
	for step, count := range s.outcomes {
		outcomes[step] = count
	}
	s.outcomesMu.Unlock()

	steps := make([]int, 0, len(outcomes))
	for step := range outcomes {
		steps = append(steps, step)
	}
	sort.Ints(steps)

	fmt.Println("\nРезультаты по количеству ферзей:")
	for _, step := range steps {
		fmt.Printf("Ферзей: %d\tЗапусков: %d\n", step, outcomes[step])
	}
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
	for y := range h.Cells {
		for x := range h.Cells[y] {
			value := h.Cells[y][x].Load()
			if value > maxCount {
				maxCount = value
			}
			if width := len(fmt.Sprint(value)); width > cellWidth {
				cellWidth = width
			}
		}
	}

	useColor := os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"

	for y := range h.Cells {
		for x := range h.Cells[y] {
			if x > 0 {
				fmt.Print(" ")
			}
			value := h.Cells[y][x].Load()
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
