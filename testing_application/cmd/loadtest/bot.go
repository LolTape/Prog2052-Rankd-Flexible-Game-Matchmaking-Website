package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"testscripts/internal/testusers"
	"testscripts/internal/tictactoe"
)

// Name of the cookie the logic server sets at login
const sessionCookie = "sessionToken"

// How long a bot waits for the server or the opponent to do the next thing
// in a match. A human opponent has 30 seconds per move in the browser.
const stepTimeout = 30 * time.Second

// After Ctrl-C a bot stays in the queue this long, in case the matchmaker has
// just sent it a match
const stopGrace = 250 * time.Millisecond

var (
	errNoMatch = errors.New("no match was found before -queue-timeout ran out")
	errStopped = errors.New("stopped")
)

// runBot plays the rounds of one test user.
func runBot(ctx context.Context, cfg *config, rep *report, username string) {
	for i := 0; i < cfg.rounds && ctx.Err() == nil; i++ {
		result := playRound(ctx, cfg, rep, username)
		rep.add(result)

		// A user that cannot log in will not be able to the next time either
		if result.failedAt("login") {
			return
		}
	}
}

// playRound is one visit to the site: log in, queue, play a match, log out.
func playRound(ctx context.Context, cfg *config, rep *report, username string) (result round) {
	result.user = username

	start := time.Now()
	token, err := login(ctx, cfg, username)
	if err != nil {
		if ctx.Err() != nil {
			result.stopped = true
		} else {
			result.fail("login", err)
		}
		return result
	}
	result.login = time.Since(start)

	// Logs out also when the match went wrong or the run was stopped
	defer func() {
		start := time.Now()
		if err := logout(cfg, token); err != nil {
			result.fail("logout", err)
			return
		}
		result.logout = time.Since(start)
	}()

	rep.enter(&rep.inQueue)
	start = time.Now()
	matchID, err := waitForMatch(ctx, cfg, username, token)
	rep.leave(&rep.inQueue)

	switch {
	case errors.Is(err, errStopped):
		result.stopped = true
		return result
	case errors.Is(err, errNoMatch):
		result.noMatch = true
		return result
	case err != nil:
		result.fail("queue", err)
		return result
	}
	result.queue = time.Since(start)

	// Ctrl-C does not stop a match that is found: the opponent is waiting
	rep.enter(&rep.playing)
	start = time.Now()
	result.mark, result.outcome, err = playMatch(cfg, username, token, matchID)
	rep.leave(&rep.playing)

	if err != nil {
		result.fail("game", err)
		return result
	}
	result.game = time.Since(start)

	return result
}

// login, logout and the list of games

func login(ctx context.Context, cfg *config, username string) (string, error) {
	body, err := json.Marshal(map[string]string{
		"username": username,
		"password": testusers.Password,
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.site.String()+"/api/login", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := cfg.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	// Redirects are not followed, so a site that sends http on to https ends here
	if location := resp.Header.Get("Location"); location != "" && resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return "", &redirectError{status: resp.Status, location: location}
	}
	if resp.StatusCode != http.StatusOK {
		return "", errors.New(answer(resp))
	}

	// The cookie holds the id of the session
	for _, cookie := range resp.Cookies() {
		if cookie.Name == sessionCookie && cookie.Value != "" {
			return cookie.Value, nil
		}
	}
	return "", fmt.Errorf("the login answer has no %s cookie", sessionCookie)
}

// redirectError is a login that was answered with a redirect to another address.
type redirectError struct {
	status   string
	location string
}

func (e *redirectError) Error() string {
	return fmt.Sprintf("%s, to %s", e.status, e.location)
}

// logout is not tied to the context of the run, so it also works after Ctrl-C.
func logout(cfg *config, token string) error {
	req, err := http.NewRequest(http.MethodPost, cfg.site.String()+"/api/logout", nil)
	if err != nil {
		return err
	}
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})

	resp, err := cfg.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// The normal answer is a redirect (303) to the login page
	if resp.StatusCode >= http.StatusBadRequest {
		return errors.New(answer(resp))
	}
	return nil
}

