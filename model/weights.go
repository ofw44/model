package model

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

// WeightSet — пошаговая карта весов в диапазоне [0,1].
//
// Data[step-1][y][x] — вес клетки (x,y) на шаге step (нумерация с 1).
// Для доски n×n хранится n шагов; это позволяет использовать разные
// распределения для ранних и поздних шагов расстановки.
type WeightSet struct {
	Size   int           `json:"size"`
	Steps  int           `json:"steps"`
	Kind   string        `json:"kind"`
	Source string        `json:"source,omitempty"`
	Data   [][][]float64 `json:"data"`
}

// NewWeightSet проверяет и создаёт набор весов.
func NewWeightSet(size, steps int, kind, source string, data [][][]float64) (*WeightSet, error) {
	set := &WeightSet{
		Size:   size,
		Steps:  steps,
		Kind:   kind,
		Source: source,
		Data:   data,
	}
	if err := set.Validate(); err != nil {
		return nil, err
	}
	return set, nil
}

// UniformWeights создаёт равномерные веса: все клетки на всех шагах равны 1.
func UniformWeights(size int) *WeightSet {
	data := make([][][]float64, size)
	for step := range size {
		data[step] = make([][]float64, size)
		for y := range size {
			data[step][y] = make([]float64, size)
			for x := range size {
				data[step][y][x] = 1
			}
		}
	}
	return &WeightSet{Size: size, Steps: size, Kind: "uniform", Source: "uniform", Data: data}
}

func (w *WeightSet) Validate() error {
	if w == nil {
		return fmt.Errorf("набор весов не должен быть nil")
	}
	if w.Size <= 0 {
		return fmt.Errorf("размер весов должен быть положительным")
	}
	if w.Size > 127 {
		return fmt.Errorf("размер %d не поддерживается: координаты хранятся в int8", w.Size)
	}
	if w.Steps <= 0 {
		return fmt.Errorf("число шагов должно быть положительным")
	}
	if len(w.Data) != w.Steps {
		return fmt.Errorf("len(Data)=%d не совпадает с Steps=%d", len(w.Data), w.Steps)
	}
	for step := range w.Steps {
		if len(w.Data[step]) != w.Size {
			return fmt.Errorf("шаг %d: len(Data)=%d не совпадает с Size=%d", step+1, len(w.Data[step]), w.Size)
		}
		for y := range w.Size {
			if len(w.Data[step][y]) != w.Size {
				return fmt.Errorf("шаг %d, строка %d: длина %d не совпадает с Size=%d", step+1, y, len(w.Data[step][y]), w.Size)
			}
			for x := range w.Size {
				v := w.Data[step][y][x]
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return fmt.Errorf("шаг %d, клетка (%d,%d): вес не является конечным числом", step+1, x, y)
				}
				if v < -1e-9 || v > 1+1e-9 {
					return fmt.Errorf("шаг %d, клетка (%d,%d): вес %g вне диапазона [0,1]", step+1, x, y, v)
				}
			}
		}
	}
	return nil
}

// WeightsForStep возвращает карту весов для шага step (1..Steps).
// Для шагов за пределами набора используется последняя карта.
func (w *WeightSet) WeightsForStep(step int) [][]float64 {
	if w == nil || len(w.Data) == 0 {
		return nil
	}
	idx := step - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(w.Data) {
		idx = len(w.Data) - 1
	}
	return w.Data[idx]
}

// Save записывает веса в JSON. Значения округляются до 5 знаков,
// чтобы файл не разрастался из-за двоичных дробей.
func (w *WeightSet) Save(path string) error {
	if err := w.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("создать каталог весов: %w", err)
	}

	rounded := make([][][]float64, len(w.Data))
	for step := range w.Data {
		rounded[step] = make([][]float64, len(w.Data[step]))
		for y := range w.Data[step] {
			rounded[step][y] = make([]float64, len(w.Data[step][y]))
			for x, v := range w.Data[step][y] {
				rounded[step][y][x] = math.Round(clamp01(v)*1e5) / 1e5
			}
		}
	}

	copySet := *w
	copySet.Data = rounded

	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("создать файл весов: %w", err)
	}
	defer file.Close()

	enc := json.NewEncoder(file)
	if err := enc.Encode(&copySet); err != nil {
		return fmt.Errorf("закодировать веса: %w", err)
	}
	return nil
}

