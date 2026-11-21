package queue

import (
	"testing"

	"matchmaker/internal/model"
)

func TestAddPlayer(t *testing.T) {
	q := NewQueueStore()

	added := q.Add("player1", 1200, "ticTacToe")

	if !added {
		t.Fatal("expected player to be added")
	}

	players := q.Get()

	if len(players) != 1 {
		t.Fatalf("expected 1 player, got %d", len(players))
	}

	if players[0].PlayerID != "player1" {
		t.Errorf("unexpected player ID: %s", players[0].PlayerID)
	}

	if players[0].ELO != 1200 {
		t.Errorf("expected ELO 1200, got %d", players[0].ELO)
	}
}

func TestAddDuplicatePlayer(t *testing.T) {
	q := NewQueueStore()

	q.Add("player1", 1200, "ticTacToe")

	added := q.Add("player1", 1400, "ticTacToe")

	if added {
		t.Fatal("expected duplicate player to be rejected")
	}

	if len(q.Get()) != 1 {
		t.Fatal("duplicate player should not be added")
	}
}

func TestRemovePlayer(t *testing.T) {
	q := NewQueueStore()

	q.Add("player1", 1200, "ticTacToe")
	q.Add("player2", 1300, "ticTacToe")

	removed := q.Remove("player1")

	if !removed {
		t.Fatal("expected player to be removed")
	}

	players := q.Get()

	if len(players) != 1 {
		t.Fatalf("expected 1 player remaining, got %d", len(players))
	}

	if players[0].PlayerID != "player2" {
		t.Errorf("unexpected remaining player: %s", players[0].PlayerID)
	}
}

func TestRemoveNonexistentPlayer(t *testing.T) {
	q := NewQueueStore()

	removed := q.Remove("unknown")

	if removed {
		t.Fatal("expected removal to fail")
	}
}

func TestGetReturnsCopy(t *testing.T) {
	q := NewQueueStore()

	q.Add("player1", 1200, "ticTacToe")

	players := q.Get()
	players[0].ELO = 9999

	original := q.Get()

	if original[0].ELO != 1200 {
		t.Fatal("Get should return a copy, not modify the original queue")
	}
}

func TestSeparateQueues(t *testing.T) {
	queue1 := NewQueueStore()
	queue2 := NewQueueStore()

	queue1.Add("player1", 1200, "ticTacToe")

	if len(queue1.Get()) != 1 {
		t.Fatal("queue1 should contain one player")
	}

	if len(queue2.Get()) != 0 {
		t.Fatal("queue2 should be empty")
	}
}

func TestQueueEntryGame(t *testing.T) {
	q := NewQueueStore()

	q.Add("player1", 1200, "ticTacToe")
	q.Add("player2", 1400, "chess")

	players := q.Get()

	if len(players) != 2 {
		t.Fatalf("expected 2 players, got %d", len(players))
	}

	if players[0].Game != "ticTacToe" {
		t.Errorf("unexpected game: %s", players[0].Game)
	}

	if players[1].Game != "chess" {
		t.Errorf("unexpected game: %s", players[1].Game)
	}
}

func TestRemoveLastPlayer(t *testing.T) {
	q := NewQueueStore()

	q.Add("player1", 1200, "ticTacToe")

	removed := q.Remove("player1")

	if !removed {
		t.Fatal("expected player to be removed")
	}

	if len(q.Get()) != 0 {
		t.Fatal("expected queue to be empty")
	}
}

var _ model.QueueEntry
