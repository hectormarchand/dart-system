package game

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"dart-backend/internal/gamebusiness"
	"dart-backend/internal/sse"
	"dart-backend/internal/types"
)

var ErrInvalidGameType = errors.New("invalid game type")

type Service struct {
	db       *sql.DB
	business *gamebusiness.Service
	broker   *sse.Broker
}

func NewService(db *sql.DB, business *gamebusiness.Service) *Service {
	return &Service{
		db:       db,
		business: business,
		broker:   sse.NewBroker(),
	}
}

func (s *Service) Broker() *sse.Broker {
	return s.broker
}

func (s *Service) GetAllGames(ctx context.Context) ([]types.DartGame, error) {
	return s.queryGames(ctx, "SELECT id, data FROM games ORDER BY id")
}

func (s *Service) queryGames(ctx context.Context, query string) ([]types.DartGame, error) {
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	games := []types.DartGame{}
	for rows.Next() {
		var id int64
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var game types.DartGame
		if err := json.Unmarshal(data, &game); err != nil {
			return nil, err
		}
		game.ID = id
		games = append(games, game)
	}
	return games, rows.Err()
}

func (s *Service) CreateGame(ctx context.Context, dto types.CreateDartGameDto) (*types.DartGame, error) {
	// Unactive all other games
	allGames, err := s.GetAllGames(ctx)
	if err != nil {
		return nil, err
	}
	for i := range allGames {
		allGames[i].Active = false
		if _, err := s.UpdateGame(ctx, &allGames[i]); err != nil {
			return nil, err
		}
	}

	totalScoreToDo, err := gameTypeToScore(dto.GameType)
	if err != nil {
		return nil, err
	}

	players := make([]types.DartPlayer, 0, len(dto.Players))
	for _, playerDto := range dto.Players {
		players = append(players, types.DartPlayer{
			Name:  playerDto.Name,
			Score: totalScoreToDo,
		})
	}

	totalRound := 15
	if dto.TotalRound != nil {
		totalRound = *dto.TotalRound
	}

	now := time.Now()
	dartGame := types.DartGame{
		Players:            players,
		GameType:           dto.GameType,
		TotalRound:         totalRound,
		CurrentRound:       1,
		Active:             true,
		CreatedDate:        fmt.Sprintf("%d-%d-%d %d:%d", now.Year(), int(now.Month()), now.Day(), now.Hour(), now.Minute()),
		CurrentPlayerIndex: 0,
	}

	data, err := json.Marshal(dartGame)
	if err != nil {
		return nil, err
	}
	result, err := s.db.ExecContext(ctx, "INSERT INTO games (active, data) VALUES (?, ?)", dartGame.Active, data)
	if err != nil {
		return nil, err
	}
	if dartGame.ID, err = result.LastInsertId(); err != nil {
		return nil, err
	}

	return &dartGame, nil
}

func (s *Service) GetActiveGame(ctx context.Context) (*types.DartGame, error) {
	activeGames, err := s.queryGames(ctx, "SELECT id, data FROM games WHERE active = 1")
	if err != nil {
		return nil, err
	}

	if len(activeGames) > 1 {
		log.Println("WARNING : More than one game is active")
	}

	if len(activeGames) == 0 {
		return nil, nil
	}
	return &activeGames[0], nil
}

// UpdateGame persists dartGame, replacing the row with the matching id.
func (s *Service) UpdateGame(ctx context.Context, dartGame *types.DartGame) (*types.DartGame, error) {
	data, err := json.Marshal(dartGame)
	if err != nil {
		return nil, err
	}
	_, err = s.db.ExecContext(ctx, "UPDATE games SET active = ?, data = ? WHERE id = ?", dartGame.Active, data, dartGame.ID)
	if err != nil {
		return nil, err
	}
	return dartGame, nil
}

func (s *Service) PatchGame(ctx context.Context, currentActiveGame *types.DartGame, patch types.PatchGameDto) (*types.DartGame, error) {
	switch patch.Type {
	case "next-player":
		currentActiveGame = s.patchGameNextPlayer(currentActiveGame)
	case "fix-score":
		// TODO: patch a specific player's score
	}

	return s.UpdateGame(ctx, currentActiveGame)
}

func (s *Service) patchGameNextPlayer(game *types.DartGame) *types.DartGame {
	currentPlayer := &game.Players[game.CurrentPlayerIndex]

	// Update player ppd and player score
	currentPlayer.NbOfDartsThrownThisRound = 3
	currentPlayer.NbOfDartsThrownTotal = int(math.Ceil(float64(currentPlayer.NbOfDartsThrownTotal+1)/3)) * 3
	currentPlayer.Ppd = float64(currentPlayer.ScoreIncludingBust) / float64(currentPlayer.NbOfDartsThrownTotal)

	return s.business.ExecuteOneStepInGame(game)
}

// PushGameToClients sends the game to every client subscribed to the SSE stream.
func (s *Service) PushGameToClients(dartGame *types.DartGame) {
	data, err := json.Marshal(dartGame)
	if err != nil {
		log.Println("Error marshalling game for SSE push:", err)
		return
	}
	s.broker.Publish(string(data))
}

func gameTypeToScore(gameType types.DartGameType) (int, error) {
	switch gameType {
	case types.Game301:
		return 301, nil
	case types.Game501:
		return 501, nil
	case types.Game701:
		return 701, nil
	default:
		return 0, ErrInvalidGameType
	}
}
