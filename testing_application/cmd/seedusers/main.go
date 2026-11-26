// Command seedusers sets up and cleans up the test data in CouchDB. It has
// four modes:
//
//	create            creates the test users testuser1 ... testuser50
//	delete            deletes the test users and their sessions
//	clear-statistics  deletes every match in the "statistikk" database
//	clear-matchlogg   deletes every match in the "matchlogg" database
//
// The test users all have the same password, and ratings from 200 to 1000 in
// a scrambled order that is the same in every run. The names, the password
// and the ratings are in internal/testusers.
//
// It connects with the same variables as the servers, COUCHDB_URL (host only),
// COUCHDB_USER and COUCHDB_PASSWORD, read from the environment or a .env file.
// Run it with the flags before or after the mode:
//
//	go run ./cmd/seedusers create                              uses .env in this folder
//	go run ./cmd/seedusers create -env ../backend/router/.env  uses the .env of the router
//	go run ./cmd/seedusers create -reset                       also resets the ones that exist
//	go run ./cmd/seedusers delete
//	go run ./cmd/seedusers clear-matchlogg             asks before it deletes
//	go run ./cmd/seedusers clear-statistics -yes       deletes without asking
//
// The two clear modes delete the matches of every user, not only of the test
// users. Run clear-matchlogg before clear-statistics: the logic server moves
// finished matches from matchlogg to statistikk every minute.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb" // The CouchDB driver
	"github.com/joho/godotenv"

	"testscripts/internal/testusers"
)

// CouchDB names, the same as in the servers
const (
	usersDB    = "brukere"
	sessionsDB = "sessions"
	gamesDB    = "games"
	statsDB    = "statistikk"
	matchesDB  = "matchlogg"

	couchURLEnv = "COUCHDB_URL" // host only, port 5984 is added
)

func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprintf(out, `Usage: go run ./cmd/seedusers <mode> [flags]

Modes:
  create            create the test users %s ... %s
  delete            delete the test users and their sessions
  clear-statistics  delete every match in the %s database
  clear-matchlogg   delete every match in the %s database

Flags:
`, testusers.Name(1), testusers.Name(testusers.Count), statsDB, matchesDB)
	flag.PrintDefaults()
}

func main() {
	log.SetFlags(0)

	envFile := flag.String("env", ".env", "file with COUCHDB_URL, COUCHDB_USER and COUCHDB_PASSWORD")
	reset := flag.Bool("reset", false, "create: give test users that already exist the password and the ratings of a new one")
	yes := flag.Bool("yes", false, "clear-statistics and clear-matchlogg: delete without asking first")
	flag.Usage = usage

	// The flags can be written before or after the mode
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}
	mode := args[0]
	_ = flag.CommandLine.Parse(args[1:]) // exits by itself on a flag it does not know
	if flag.NArg() > 0 {
		fmt.Fprintf(flag.CommandLine.Output(), "unexpected argument %q, there can only be one mode\n\n", flag.Arg(0))
		usage()
		os.Exit(2)
	}

	var work func(ctx context.Context, client *kivik.Client) error
	switch mode {
	case "create":
		work = func(ctx context.Context, client *kivik.Client) error {
			return createUsers(ctx, client, *reset)
		}
	case "delete":
		work = deleteUsers
	case "clear-statistics":
		work = func(ctx context.Context, client *kivik.Client) error {
			return clearDatabase(ctx, client, statsDB, *yes)
		}
	case "clear-matchlogg":
		work = func(ctx context.Context, client *kivik.Client) error {
			return clearDatabase(ctx, client, matchesDB, *yes)
		}
	default:
		fmt.Fprintf(flag.CommandLine.Output(), "unknown mode %q\n\n", mode)
		usage()
		os.Exit(2)
	}

	if err := run(*envFile, work); err != nil {
		log.Fatal("seedusers: ", err)
	}
}

func run(envFile string, work func(ctx context.Context, client *kivik.Client) error) error {
	// Long enough to delete a database full of matches one by one
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	client, err := connect(ctx, envFile)
	if err != nil {
		return err
	}

	return work(ctx, client)
}

// connect reads the COUCHDB_* variables and checks that the database answers.
func connect(ctx context.Context, envFile string) (*kivik.Client, error) {
	// The file is optional, the variables can also be set in the shell
	if _, err := os.Stat(envFile); err == nil {
		if err := godotenv.Load(envFile); err != nil {
			return nil, fmt.Errorf("read %s: %w", envFile, err)
		}
	}

	host := os.Getenv(couchURLEnv)
	username := os.Getenv("COUCHDB_USER")
	password := os.Getenv("COUCHDB_PASSWORD")
	if host == "" || username == "" || password == "" {
		return nil, fmt.Errorf("missing COUCHDB_URL, COUCHDB_USER or COUCHDB_PASSWORD, set them in %s or in the environment", envFile)
	}

	client, err := kivik.New("couch", fmt.Sprintf("http://%s:%s@%s:5984/", username, password, host))
	if err != nil {
		return nil, fmt.Errorf("couchdb client: %w", err)
	}

	// Give up quickly when the database does not answer
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := client.Ping(pingCtx); err != nil {
		return nil, fmt.Errorf("couchdb unreachable at %s: %w", host, err)
	}

	return client, nil
}
