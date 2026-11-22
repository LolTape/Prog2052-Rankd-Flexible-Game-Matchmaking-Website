package servers

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

// fakeDB stands in for config/servers.
type fakeDB struct {
	cfg   Config
	err   error
	reads int
}

func (f *fakeDB) load(context.Context) (Config, error) {
	f.reads++
	if f.err != nil {
		return Config{}, f.err
	}
	return f.cfg, nil
}

type fakeClock struct {
	t time.Time
}

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) forward(d time.Duration) { c.t = c.t.Add(d) }

func newTestPicker(db *fakeDB) (*Picker, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	p := NewPicker(db.load)
	p.now = clock.now
	return p, clock
}

func candidates(t *testing.T, p *Picker, game string) []string {
	t.Helper()
	got, err := p.Candidates(context.Background(), game)
	if err != nil {
		t.Fatalf("Candidates(%q) returned an error: %v", game, err)
	}
	return got
}

// Two game servers on the same machine, told apart by the port.
var twoGames = Config{
	Spillserver:     []string{"192.168.0.10:8080", "192.168.0.10:9090"},
	SpillserverType: []string{"ticTacToe", "battleship"},
}

func TestCandidatesOnlyReturnsServersForTheGame(t *testing.T) {
	p, _ := newTestPicker(&fakeDB{cfg: twoGames})

	if got := candidates(t, p, "ticTacToe"); !reflect.DeepEqual(got, []string{"192.168.0.10:8080"}) {
		t.Errorf("ticTacToe: got %v", got)
	}
	if got := candidates(t, p, "battleship"); !reflect.DeepEqual(got, []string{"192.168.0.10:9090"}) {
		t.Errorf("battleship: got %v", got)
	}
	if got := candidates(t, p, "chess"); len(got) != 0 {
		t.Errorf("chess has no game server, got %v", got)
	}
}

func TestCandidatesIgnoresCaseOfTheGameName(t *testing.T) {
	p, _ := newTestPicker(&fakeDB{cfg: Config{
		Spillserver:     []string{"10.0.0.1:8080"},
		SpillserverType: []string{"TicTacToe"},
	}})

	if got := candidates(t, p, "tictactoe"); !reflect.DeepEqual(got, []string{"10.0.0.1:8080"}) {
		t.Errorf("got %v", got)
	}
}

