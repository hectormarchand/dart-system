package types

type DartGameType string

const (
	Game301 DartGameType = "301"
	Game501 DartGameType = "501"
	Game701 DartGameType = "701"
)

type DartPlayer struct {
	Name                     string  `json:"name"`
	Score                    int     `json:"score"`
	ScoreIncludingBust       int     `json:"scoreIncludingBust"`
	ScoreThisRound           int     `json:"scoreThisRound"`
	Ppd                      float64 `json:"ppd"`
	NbOfDartsThrownThisRound int     `json:"nbOfDartsThrownThisRound"`
	NbOfDartsThrownTotal     int     `json:"nbOfDartsThrownTotal"`
}

type DartGame struct {
	ID                 int64        `json:"_id"`
	Players            []DartPlayer `json:"players"`
	Winner             *DartPlayer  `json:"winner,omitempty"`
	GameType           DartGameType `json:"gameType"`
	TotalRound         int          `json:"totalRound"`
	CurrentRound       int          `json:"currentRound"`
	Active             bool         `json:"active"`
	CreatedDate        string       `json:"createdDate"`
	CurrentPlayerIndex int          `json:"currentPlayerIndex"`
}

// DTOs

type CreatePlayerDto struct {
	Name string `json:"name"`
}

type CreateDartGameDto struct {
	Players    []CreatePlayerDto `json:"players"`
	GameType   DartGameType      `json:"gameType"`
	TotalRound *int              `json:"totalRound"`
}

type DartHitDto struct {
	R               float64 `json:"r"`
	Theta           float64 `json:"theta"` // Theta in rad
	EstimatedPoints int     `json:"estimatedPoints"`
}

// CalibrationStatusDto tells, per camera, whether dart-detection has calibrated it.
type CalibrationStatusDto struct {
	Left  bool `json:"left"`
	Top   bool `json:"top"`
	Right bool `json:"right"`
}

type PatchGameDto struct {
	Type string `json:"type"` // "next-player" | "fix-score"
	Fix  *int   `json:"fix,omitempty"`
}
