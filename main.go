package main

import (
	"fmt"
	"modul/analytics"
	"modul/engine"
	"modul/model"
	"time"
)

func main() {
	count := 1000_000
	size := 20
	workers := 32
	randomSimulation := analytics.NewSimulation("random", size)
	start := time.Now()
	randomSimulation.Run(
		count,
		workers,
		func() *engine.Board {
			return engine.InitBoard(size)
		},
		func(board *engine.Board) {
			board.SimRandom()
		},
	)
	fmt.Println("Симуляция заняла:")
	print(time.Since(start).String())
	randomSimulation.Print()
	println("--------------------------------")

	//err := randomSimulation.SuccessfulHeatMap.Upload()
	//if err != nil {
	//	print("error uploading heatmap:", err)
	//}
	start = time.Now()

	mdl := model.NewWeightModel(randomSimulation.SuccessfulHeatMap)
	err := model.RunSimulations(mdl, size, count)
	if err != nil {
		print("error running simulations:", err.Error())
	}
	fmt.Print("Симуляция заняла:")
	print(time.Since(start).String())
	println()
	println("--------------------------------")
	start = time.Now()
	mdlOne := model.NewWeightModel(analytics.DifferenceToHeatMap(randomSimulation.DifferenceHeatMap()))
	err = model.RunSimulationsQuadTree(mdlOne, size, count)
	if err != nil {
		print("error running simulations:", err.Error())
	}
	fmt.Print("Симуляция заняла:")
	println(time.Since(start).String())
	println("Tree модель с successful heatmap")
	err = model.RunSimulationsQuadTree(mdl, size, count)
	if err != nil {
		print("error running simulations:", err.Error())
	}
}