func TestCandidatesAddsThePortWhenItIsMissing(t *testing.T) {
	p, _ := newTestPicker(&fakeDB{cfg: Config{
		Spillserver:     []string{"10.0.0.1", " 10.0.0.2:9090 "},
		SpillserverType: []string{"chess", "chess"},
	}})

	want := []string{"10.0.0.1:8080", "10.0.0.2:9090"}
	if got := candidates(t, p, "chess"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCandidatesTakesTurns(t *testing.T) {
	p, _ := newTestPicker(&fakeDB{cfg: Config{
		Spillserver:     []string{"a:1", "b:1", "c:1"},
		SpillserverType: []string{"chess", "chess", "chess"},
	}})

	want := [][]string{
		{"a:1", "b:1", "c:1"},
		{"b:1", "c:1", "a:1"},
		{"c:1", "a:1", "b:1"},
		{"a:1", "b:1", "c:1"},
	}
	for i, w := range want {
		if got := candidates(t, p, "chess"); !reflect.DeepEqual(got, w) {
			t.Errorf("call %d: got %v, want %v", i+1, got, w)
		}
	}
}

func TestEachGameHasItsOwnTurn(t *testing.T) {
	p, _ := newTestPicker(&fakeDB{cfg: Config{
		Spillserver:     []string{"a:1", "b:1", "x:1", "y:1"},
		SpillserverType: []string{"chess", "chess", "go", "go"},
	}})

	candidates(t, p, "chess") // chess moves on to b
	if got := candidates(t, p, "go"); got[0] != "x:1" {
		t.Errorf("the first go match should start at x, got %v", got)
	}
	if got := candidates(t, p, "chess"); got[0] != "b:1" {
		t.Errorf("the second chess match should start at b, got %v", got)
	}
}

func TestFailedServerIsLeftOutForAWhile(t *testing.T) {
	p, clock := newTestPicker(&fakeDB{cfg: Config{
		Spillserver:     []string{"a:1", "b:1"},
		SpillserverType: []string{"chess", "chess"},
	}})

	p.MarkFailed("a:1")

	for i := 0; i < 3; i++ {
		if got := candidates(t, p, "chess"); !reflect.DeepEqual(got, []string{"b:1"}) {
			t.Fatalf("call %d: a failed and should be left out, got %v", i+1, got)
		}
	}

	clock.forward(SkipFor - time.Second)
	if got := candidates(t, p, "chess"); !reflect.DeepEqual(got, []string{"b:1"}) {
		t.Errorf("just before the time is up: got %v", got)
	}

	clock.forward(2 * time.Second)
	if got := candidates(t, p, "chess"); len(got) != 2 {
		t.Errorf("after %v a should be tried again, got %v", SkipFor, got)
	}
}

func TestFailedServerStaysOutAcrossARefresh(t *testing.T) {
	db := &fakeDB{cfg: Config{
		Spillserver:     []string{"a:1", "b:1"},
		SpillserverType: []string{"chess", "chess"},
	}}
	p, clock := newTestPicker(db)

	candidates(t, p, "chess")
	p.MarkFailed("a:1")
	clock.forward(RefreshEvery + time.Second) // the list is read again

	if got := candidates(t, p, "chess"); !reflect.DeepEqual(got, []string{"b:1"}) {
		t.Errorf("re-reading the list must not bring a failed server back, got %v", got)
	}
	if db.reads != 2 {
		t.Errorf("expected the list to be read twice, it was read %d times", db.reads)
	}
}

func TestAllServersFailedMeansTryThemAnyway(t *testing.T) {
	p, _ := newTestPicker(&fakeDB{cfg: Config{
		Spillserver:     []string{"a:1", "b:1"},
		SpillserverType: []string{"chess", "chess"},
	}})

	p.MarkFailed("a:1")
	p.MarkFailed("b:1")

	if got := candidates(t, p, "chess"); len(got) != 2 {
		t.Errorf("with every server left out they should all be tried, got %v", got)
	}
}

func TestMarkOKPutsAServerBack(t *testing.T) {
	p, _ := newTestPicker(&fakeDB{cfg: Config{
		Spillserver:     []string{"a:1", "b:1"},
		SpillserverType: []string{"chess", "chess"},
	}})

	p.MarkFailed("a:1")
	p.MarkOK("a:1")

	if got := candidates(t, p, "chess"); len(got) != 2 {
		t.Errorf("a answered again and should be back, got %v", got)
	}
}

func TestListIsReadAgainAfterRefreshEvery(t *testing.T) {
	db := &fakeDB{cfg: Config{
		Spillserver:     []string{"a:1"},
		SpillserverType: []string{"chess"},
	}}
	p, clock := newTestPicker(db)

	candidates(t, p, "chess")
	candidates(t, p, "chess")
	if db.reads != 1 {
		t.Fatalf("the list should be read once while it is fresh, it was read %d times", db.reads)
	}

	// A server is added in the database
	db.cfg = Config{
		Spillserver:     []string{"a:1", "b:1"},
		SpillserverType: []string{"chess", "chess"},
	}

	clock.forward(RefreshEvery - time.Second)
	if got := candidates(t, p, "chess"); len(got) != 1 {
		t.Errorf("before the refresh the new server is not known yet, got %v", got)
	}

	clock.forward(2 * time.Second)
	if got := candidates(t, p, "chess"); len(got) != 2 {
		t.Errorf("after the refresh the new server should be used, got %v", got)
	}
}

func TestOldListIsKeptWhenTheDatabaseFails(t *testing.T) {
	db := &fakeDB{cfg: Config{
		Spillserver:     []string{"a:1"},
		SpillserverType: []string{"chess"},
	}}
	p, clock := newTestPicker(db)
	candidates(t, p, "chess")

	db.err = errors.New("database is down")
	clock.forward(RefreshEvery + time.Second)

	if got := candidates(t, p, "chess"); !reflect.DeepEqual(got, []string{"a:1"}) {
		t.Errorf("the old list should still be used, got %v", got)
	}

	// The database is not asked again at once
	readsAfterFailure := db.reads
	candidates(t, p, "chess")
	if db.reads != readsAfterFailure {
		t.Errorf("the database was asked again right after a failed read")
	}

	// When it is back, the list is read again
	db.err = nil
	db.cfg.Spillserver = []string{"z:1"}
	clock.forward(RefreshEvery + time.Second)
	if got := candidates(t, p, "chess"); !reflect.DeepEqual(got, []string{"z:1"}) {
		t.Errorf("after the database is back the new list should be used, got %v", got)
	}
}

func TestErrorWhenTheListHasNeverBeenRead(t *testing.T) {
	db := &fakeDB{err: errors.New("database is down")}
	p, _ := newTestPicker(db)

	if _, err := p.Candidates(context.Background(), "chess"); !errors.Is(err, ErrNoList) {
		t.Fatalf("expected ErrNoList, got %v", err)
	}

	// Tried again on the next call
	db.err = nil
	db.cfg = Config{Spillserver: []string{"a:1"}, SpillserverType: []string{"chess"}}
	if got := candidates(t, p, "chess"); !reflect.DeepEqual(got, []string{"a:1"}) {
		t.Errorf("got %v", got)
	}
}

func TestListsOfDifferentLengthUseThePairsThatExist(t *testing.T) {
	p, _ := newTestPicker(&fakeDB{cfg: Config{
		Spillserver:     []string{"a:1"},
		SpillserverType: []string{"chess", "chess"},
	}})

	if got := candidates(t, p, "chess"); !reflect.DeepEqual(got, []string{"a:1"}) {
		t.Errorf("got %v", got)
	}
}

func TestServerRemovedFromTheDatabaseIsForgotten(t *testing.T) {
	db := &fakeDB{cfg: Config{
		Spillserver:     []string{"a:1", "b:1"},
		SpillserverType: []string{"chess", "chess"},
	}}
	p, clock := newTestPicker(db)
	candidates(t, p, "chess")
	p.MarkFailed("a:1")

	// a is taken out of config/servers, and later put back
	db.cfg = Config{Spillserver: []string{"b:1"}, SpillserverType: []string{"chess"}}
	clock.forward(RefreshEvery + time.Second)
	candidates(t, p, "chess")

	db.cfg = Config{Spillserver: []string{"a:1", "b:1"}, SpillserverType: []string{"chess", "chess"}}
	clock.forward(RefreshEvery + time.Second)
	if got := candidates(t, p, "chess"); len(got) != 2 {
		t.Errorf("a was removed and added again, so it should be tried at once, got %v", got)
	}
}

func TestWithPort(t *testing.T) {
	cases := map[string]string{
		"192.168.0.10":      "192.168.0.10:8080",
		"192.168.0.10:9090": "192.168.0.10:9090",
		"spillserver":       "spillserver:8080",
		"spillserver:80":    "spillserver:80",
	}
	for in, want := range cases {
		if got := WithPort(in); got != want {
			t.Errorf("WithPort(%q) = %q, want %q", in, got, want)
		}
	}
}
