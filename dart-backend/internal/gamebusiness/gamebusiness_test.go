package gamebusiness

import (
	"math"
	"testing"
)

// polar builds an (x, y) point from a radius in mm and an angle in degrees
// clockwise from the top, the way a player reads the board.
func polar(r, clockwiseDeg float64) (float64, float64) {
	rad := (90 - clockwiseDeg) * math.Pi / 180
	return r * math.Cos(rad), r * math.Sin(rad)
}

func TestScore(t *testing.T) {
	tests := []struct {
		name  string
		r     float64
		angle float64
		want  int
	}{
		{"inner bull", 3, 0, 50},
		{"outer bull", 10, 200, 25},
		{"single 20", 50, 0, 20},
		{"treble 20", 103, 0, 60},
		{"double 20", 166, 0, 40},
		{"single 1 just right of 20", 50, 10, 1},
		{"single 5 just left of 20", 50, -10, 5},
		{"treble 6 on the right", 103, 90, 18},
		{"double 3 at the bottom", 166, 180, 6},
		{"single 11 on the left", 50, 270, 11},
		{"miss outside the double", 175, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, y := polar(tt.r, tt.angle)
			if got := Score(x, y); got != tt.want {
				t.Errorf("Score(%.1f, %.1f) = %d, want %d", x, y, got, tt.want)
			}
		})
	}
}