// LoadWeightSet читает веса из JSON.
func LoadWeightSet(path string) (*WeightSet, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("открыть файл весов: %w", err)
	}
	defer file.Close()

	var set WeightSet
	if err := json.NewDecoder(file).Decode(&set); err != nil {
		return nil, fmt.Errorf("декодировать веса: %w", err)
	}
	if err := set.Validate(); err != nil {
		return nil, err
	}
	return &set, nil
}

// Upscale переносит пошаговые веса на доску dstSize×dstSize.
//
// Сначала каждая карта симметризуется по восьми симметриям доски,
// затем интерполируется билинейно в нормированных координатах.
// После этого карты интерполируются по относительному номеру шага:
// u = (step-1)/(Steps-1). Такой перенос предполагает, что пространственный
// паттерн зависит от относительной позиции, а не от абсолютного номера клетки.
func (w *WeightSet) Upscale(dstSize int) (*WeightSet, error) {
	if err := w.Validate(); err != nil {
		return nil, err
	}
	if dstSize <= 0 || dstSize > 127 {
		return nil, fmt.Errorf("неподдерживаемый целевой размер: %d", dstSize)
	}

	srcN := w.Size
	srcSteps := w.Steps

	spatial := make([][][]float64, srcSteps)
	for step := range srcSteps {
		sym := symmetrize(w.Data[step], srcN)
		spatial[step] = bilinearResample(sym, srcN, dstSize)
	}

	dstSteps := dstSize
	out := make([][][]float64, dstSteps)
	for step := 1; step <= dstSteps; step++ {
		var pos float64
		if dstSteps > 1 && srcSteps > 1 {
			pos = float64(step-1) / float64(dstSteps-1) * float64(srcSteps-1)
		}
		lo := int(math.Floor(pos))
		hi := lo + 1
		if hi >= srcSteps {
			hi = srcSteps - 1
		}
		frac := pos - float64(lo)
		out[step-1] = blend(spatial[lo], spatial[hi], frac, dstSize)
	}

	// Билинейная интерполяция сглаживает пики, поэтому после неё
	// нормируем каждый шаг на максимум: веса снова лежат в [0,1],
	// а относительный контраст внутри шага сохраняется.
	for step := range out {
		maxV := 0.0
		for y := range out[step] {
			for x := range out[step][y] {
				if out[step][y][x] > maxV {
					maxV = out[step][y][x]
				}
			}
		}
		if maxV > 0 {
			for y := range out[step] {
				for x := range out[step][y] {
					out[step][y][x] = clamp01(out[step][y][x] / maxV)
				}
			}
		}
	}

	kind := "upscaled_" + w.Kind
	source := fmt.Sprintf("%d->%d", srcN, dstSize)
	if w.Source != "" {
		source = fmt.Sprintf("%s (%s)", source, w.Source)
	}
	return NewWeightSet(dstSize, dstSteps, kind, source, out)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func symmetrize(src [][]float64, n int) [][]float64 {
	out := make([][]float64, n)
	for y := range n {
		out[y] = make([]float64, n)
	}
	for transform := range 8 {
		for y := range n {
			for x := range n {
				tx, ty := transformCoord(x, y, n, transform)
				out[ty][tx] += src[y][x] / 8
			}
		}
	}
	return out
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

func bilinearResample(src [][]float64, srcN, dstN int) [][]float64 {
	out := make([][]float64, dstN)
	for y := range dstN {
		out[y] = make([]float64, dstN)
		sy := (float64(y)+0.5)*float64(srcN)/float64(dstN) - 0.5
		sy = math.Max(0, math.Min(float64(srcN-1), sy))
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		if y1 >= srcN {
			y1 = srcN - 1
		}
		fy := sy - float64(y0)

		for x := range dstN {
			sx := (float64(x)+0.5)*float64(srcN)/float64(dstN) - 0.5
			sx = math.Max(0, math.Min(float64(srcN-1), sx))
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			if x1 >= srcN {
				x1 = srcN - 1
			}
			fx := sx - float64(x0)

			v00 := src[y0][x0]
			v01 := src[y0][x1]
			v10 := src[y1][x0]
			v11 := src[y1][x1]
			top := v00*(1-fx) + v01*fx
			bottom := v10*(1-fx) + v11*fx
			out[y][x] = clamp01(top*(1-fy) + bottom*fy)
		}
	}
	return out
}

func blend(a, b [][]float64, frac float64, n int) [][]float64 {
	out := make([][]float64, n)
	for y := range n {
		out[y] = make([]float64, n)
		for x := range n {
			out[y][x] = clamp01(a[y][x]*(1-frac) + b[y][x]*frac)
		}
	}
	return out
}
