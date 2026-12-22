// Package gamebusiness holds the dart-rules state machine: turn order, round
// progression and win detection. It is kept free of persistence concerns so it
// can be reused by both the game and dart-hit services.
package gamebusiness

import (
	"math"

	"dart-backend/internal/types"
)

const (
	throwsPerRound = 3
	totalRounds    = 15
)

type Service struct{}

func New() *Service {
	return &Service{}
}

// ExecuteOneStepInGame moves the game from one state to the next based on
// dart rules: detect a winner, end a round, or advance to the next player.
func (s *Service) ExecuteOneStepInGame(game *types.DartGame) *types.DartGame {
	currentPlayer := &game.Players[game.CurrentPlayerIndex]

	if currentPlayer.Score == 0 {
		winner := *currentPlayer
		game.Winner = &winner
		game.Active = false
		return game
	}

	if isEndOfRoundForPlayer(currentPlayer) {
		if isEndOfCurrentRound(game) {
			if game.CurrentRound == totalRounds {
				game.Active = false
				return game
			}

			game.CurrentRound++
			for i := range game.Players {
				game.Players[i].NbOfDartsThrownThisRound = 0
				game.Players[i].ScoreThisRound = 0
			}
		}

		game.CurrentPlayerIndex = (game.CurrentPlayerIndex + 1) % len(game.Players)
	}

	return game
}

func isEndOfRoundForPlayer(player *types.DartPlayer) bool {
	return player.NbOfDartsThrownThisRound >= throwsPerRound
}

func isEndOfCurrentRound(game *types.DartGame) bool {
	return game.CurrentPlayerIndex == len(game.Players)-1
}

// Standard board radii in mm (WDF/BDO), measured from the centre.
const (
	innerBullRadius   = 6.35
	outerBullRadius   = 15.9
	trebleInnerRadius = 99
	trebleOuterRadius = 107
	doubleInnerRadius = 162
	doubleOuterRadius = 170
)

// segments lists the numbers clockwise starting from the top (20).
var segments = [20]int{20, 1, 18, 4, 13, 6, 10, 15, 2, 17, 3, 19, 7, 16, 8, 11, 14, 9, 12, 5}

// Score returns the points of a hit at (x, y) mm from the board centre, x to
// the right and y up.
func Score(x, y float64) int {
	r := math.Hypot(x, y)
	switch {
	case r <= innerBullRadius:
		return 50
	case r <= outerBullRadius:
		return 25
	case r > doubleOuterRadius:
		return 0
	}

	// Degrees clockwise from the top, shifted by half a segment so 20 spans [0, 18).
	angle := math.Mod(90-math.Atan2(y, x)*180/math.Pi+9+720, 360)
	points := segments[int(angle/18)%20]

	switch {
	case r >= doubleInnerRadius:
		return points * 2
	case r >= trebleInnerRadius && r <= trebleOuterRadius:
		return points * 3
	}
	return points
}
