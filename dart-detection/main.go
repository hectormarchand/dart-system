package main

import (
	"dart-detection/internal/config"
	"dart-detection/internal/pipeline"
)

func main() {
	cfg := config.Load()

	p := pipeline.New(cfg)
	p.Run()
}
