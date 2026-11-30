// Command loadtest plays tic-tac-toe as the test users. Every selected user logs in, joins the queue, plays the match
// it gets and logs out. All the users run at the same time. It only talks to the site, so it needs the address of the
// site (the router) and no CouchDB login. The test users have to exist first, see cmd/seedusers.
// Run it from backend/testscripts:
//
//	go run ./cmd/loadtest -url http://10.212.171.182
//	go run ./cmd/loadtest -url http://10.212.171.182 -users 1-20
//	go run ./cmd/loadtest -url http://10.212.171.182 -rounds 5 -think 2s
//
// With -users two programs can run at the same time with users of their own, for example 1-20 and 21-50. They share the
// queue of the site, so their users meet each other, and anybody else who is in the queue.
// The matches change the ratings of the test users. Restore them to original with:
// go run ./cmd/seedusers create -reset.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"testscripts/internal/testusers"
	"testscripts/internal/tictactoe"
)

// The frontend module of tic-tac-toe, used to find the id of the game
const ticTacToeModule = "tic-tac-toe"

// How long a request to the site may take
const requestTimeout = 30 * time.Second

// config is what every bot needs to know.
type config struct {
	site         *url.URL
	game         string // id of the game to queue for
	rounds       int
	think        time.Duration
	queueTimeout time.Duration
	pick         func(matchID string) tictactoe.Script

	http   *http.Client
	dialer *websocket.Dialer
}

func main() {
	log.SetFlags(0)

	site := flag.String("url", "http://localhost:8080", "address of the site, the one the browser uses")
	users := flag.String("users", fmt.Sprintf("1-%d", testusers.Count), "the test users to run, for example 1-20")
	rounds := flag.Int("rounds", 1, "games per user, each with a login before and a logout after")
	think := flag.Duration("think", 500*time.Millisecond, "pause before every move")
	pattern := flag.String("pattern", "mixed", "how the games end: xwins, owins, draw, or mixed for all three")
	queueTimeout := flag.Duration("queue-timeout", 3*time.Minute, "how long a user waits in the queue before it gives up")
	game := flag.String("game", "", "id of the game to queue for (default: the game with the module "+ticTacToeModule+")")
	insecure := flag.Bool("insecure", false, "do not check the certificate of the site, for your own server with a self-signed certificate")
	flag.Parse()

	if flag.NArg() > 0 {
		log.Fatalf("loadtest: unexpected argument %q", flag.Arg(0))
	}

	from, to, err := parseUsers(*users)
	if err != nil {
		log.Fatal("loadtest: -users: ", err)
	}
	cfg, err := newConfig(*site, *pattern, *insecure)
	if err != nil {
		log.Fatal("loadtest: ", err)
	}
	if *rounds < 1 || *think < 0 || *queueTimeout <= 0 {
		log.Fatal("loadtest: -rounds has to be at least 1, -think cannot be negative and -queue-timeout has to be above 0")
	}
	cfg.game = *game
	cfg.rounds = *rounds
	cfg.think = *think
	cfg.queueTimeout = *queueTimeout

	// The first Ctrl-C stops the run in an orderly way, the second one at once
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// One login first, so a wrong address or missing users give one clear
	// error and not one for every user
	if err := prepare(ctx, cfg, testusers.Name(from)); err != nil {
		log.Fatal("loadtest: ", err)
	}

	count := to - from + 1
	fmt.Printf("%d test users (%s to %s) against %s\n", count, testusers.Name(from), testusers.Name(to), cfg.site)
	fmt.Printf("Game %s, pattern %s, games per user %d, %s before every move\n", cfg.game, *pattern, cfg.rounds, cfg.think)
	if *insecure {
		fmt.Println("Note: -insecure, the certificate of the site is not checked")
	}
	if count%2 == 1 {
		fmt.Println("Note: an odd number of users, so one can be left without an opponent unless another loadtest is running")
	}

	rep := newReport()
	finished := make(chan struct{})

	var bots sync.WaitGroup
	for n := from; n <= to; n++ {
		bots.Add(1)
		go func() {
			defer bots.Done()
			runBot(ctx, cfg, rep, testusers.Name(n))
		}()
	}
	go func() {
		bots.Wait()
		close(finished)
	}()

	interrupted := watch(ctx, stop, rep, finished)
	rep.print(os.Stdout, interrupted)

	if interrupted || !rep.allOK() {
		os.Exit(1)
	}
}

