package darthit

import (
	"context"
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
