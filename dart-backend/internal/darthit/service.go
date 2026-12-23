package darthit

import (
	"context"
	"encoding/json"
	"log"
	"sync"

	"dart-backend/internal/game"
	"dart-backend/internal/gamebusiness"
	"dart-backend/internal/sse"
	"dart-backend/internal/types"
)

// rememberedHits is how many hit IDs are kept to recognise a resent hit.
const rememberedHits = 1000

type Service struct {
	gameService *game.Service
	business    *gamebusiness.Service
	broker      *sse.Broker

	// mu serialises hits: the duplicate check and the game update it guards
	// must not interleave with another hit.
	mu       sync.Mutex
	seen     map[string]struct{}
	seenList []string // oldest first, to forget beyond rememberedHits
}

func NewService(gameService *game.Service, business *gamebusiness.Service) *Service {
	return &Service{
		gameService: gameService,
		business:    business,
		broker:      sse.NewBroker(),
		seen:        make(map[string]struct{}),
	}
}

func (s *Service) Broker() *sse.Broker {
	return s.broker
}

// AddDartHit scores the hit and applies it to the active game. A hit whose ID
// was already scored (detection resending after a lost answer) is ignored.
// shortcut: IDs are kept in memory, so a resend that crosses a backend restart can still count twice.
func (s *Service) AddDartHit(ctx context.Context, dartHitDto types.DartHitDto) (*types.DartGame, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.seen[dartHitDto.ID]; ok && dartHitDto.ID != "" {
		log.Printf("dart hit %s already scored, ignored", dartHitDto.ID)
		return nil, nil
	}

	dartHitDto.Points = gamebusiness.Score(dartHitDto.X, dartHitDto.Y)

	// if game active, update game
	currentActiveGame, err := s.gameService.GetActiveGame(ctx)
	if err != nil {
		return nil, err
	}

	if currentActiveGame != nil {
		currentActiveGame = s.updateGameAfterDartHit(dartHitDto, currentActiveGame)
		if _, err := s.gameService.UpdateGame(ctx, currentActiveGame); err != nil {
			return nil, err
		}
		s.gameService.PushGameToClients(currentActiveGame)
	}

	s.remember(dartHitDto.ID)
	s.pushDartHitToClients(dartHitDto)

	return currentActiveGame, nil
}

// remember records a scored hit ID, forgetting the oldest beyond rememberedHits.
func (s *Service) remember(id string) {
	if id == "" {
		return
	}
	s.seen[id] = struct{}{}
	s.seenList = append(s.seenList, id)
	if len(s.seenList) > rememberedHits {
		delete(s.seen, s.seenList[0])
		s.seenList = s.seenList[1:]
	}
}

func (s *Service) updateGameAfterDartHit(dartHitDto types.DartHitDto, dartGame *types.DartGame) *types.DartGame {
	currentPlayer := &dartGame.Players[dartGame.CurrentPlayerIndex]
	currentPlayer.NbOfDartsThrownThisRound++

	// Update player ppd and player score
	currentPlayer.Score -= dartHitDto.Points
	currentPlayer.ScoreThisRound += dartHitDto.Points
	currentPlayer.ScoreIncludingBust += dartHitDto.Points
	currentPlayer.NbOfDartsThrownTotal++
	currentPlayer.Ppd = float64(currentPlayer.ScoreIncludingBust) / float64(currentPlayer.NbOfDartsThrownTotal)

	// Update the game in general
	return s.business.ExecuteOneStepInGame(dartGame)
}

func (s *Service) pushDartHitToClients(dartHit types.DartHitDto) {
	data, err := json.Marshal(dartHit)
	if err != nil {
		log.Println("Error marshalling dart hit for SSE push:", err)
		return
	}
	s.broker.Publish(string(data))
}
