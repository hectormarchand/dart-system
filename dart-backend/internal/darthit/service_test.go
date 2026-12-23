package darthit

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"dart-backend/internal/game"
	"dart-backend/internal/gamebusiness"
	"dart-backend/internal/sqlite"
	"dart-backend/internal/types"
)

func TestAddDartHit_ScoresAndPersistsActiveGame(t *testing.T) {
	t.Setenv("databasePath", filepath.Join(t.TempDir(), "dart.db"))
	db, err := sqlite.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	business := gamebusiness.New()
	games := game.NewService(db, business)
	hits := NewService(games, business)

	dto := types.CreateDartGameDto{GameType: types.Game501, Players: []types.CreatePlayerDto{{Name: "a"}, {Name: "b"}}}
	first, err := games.CreateGame(ctx, dto)
	if err != nil {
		t.Fatal(err)
	}
	second, err := games.CreateGame(ctx, dto)
	if err != nil {
		t.Fatal(err)
	}

	// Treble 20: straight up, inside the treble ring.
	if _, err := hits.AddDartHit(ctx, types.DartHitDto{X: 0, Y: 103, Points: 1}); err != nil {
		t.Fatal(err)
	}

	active, err := games.GetActiveGame(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if active == nil || active.ID != second.ID || first.ID == second.ID {
		t.Fatalf("active game = %+v, want the second created game (id %d)", active, second.ID)
	}
	if got := active.Players[0].Score; got != 501-60 {
		t.Errorf("player score = %d, want %d (client-sent points must be ignored)", got, 501-60)
	}

	all, err := games.GetAllGames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].Active {
		t.Errorf("games = %+v, want 2 games with the first one inactive", all)
	}
}

func TestAddDartHit_ResentHitCountsOnce(t *testing.T) {
	t.Setenv("databasePath", filepath.Join(t.TempDir(), "dart.db"))
	db, err := sqlite.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	business := gamebusiness.New()
	games := game.NewService(db, business)
	hits := NewService(games, business)
	dto := types.CreateDartGameDto{GameType: types.Game501, Players: []types.CreatePlayerDto{{Name: "a"}, {Name: "b"}}}
	if _, err := games.CreateGame(ctx, dto); err != nil {
		t.Fatal(err)
	}

	single20 := types.DartHitDto{ID: "s1-1", X: 0, Y: 80}
	for range 2 { // detection resending after a lost answer
		if _, err := hits.AddDartHit(ctx, single20); err != nil {
			t.Fatal(err)
		}
	}
	// Without an ID (faker, older clients) every hit counts.
	for range 2 {
		if _, err := hits.AddDartHit(ctx, types.DartHitDto{X: 0, Y: 80}); err != nil {
			t.Fatal(err)
		}
	}

	active, err := games.GetActiveGame(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := active.Players[0].Score; got != 501-3*20 {
		t.Errorf("player score = %d, want %d (the resent hit counted once)", got, 501-3*20)
	}
}

func TestRemember_ForgetsTheOldestBeyondTheLimit(t *testing.T) {
	s := &Service{seen: make(map[string]struct{})}
	for i := range rememberedHits + 1 {
		s.remember(fmt.Sprint(i))
	}
	if _, ok := s.seen["0"]; ok {
		t.Error("oldest id still remembered")
	}
	if _, ok := s.seen[fmt.Sprint(rememberedHits)]; !ok || len(s.seen) != rememberedHits {
		t.Errorf("remembered %d ids, want the last %d", len(s.seen), rememberedHits)
	}
}
