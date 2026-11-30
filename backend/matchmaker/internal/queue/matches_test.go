package queue

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"matchmaker/internal/model"
)

const testGame = "ticTacToe"

// queued builds a queue of players p1, p2 ... who all joined waited ago.
func queued(now time.Time, waited time.Duration, game string, elos ...int) []model.QueueEntry {
	players := make([]model.QueueEntry, len(elos))
	for i, elo := range elos {
		players[i] = model.QueueEntry{
			PlayerID: fmt.Sprintf("p%d", i+1),
			ELO:      elo,
			Game:     game,
			QueuedAt: now.Add(-waited),
		}
	}
	return players
}

func TestFindMatchesPairsTheWholeQueue(t *testing.T) {
	now := time.Now()

	elos := make([]int, 50)
	for i := range elos {
		elos[i] = 500
	}

	matches := findMatches(queued(now, 0, testGame, elos...), testGame, now)

	if len(matches) != 25 {
		t.Fatalf("50 players with the same rating gave %d matches, want 25", len(matches))
	}

	seen := map[string]bool{}
	for _, match := range matches {
		for _, player := range match {
			if seen[player] {
				t.Errorf("%s is in more than one match", player)
			}
			seen[player] = true
		}
	}

	// The ones who have waited the longest are matched first, and with each other
	if matches[0] != [2]string{"p1", "p2"} || matches[24] != [2]string{"p49", "p50"} {
		t.Errorf("matches are not in queue order: first %v, last %v", matches[0], matches[24])
	}
}

func TestFindMatchesKeepsTheRatingRule(t *testing.T) {
	now := time.Now()

	// p1 and p2 are close, p3 and p4 are close, p5 is far from everyone
	players := queued(now, 0, testGame, 500, 520, 900, 910, 1500)
	matches := findMatches(players, testGame, now)

	want := [][2]string{{"p1", "p2"}, {"p3", "p4"}}
	if fmt.Sprint(matches) != fmt.Sprint(want) {
		t.Errorf("matches = %v, want %v", matches, want)
	}
}

func TestFindMatchesLooksPastPlayersWhoDoNotFit(t *testing.T) {
	now := time.Now()

	// p2 is too far from p1, but p3 is not
	matches := findMatches(queued(now, 0, testGame, 500, 1500, 510), testGame, now)

	want := [][2]string{{"p1", "p3"}}
	if fmt.Sprint(matches) != fmt.Sprint(want) {
		t.Errorf("matches = %v, want %v", matches, want)
	}
}

func TestFindMatchesOnlyPairsPlayersOfTheGame(t *testing.T) {
	now := time.Now()

	players := queued(now, 0, testGame, 500, 500, 500, 500)
	players[1].Game = "battleship"
	players[2].Game = "battleship"

	matches := findMatches(players, testGame, now)

	want := [][2]string{{"p1", "p4"}}
	if fmt.Sprint(matches) != fmt.Sprint(want) {
		t.Errorf("matches = %v, want %v", matches, want)
	}

	if other := findMatches(players, "chess", now); len(other) != 0 {
		t.Errorf("a game nobody queues for gave the matches %v", other)
	}
}

func TestFindMatchesAllowsMoreAfterALongWait(t *testing.T) {
	now := time.Now()

	if matches := findMatches(queued(now, 0, testGame, 500, 1500), testGame, now); len(matches) != 0 {
		t.Errorf("two players 1000 apart who have just joined were matched: %v", matches)
	}

	if matches := findMatches(queued(now, 80*time.Second, testGame, 500, 1500), testGame, now); len(matches) != 1 {
		t.Errorf("after 80 seconds anyone should match, got %v", matches)
	}
}

// fakeNotifier stands in for the WebSocket manager.
type fakeNotifier struct {
	tried   int
	created [][2]string
	fails   func(attempt int) bool // nil: every session is created
}

func (n *fakeNotifier) CreateMatchedSession(playerA, playerB, game string) bool {
	n.tried++
	if n.fails != nil && n.fails(n.tried) {
		return false
	}

	// The real manager takes both players out of the queue when the session exists
	RemovePlayerFromQueue(playerA)
	RemovePlayerFromQueue(playerB)
	n.created = append(n.created, [2]string{playerA, playerB})
	return true
}

