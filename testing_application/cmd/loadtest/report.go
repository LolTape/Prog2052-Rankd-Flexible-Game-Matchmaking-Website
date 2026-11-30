package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"testscripts/internal/tictactoe"
)

// round is how one visit of one user went: login, queue, match, logout.
type round struct {
	user string

	// How long each step took. 0 for a step the user did not get to.
	login, queue, game, logout time.Duration

	mark    byte   // X or O, when a match was played
	outcome string // "won", "lost" or "drawn", when a match was played

	noMatch  bool // nobody to play against before -queue-timeout
	stopped  bool // Ctrl-C before a match was found
	problems []problem
}

type problem struct {
	step string // "login", "queue", "game" or "logout"
	err  error
}

func (r *round) fail(step string, err error) {
	r.problems = append(r.problems, problem{step: step, err: err})
}

func (r *round) failedAt(step string) bool {
	for _, p := range r.problems {
		if p.step == step {
			return true
		}
	}
	return false
}

// report collects the rounds of all the bots.
type report struct {
	mu      sync.Mutex
	started time.Time
	rounds  []round

	// Bots that are in these steps right now, for the progress line
	inQueue, playing int
}

func newReport() *report {
	return &report{started: time.Now()}
}

func (r *report) add(result round) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rounds = append(r.rounds, result)
}

func (r *report) enter(counter *int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	*counter++
}

func (r *report) leave(counter *int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	*counter--
}

func (r *report) progress() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	played, problems := 0, 0
	for _, result := range r.rounds {
		if result.outcome != "" {
			played++
		}
		if len(result.problems) > 0 || result.noMatch {
			problems++
		}
	}

	return fmt.Sprintf("%5s  in queue %d, playing %d, games played %d, problems %d",
		time.Since(r.started).Round(time.Second), r.inQueue, r.playing, played, problems)
}

// allOK reports whether every round ended with a played match and a logout.
func (r *report) allOK() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, result := range r.rounds {
		if len(result.problems) > 0 || result.noMatch || result.stopped {
			return false
		}
	}
	return true
}

func (r *report) print(out io.Writer, interrupted bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var (
		loginsOK, loginsFailed         int
		played, won, lost, drawn       int
		asX, asO                       int
		noMatch, stopped, failed       int
		logins, queues, games, logouts []time.Duration
	)
	type group struct {
		count int
		users []string
	}
	errorGroups := map[string]*group{}
	var errorOrder []string

	for _, result := range r.rounds {
		switch {
		case result.failedAt("login"):
			loginsFailed++
		case result.login > 0:
			loginsOK++
			logins = append(logins, result.login)
		}

		if result.outcome != "" {
			played++
			games = append(games, result.game)
			queues = append(queues, result.queue)

			switch result.outcome {
			case "won":
				won++
			case "lost":
				lost++
			default:
				drawn++
			}
			if result.mark == tictactoe.X {
				asX++
			} else {
				asO++
			}
		}

		if result.logout > 0 {
			logouts = append(logouts, result.logout)
		}
		if result.noMatch {
			noMatch++
		}
		if result.stopped {
			stopped++
		}
		if len(result.problems) > 0 && !result.failedAt("login") {
			failed++
		}

		for _, p := range result.problems {
			text := p.step + ": " + p.err.Error()
			if errorGroups[text] == nil {
				errorGroups[text] = &group{}
				errorOrder = append(errorOrder, text)
			}
			errorGroups[text].count++
			errorGroups[text].users = append(errorGroups[text].users, result.user)
		}
	}

	fmt.Fprintln(out)
	if interrupted {
		fmt.Fprintln(out, "The run was stopped before it was done.")
	}
	fmt.Fprintf(out, "Logins     %d ok, %d failed\n", loginsOK, loginsFailed)
	fmt.Fprintf(out, "Games      %d played: %d won, %d lost, %d drawn (%d as X, %d as O)\n",
		played, won, lost, drawn, asX, asO)
	fmt.Fprintf(out, "No match   %d\n", noMatch)
	fmt.Fprintf(out, "Failed     %d\n", failed)
	if stopped > 0 {
		fmt.Fprintf(out, "Stopped    %d\n", stopped)
	}

	fmt.Fprintf(out, "\n%-11s%10s%10s\n", "", "median", "longest")
	printTimes(out, "Login", logins)
	printTimes(out, "Queue wait", queues)
	printTimes(out, "Game", games)
	printTimes(out, "Logout", logouts)
	fmt.Fprintf(out, "%-11s%10s\n", "Whole run", short(time.Since(r.started)))

	if len(errorOrder) > 0 {
		fmt.Fprintln(out, "\nProblems:")
		// The most common first
		sort.SliceStable(errorOrder, func(i, j int) bool {
			return errorGroups[errorOrder[i]].count > errorGroups[errorOrder[j]].count
		})
		for _, text := range errorOrder {
			g := errorGroups[text]
			fmt.Fprintf(out, "  %dx %s (%s)\n", g.count, text, someOf(g.users))
		}
	}
}

func printTimes(out io.Writer, name string, times []time.Duration) {
	if len(times) == 0 {
		return
	}

	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	median := times[len(times)/2]
	longest := times[len(times)-1]

	fmt.Fprintf(out, "%-11s%10s%10s\n", name, short(median), short(longest))
}

// short writes a duration with no more digits than are useful to read.
func short(d time.Duration) string {
	switch {
	case d < time.Second:
		return d.Round(time.Millisecond).String()
	case d < time.Minute:
		return d.Round(100 * time.Millisecond).String()
	}
	return d.Round(time.Second).String()
}

// someOf lists the first few users, and how many more there are.
func someOf(users []string) string {
	const show = 3
	if len(users) <= show {
		return strings.Join(users, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(users[:show], ", "), len(users)-show)
}