// findGame asks /api/games for the id of the game with the given frontend module.
func findGame(ctx context.Context, cfg *config, token, module string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.site.String()+"/api/games", nil)
	if err != nil {
		return "", err
	}
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})

	resp, err := cfg.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", errors.New(answer(resp))
	}

	var games []struct {
		ID     string `json:"id"`
		Module string `json:"module"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&games); err != nil {
		return "", fmt.Errorf("read /api/games: %w", err)
	}

	for _, game := range games {
		if game.Module == module && game.ID != "" {
			return game.ID, nil
		}
	}
	return "", fmt.Errorf("/api/games has no game with the module %s", module)
}

// answer describes a response the bot did not expect: the status and the
// start of the text the server sent with it.
func answer(resp *http.Response) string {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	text := strings.TrimSpace(string(body))
	if text == "" {
		return resp.Status
	}
	return resp.Status + ": " + text
}

// WebSocket

// message is what the matchmaker and the game server send. Not every field is
// in every message.
type message struct {
	Type        string          `json:"type"`
	SessionID   string          `json:"sessionId"`
	PlayerID    string          `json:"playerId"` // in game_over: who won
	PlayerIndex int             `json:"playerIndex"`
	Opponent    string          `json:"opponent"`
	Payload     json.RawMessage `json:"payload"`
}

// socket is a WebSocket that hands over what it reads on a channel, so a bot
// can wait for a message and for a timer at the same time.
type socket struct {
	conn      *websocket.Conn
	messages  chan message // closed when the connection is; err then says why
	err       error
	done      chan struct{}
	closeOnce sync.Once
}

func dial(ctx context.Context, cfg *config, path, token string) (*socket, error) {
	address := *cfg.site
	address.Scheme = "ws"
	if cfg.site.Scheme == "https" {
		address.Scheme = "wss"
	}

	header := http.Header{"Cookie": {sessionCookie + "=" + token}}
	conn, resp, err := cfg.dialer.DialContext(ctx, address.String()+path, header)
	if err != nil {
		// The server answered, but not with a WebSocket
		if errors.Is(err, websocket.ErrBadHandshake) && resp != nil {
			return nil, errors.New(answer(resp))
		}
		return nil, err
	}

	s := &socket{
		conn:     conn,
		messages: make(chan message, 16),
		done:     make(chan struct{}),
	}
	go s.read()
	return s, nil
}

func (s *socket) read() {
	defer close(s.messages)

	for {
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			s.err = err
			return
		}

		// The browser skips what it cannot read too
		var msg message
		if json.Unmarshal(data, &msg) != nil {
			continue
		}

		select {
		case s.messages <- msg:
		case <-s.done:
			return
		}
	}
}

func (s *socket) send(msg any) error {
	_ = s.conn.SetWriteDeadline(time.Now().Add(requestTimeout))
	return s.conn.WriteJSON(msg)
}

// close says goodbye first, like a browser, so the server sees a normal close.
func (s *socket) close() {
	s.closeOnce.Do(func() {
		close(s.done)
		_ = s.conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
			time.Now().Add(time.Second),
		)
		_ = s.conn.Close()
	})
}

// The queue

// waitForMatch joins the queue of the game and returns the id of the match
// the matchmaker puts the user in.
func waitForMatch(ctx context.Context, cfg *config, username, token string) (string, error) {
	// The same address as frontend/js/queue.js opens
	path := "/queue/" + url.PathEscape(cfg.game) + "?player_id=" + url.QueryEscape(username)

	queue, err := dial(ctx, cfg, path, token)
	if err != nil {
		if ctx.Err() != nil {
			return "", errStopped
		}
		return "", err
	}
	// Closing the connection is also how a user leaves the queue
	defer queue.close()

	giveUp := time.After(cfg.queueTimeout)

	for {
		select {
		case msg, open := <-queue.messages:
			if !open {
				return "", fmt.Errorf("the connection closed before a match was found: %w", queue.err)
			}
			if msg.Type == "session.ready" && msg.SessionID != "" {
				return msg.SessionID, nil
			}

		case <-giveUp:
			return "", errNoMatch

		case <-ctx.Done():
			// A match that was on its way when Ctrl-C came is still played,
			// or the opponent would be left waiting for a player who is gone
			select {
			case msg, open := <-queue.messages:
				if open && msg.Type == "session.ready" && msg.SessionID != "" {
					return msg.SessionID, nil
				}
			case <-time.After(stopGrace):
			}
			return "", errStopped
		}
	}
}

// The match

// What the browser sends, see frontend/js/game/tic-tac-toe.js
type outgoing struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

type move struct {
	Action string `json:"action"`
	Cell   int    `json:"cell"`
	Mark   string `json:"mark"`
}

type matchResult struct {
	Type    string `json:"type"`   // id of the game
	Winner  string `json:"winner"` // "player1" is X, "player2" is O, or "draw"
	Player1 string `json:"player1"`
	Player2 string `json:"player2"`
}

// playMatch connects to the match and plays it to the end. It returns the
// mark the user played with and "won", "lost" or "drawn".
func playMatch(cfg *config, username, token, matchID string) (mark byte, outcome string, err error) {
	game, err := dial(context.Background(), cfg, "/play/"+url.PathEscape(matchID), token)
	if err != nil {
		return 0, "", err
	}
	defer game.close()

	script := cfg.pick(matchID)

	var (
		board    tictactoe.Board
		turn     = tictactoe.X // X starts
		opponent string
		started  bool
	)

	// alarm rings when it is time to move, or when the bot has waited long
	// enough for the thing named in waitingFor
	var (
		alarm      <-chan time.Time
		myMove     bool
		waitingFor string
		waited     time.Duration
	)
	wait := func(what string, limit time.Duration) {
		myMove, waitingFor, waited = false, what, limit
		alarm = time.After(limit)
	}
	next := func() {
		switch {
		case board.Over():
			wait("the server to end the match", stepTimeout)
		case turn == mark:
			myMove = true
			alarm = time.After(cfg.think)
		default:
			wait("the opponent to move", cfg.think+stepTimeout)
		}
	}

	wait("both players to connect", stepTimeout)

	for {
		select {
		case msg, open := <-game.messages:
			if !open {
				return mark, "", fmt.Errorf("the connection closed while waiting for %s: %w", waitingFor, game.err)
			}

			switch msg.Type {
			case "session.ready":
				// The first player of the match is X
				mark = tictactoe.O
				if msg.PlayerIndex == 0 {
					mark = tictactoe.X
				}
				opponent = msg.Opponent
				started = true
				next()

			case "game.message":
				var played move
				if json.Unmarshal(msg.Payload, &played) != nil || played.Action != "move" {
					continue
				}
				// Like the browser, a move that is not possible is skipped
				if !started || turn == mark || board.Over() || !board.Free(played.Cell) {
					continue
				}

				board[played.Cell] = turn
				turn = mark
				next()

			case "game_over":
				outcome, err := outcomeFor(mark, started, msg.PlayerID)
				return mark, outcome, err

			case "session.opponent_disconnected":
				return mark, "", errors.New("the opponent disconnected before the match was over")
			}

		case <-alarm:
			if !myMove {
				return mark, "", fmt.Errorf("gave up after %s waiting for %s", waited, waitingFor)
			}

			cell := script.Next(board, mark)
			err := game.send(outgoing{
				Type:    "game.message",
				Payload: move{Action: "move", Cell: cell, Mark: string(mark)},
			})
			if err != nil {
				return mark, "", fmt.Errorf("send move: %w", err)
			}

			board[cell] = mark
			turn = tictactoe.Other(mark)

			// The player who makes the last move tells the server how it ended
			if board.Over() {
				err := game.send(outgoing{
					Type:    "match_result",
					Payload: resultOf(board, cfg.game, mark, username, opponent),
				})
				if err != nil {
					return mark, "", fmt.Errorf("send result: %w", err)
				}
			}
			next()
		}
	}
}

func resultOf(board tictactoe.Board, game string, mark byte, username, opponent string) matchResult {
	result := matchResult{Type: game, Winner: "draw", Player1: username, Player2: opponent}
	if mark == tictactoe.O {
		result.Player1, result.Player2 = opponent, username
	}

	switch board.Winner() {
	case tictactoe.X:
		result.Winner = "player1"
	case tictactoe.O:
		result.Winner = "player2"
	}
	return result
}

// outcomeFor turns the winner in game_over into how it went for this user.
func outcomeFor(mark byte, started bool, winner string) (string, error) {
	if !started {
		return "", errors.New("the server ended the match before it started")
	}

	switch winner {
	case "draw":
		return "drawn", nil
	case "player1", "player2":
		if (winner == "player1") == (mark == tictactoe.X) {
			return "won", nil
		}
		return "lost", nil
	}
	return "", fmt.Errorf("the server ended the match with the unknown winner %q", winner)
}