func queueTenPlayers(t *testing.T) {
	t.Helper()
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	for i := 1; i <= 10; i++ {
		if !addPlayerToQueue(fmt.Sprintf("p%d", i), 500, testGame) {
			t.Fatalf("could not queue p%d", i)
		}
	}
}

// One round of the worker used to create a single match and leave the rest
// of the queue for the next round, 3 seconds later.
func TestMatchAndNotifyMatchesTheWholeQueueInOneRound(t *testing.T) {
	queueTenPlayers(t)

	notifier := &fakeNotifier{}
	h := &Handler{Notifier: notifier}

	h.matchAndNotify(testGame)

	if len(notifier.created) != 5 {
		t.Errorf("one round created %d matches for 10 players, want 5", len(notifier.created))
	}
	if left := len(h.GetQueue()); left != 0 {
		t.Errorf("%d players are still in the queue, want 0", left)
	}
}

func TestMatchAndNotifyGoesOnAfterAPairThatFails(t *testing.T) {
	queueTenPlayers(t)

	// The first pair cannot get a session, for example because one of them
	// is still in a match on the game server
	notifier := &fakeNotifier{fails: func(attempt int) bool { return attempt == 1 }}
	h := &Handler{Notifier: notifier}

	h.matchAndNotify(testGame)

	if len(notifier.created) != 4 {
		t.Errorf("created %d matches, want the 4 other pairs", len(notifier.created))
	}

	left := h.GetQueue()
	if len(left) != 2 || left[0].PlayerID != "p1" || left[1].PlayerID != "p2" {
		t.Errorf("the pair that failed should wait in the queue for the next round, queue is %v", left)
	}
}

func TestMatchAndNotifyGivesUpWhenNoSessionCanBeCreated(t *testing.T) {
	queueTenPlayers(t)

	// The game server is down: nothing works, and every attempt costs a timeout
	notifier := &fakeNotifier{fails: func(int) bool { return true }}
	h := &Handler{Notifier: notifier}

	h.matchAndNotify(testGame)

	if notifier.tried != maxFailedInARow {
		t.Errorf("tried %d pairs, want it to stop after %d failures in a row", notifier.tried, maxFailedInARow)
	}
	if left := len(h.GetQueue()); left != 10 {
		t.Errorf("%d players are in the queue, want all 10 to still be there", left)
	}
}

func TestMatchAndNotifyOnlyCountsFailuresInARow(t *testing.T) {
	queueTenPlayers(t)

	// Every other pair fails, so there are never 3 failures in a row
	notifier := &fakeNotifier{fails: func(attempt int) bool { return attempt%2 == 1 }}
	h := &Handler{Notifier: notifier}

	h.matchAndNotify(testGame)

	if notifier.tried != 5 || len(notifier.created) != 2 {
		t.Errorf("tried %d pairs and created %d, want 5 and 2", notifier.tried, len(notifier.created))
	}
}

// slowNotifier takes a moment to create a session, like the request to the
// game server does, and notes how many it was creating at the same time.
type slowNotifier struct {
	mu                         sync.Mutex
	tried                      int
	running, mostAtTheSameTime int
}

func (n *slowNotifier) CreateMatchedSession(playerA, playerB, game string) bool {
	n.mu.Lock()
	n.tried++
	n.running++
	n.mostAtTheSameTime = max(n.mostAtTheSameTime, n.running)
	n.mu.Unlock()

	time.Sleep(5 * time.Millisecond)
	RemovePlayerFromQueue(playerA)
	RemovePlayerFromQueue(playerB)

	n.mu.Lock()
	n.running--
	n.mu.Unlock()
	return true
}

