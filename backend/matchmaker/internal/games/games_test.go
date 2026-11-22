package games

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
)

type fakeDB struct {
	mu      sync.Mutex
	games   map[string]bool
	err     error
	lookups []string
}

func (f *fakeDB) lookup(_ context.Context, game string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups = append(f.lookups, game)
	if f.err != nil {
		return false, f.err
	}
	return f.games[game], nil
}

func TestGamesKnownFromTheStartAreNotLookedUp(t *testing.T) {
	db := &fakeDB{}
	r := NewRegistry(db.lookup)
	r.Add("ticTacToe", "battleship")

	if !r.Has(context.Background(), "ticTacToe") || !r.Has(context.Background(), "battleship") {
		t.Error("the games added at the start should have a queue")
	}
	if len(db.lookups) != 0 {
		t.Errorf("known games should not be looked up, got lookups for %v", db.lookups)
	}
}

func TestNewGameIsFoundInTheDatabaseAndRemembered(t *testing.T) {
	db := &fakeDB{games: map[string]bool{"chess": true}}
	r := NewRegistry(db.lookup)
	r.Add("ticTacToe")

	if !r.Has(context.Background(), "chess") {
		t.Fatal("chess is in the database and should get a queue")
	}
	if !r.Has(context.Background(), "chess") {
		t.Fatal("chess should still have a queue the second time")
	}
	if !reflect.DeepEqual(db.lookups, []string{"chess"}) {
		t.Errorf("chess should be looked up once and then remembered, got lookups %v", db.lookups)
	}
	if got := r.Known(); !reflect.DeepEqual(got, []string{"chess", "ticTacToe"}) {
		t.Errorf("Known() = %v", got)
	}
}

func TestUnknownGameIsRefusedAndNotRemembered(t *testing.T) {
	db := &fakeDB{games: map[string]bool{}}
	r := NewRegistry(db.lookup)

	if r.Has(context.Background(), "chess") {
		t.Fatal("chess is not in the database and should not get a queue")
	}

	// The game is added to the database afterwards
	db.games["chess"] = true
	if !r.Has(context.Background(), "chess") {
		t.Error("chess was added to the database and should get a queue now")
	}
}

func TestDatabaseErrorMeansNoQueueButIsTriedAgain(t *testing.T) {
	db := &fakeDB{games: map[string]bool{"chess": true}, err: errors.New("database is down")}
	r := NewRegistry(db.lookup)

	if r.Has(context.Background(), "chess") {
		t.Fatal("a game that could not be looked up should not get a queue")
	}

	db.err = nil
	if !r.Has(context.Background(), "chess") {
		t.Error("the lookup should be tried again when the database is back")
	}
}

func TestNamesThatCannotBeGamesAreNotLookedUp(t *testing.T) {
	db := &fakeDB{games: map[string]bool{"_design": true, "": true}}
	r := NewRegistry(db.lookup)
	r.Add("_design/views", "") // ignored

	for _, name := range []string{"", "_design", "_all_docs", "_design/views", "tic tac toe", "a/b"} {
		if r.Has(context.Background(), name) {
			t.Errorf("%q should not be accepted as a game", name)
		}
	}
	if len(db.lookups) != 0 {
		t.Errorf("these names should not reach the database, got lookups for %v", db.lookups)
	}
	if len(r.Known()) != 0 {
		t.Errorf("Known() = %v, want none", r.Known())
	}
}

func TestRegistryWithoutADatabaseOnlyKnowsWhatWasAdded(t *testing.T) {
	r := NewRegistry(nil)
	r.Add("ticTacToe")

	if !r.Has(context.Background(), "ticTacToe") {
		t.Error("ticTacToe was added and should have a queue")
	}
	if r.Has(context.Background(), "chess") {
		t.Error("chess was never added and there is no database to ask")
	}
}

func TestRegistryCanBeUsedFromManyConnectionsAtOnce(t *testing.T) {
	db := &fakeDB{games: map[string]bool{"chess": true}}
	r := NewRegistry(db.lookup)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !r.Has(context.Background(), "chess") {
				t.Error("chess should have a queue")
			}
			r.Has(context.Background(), "unknown")
			r.Known()
		}()
	}
	wg.Wait()
}