// watch prints how far the run has come every few seconds, until all the bots
// are done. It reports whether the run was stopped with Ctrl-C.
func watch(ctx context.Context, stop context.CancelFunc, rep *report, finished <-chan struct{}) bool {
	progress := time.NewTicker(5 * time.Second)
	defer progress.Stop()

	stopped := ctx.Done()
	interrupted := false

	for {
		select {
		case <-finished:
			return interrupted

		case <-progress.C:
			fmt.Println(rep.progress())

		case <-stopped:
			interrupted = true
			stopped = nil
			stop() // from now on Ctrl-C ends the program at once
			fmt.Println("\nStopping: users in the queue leave it, matches that have started are played to the end. Ctrl-C again stops at once.")
		}
	}
}

func newConfig(site, pattern string, insecure bool) (*config, error) {
	parsed, err := url.Parse(strings.TrimRight(site, "/"))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("-url has to look like http://192.168.0.115:8080, got %q", site)
	}

	cfg := &config{
		site: parsed,
		http: &http.Client{
			Timeout: requestTimeout,
			// Logout answers with a redirect to the login page, which is of no use here
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		dialer: &websocket.Dialer{HandshakeTimeout: requestTimeout},
	}

	// A self-signed certificate is not signed by anyone this computer trusts so Go refuses it. With -insecure the
	//connection is still encrypted, but nothing checks that the server is the one it says it is.
	if insecure {
		skip := &tls.Config{InsecureSkipVerify: true}

		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = skip
		cfg.http.Transport = transport
		cfg.dialer.TLSClientConfig = skip
	}

	if pattern == "mixed" {
		cfg.pick = tictactoe.ForMatch
	} else if script, ok := tictactoe.ByName(pattern); ok {
		cfg.pick = func(string) tictactoe.Script { return script }
	} else {
		return nil, fmt.Errorf("-pattern has to be xwins, owins, draw or mixed, got %q", pattern)
	}

	return cfg, nil
}

// parseUsers reads "1-20", or "7" for one user.
func parseUsers(text string) (from, to int, err error) {
	first, last, isRange := strings.Cut(text, "-")
	if !isRange {
		last = first
	}

	from, errFrom := strconv.Atoi(strings.TrimSpace(first))
	to, errTo := strconv.Atoi(strings.TrimSpace(last))
	if errFrom != nil || errTo != nil {
		return 0, 0, fmt.Errorf("has to look like 1-20, got %q", text)
	}
	if from < 1 || to > testusers.Count || from > to {
		return 0, 0, fmt.Errorf("has to be inside 1-%d with the lowest number first, got %q", testusers.Count, text)
	}

	return from, to, nil
}

// prepare logs in as one user to check that the site answers and the test
// users exist, and looks up the id of tic-tac-toe unless -game gave it.
func prepare(ctx context.Context, cfg *config, username string) error {
	token, err := login(ctx, cfg, username)
	if err != nil {
		return fmt.Errorf("could not log in as %s at %s: %w\n%s", username, cfg.site, err, hint(err))
	}
	defer logout(cfg, token)

	if cfg.game != "" {
		return nil
	}

	cfg.game, err = findGame(ctx, cfg, token, ticTacToeModule)
	if err != nil {
		return fmt.Errorf("could not find the id of tic-tac-toe, give it with -game: %w", err)
	}
	return nil
}

// hint says what to do about a login that failed before the bots started.
func hint(err error) string {
	// The site answered with a redirect, most often from http to https
	var moved *redirectError
	if errors.As(err, &moved) {
		if target, parseErr := url.Parse(moved.location); parseErr == nil && target.Host != "" {
			return fmt.Sprintf("The site sends the request on to another address. Use -url %s://%s", target.Scheme, target.Host)
		}
		return "The site sends the request on to another address. Use that address in -url"
	}

	// The certificate is self-signed, or made for another name than the one in -url
	var certificate *tls.CertificateVerificationError
	if errors.As(err, &certificate) {
		return "This computer does not trust the certificate of the site. If it is your own server with a self-signed certificate, add -insecure"
	}

	return "Check -url, and that the test users exist (go run ./cmd/seedusers create)"
}