// Two rounds for the same game must not work on the same players at the
// same time: the one that comes second is skipped.
func TestMatchAndNotifyRunsOneRoundPerGameAtATime(t *testing.T) {
	queueTenPlayers(t)

	notifier := &slowNotifier{}
	h := &Handler{Notifier: notifier}

	var rounds sync.WaitGroup
	for i := 0; i < 2; i++ {
		rounds.Add(1)
		go func() {
			defer rounds.Done()
			h.matchAndNotify(testGame)
		}()
	}
	rounds.Wait()

	if notifier.mostAtTheSameTime != 1 {
		t.Errorf("%d sessions were being created at the same time, want 1", notifier.mostAtTheSameTime)
	}
	if notifier.tried != 5 {
		t.Errorf("the two rounds tried %d pairs, want 5: the second round should be skipped", notifier.tried)
	}
}

const slowGame = "battleship"

// gatedNotifier holds back the sessions of slowGame until release is closed,
// like a game server that is slow to answer.
type gatedNotifier struct {
	release chan struct{}
	started chan string // the game of every session it is asked to create

	mu      sync.Mutex
	created map[string]int
}

func newGatedNotifier() *gatedNotifier {
	return &gatedNotifier{
		release: make(chan struct{}),
		started: make(chan string, 16),
		created: map[string]int{},
	}
}

func (n *gatedNotifier) CreateMatchedSession(playerA, playerB, game string) bool {
	n.started <- game
	if game == slowGame {
		<-n.release
	}

	RemovePlayerFromQueue(playerA)
	RemovePlayerFromQueue(playerB)

	n.mu.Lock()
	defer n.mu.Unlock()
	n.created[game]++
	return true
}

func (n *gatedNotifier) createdFor(game string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.created[game]
}

func waitFor(t *testing.T, done <-chan string, what string) string {
	t.Helper()
	select {
	case game := <-done:
		return game
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		return ""
	}
}

// The worker starts the round of every game on its own goroutine. A game
// that waits for its game server must not hold up the other games.
func TestGamesAreMatchedAtTheSameTime(t *testing.T) {
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	addPlayerToQueue("slow1", 500, slowGame)
	addPlayerToQueue("slow2", 500, slowGame)
	addPlayerToQueue("fast1", 500, testGame)
	addPlayerToQueue("fast2", 500, testGame)

	notifier := newGatedNotifier()
	h := &Handler{Notifier: notifier}

	done := make(chan string, 2)
	for _, game := range []string{slowGame, testGame} {
		go func() {
			h.matchAndNotify(game)
			done <- game
		}()
	}

	if first := waitFor(t, done, "the round of "+testGame); first != testGame {
		t.Fatalf("%s finished first, want %s while %s is still waiting", first, testGame, slowGame)
	}

	left := h.GetQueue()
	if len(left) != 2 || left[0].Game != slowGame || left[1].Game != slowGame {
		t.Errorf("only the two %s players should still be in the queue, queue is %v", slowGame, left)
	}

	close(notifier.release)
	waitFor(t, done, "the round of "+slowGame)

	if left := len(h.GetQueue()); left != 0 {
		t.Errorf("%d players are still in the queue, want 0", left)
	}
}

func TestAGameIsNotMatchedAgainWhileItsRoundIsWorking(t *testing.T) {
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	addPlayerToQueue("slow1", 500, slowGame)
	addPlayerToQueue("slow2", 500, slowGame)

	notifier := newGatedNotifier()
	h := &Handler{Notifier: notifier}

	// The first round gets stuck waiting for the game server
	done := make(chan string, 2)
	go func() {
		h.matchAndNotify(slowGame)
		done <- "first"
	}()
	waitFor(t, notifier.started, "the first round to start creating a session")

	// The next tick comes while it is still working
	go func() {
		h.matchAndNotify(slowGame)
		done <- "second"
	}()
	if finished := waitFor(t, done, "the second round to be skipped"); finished != "second" {
		t.Fatalf("%s round finished, want the second one to return at once", finished)
	}

	select {
	case <-notifier.started:
		t.Error("the second round tried to create a session while the first was working")
	default:
	}

	close(notifier.release)
	waitFor(t, done, "the first round")

	// When the round is done, the game can be matched again
	addPlayerToQueue("slow3", 500, slowGame)
	addPlayerToQueue("slow4", 500, slowGame)
	h.matchAndNotify(slowGame)

	if created := notifier.createdFor(slowGame); created != 2 {
		t.Errorf("%d sessions were created for %s, want 2: one in each round that ran", created, slowGame)
	}
}
