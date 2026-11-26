package main

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"

	kivik "github.com/go-kivik/kivik/v4"
	"golang.org/x/crypto/bcrypt"

	"testscripts/internal/testusers"
)

// gameElo and user mirror GameElo and User in backend/logic/internal/auth.
type gameElo struct {
	Elo         int `json:"elo"`
	GamesPlayed int `json:"gamesPlayed"`
}

type user struct {
	Rev      string             `json:"_rev,omitempty"` // only set when an existing user is replaced
	Username string             `json:"username"`
	Password string             `json:"password"` // bcrypt hash
	UserElos map[string]gameElo `json:"userelos"` // game id -> rating
}

// What create did with one test user
type outcome int

const (
	created           outcome = iota
	replaced                  // existed already, put back to a new user with -reset
	kept                      // existed already, left as it was
	keptOtherRatings          // existed already with other ratings than a new user, left as it was
	keptOtherPassword         // existed already with another password, left as it was
)

// createUsers creates the test users. The documents are the same as the ones
// /api/register stores: the username as _id, a bcrypt hash of the password
// and a rating in every game in the games database. The rating is not the
// usual starting rating but testusers.Elo: from 200 to 1000, in an order that
// does not follow the number of the user.
// A test user that exists already is left as it is, so this can be run again
// at any time. With reset it is replaced by a new one, which puts the password
// and the ratings back to where they were before the tests.
func createUsers(ctx context.Context, client *kivik.Client, reset bool) error {
	// Without the games the users get no ratings, and then they count as 500 everywhere
	games, err := gameIDs(ctx, client.DB(gamesDB))
	if err != nil {
		return fmt.Errorf("read the games: %w", err)
	}

	users := client.DB(usersDB)
	count := make(map[outcome]int)
	var otherPassword []string

	for n := 1; n <= testusers.Count; n++ {
		result, err := seed(ctx, users, n, games, reset)
		if err != nil {
			return fmt.Errorf("%s: %w", testusers.Name(n), err)
		}

		count[result]++
		if result == keptOtherPassword {
			otherPassword = append(otherPassword, testusers.Name(n))
		}
	}

	if len(games) > 0 {
		fmt.Printf("Ratings from %d to %d in: %s\n", testusers.MinElo, testusers.MaxElo, strings.Join(games, ", "))
	} else {
		fmt.Printf("There are no games in the %s database, so the users have no ratings\n", gamesDB)
	}
	fmt.Printf("%d created, %d reset, %d already existed\n",
		count[created], count[replaced], count[kept]+count[keptOtherRatings]+count[keptOtherPassword])
	if count[keptOtherRatings] > 0 {
		fmt.Printf("Existing ones with other ratings than a new test user: %d (-reset puts them back)\n",
			count[keptOtherRatings])
	}

	if len(otherPassword) > 0 {
		return fmt.Errorf("these test users exist with another password, run again with -reset to replace them: %s",
			strings.Join(otherPassword, ", "))
	}

	fmt.Printf("Ready: %s to %s, password %q\n",
		testusers.Name(1), testusers.Name(testusers.Count), testusers.Password)
	return nil
}

// gameIDs returns the id of every game in the games database.
func gameIDs(ctx context.Context, db *kivik.DB) ([]string, error) {
	rows := db.AllDocs(ctx)
	defer rows.Close()

	var ids []string
	for rows.Next() {
		id, err := rows.ID()
		if err != nil {
			return nil, err
		}

		// Design documents are not games
		if strings.HasPrefix(id, "_design/") {
			continue
		}

		ids = append(ids, id)
	}

	return ids, rows.Err()
}

// newUser builds the document of test user n as it is right after create.
func newUser(n int, games []string) (user, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(testusers.Password), bcrypt.DefaultCost)
	if err != nil {
		return user{}, fmt.Errorf("hash password: %w", err)
	}

	ratings := make(map[string]gameElo, len(games))
	for _, game := range games {
		ratings[game] = gameElo{Elo: testusers.Elo(n)}
	}

	return user{Username: testusers.Name(n), Password: string(hash), UserElos: ratings}, nil
}

// seed creates test user n. A user that exists already is only changed when
// reset is set.
func seed(ctx context.Context, db *kivik.DB, n int, games []string, reset bool) (outcome, error) {
	fresh, err := newUser(n, games)
	if err != nil {
		return 0, err
	}

	// The username is the id, like in /api/register, so a 409 means it exists
	_, err = db.Put(ctx, fresh.Username, fresh)
	if err == nil {
		return created, nil
	}
	if kivik.HTTPStatus(err) != http.StatusConflict {
		return 0, err
	}

	var existing user
	if err := db.Get(ctx, fresh.Username).ScanDoc(&existing); err != nil {
		return 0, err
	}

	if !reset {
		if bcrypt.CompareHashAndPassword([]byte(existing.Password), []byte(testusers.Password)) != nil {
			return keptOtherPassword, nil
		}
		if !maps.Equal(existing.UserElos, fresh.UserElos) {
			return keptOtherRatings, nil
		}
		return kept, nil
	}

	// Saving with the current _rev replaces the whole document
	fresh.Rev = existing.Rev
	if _, err := db.Put(ctx, fresh.Username, fresh); err != nil {
		return 0, err
	}
	return replaced, nil
}

// deleteUsers deletes the test users, and their sessions so nobody is still
// logged in as one of them. That is what deleting the account in Settings
// does, except that the matches they have played are left as they are.
func deleteUsers(ctx context.Context, client *kivik.Client) error {
	users := client.DB(usersDB)
	isTestUser := make(map[string]bool, testusers.Count)
	deleted := 0

	for _, name := range testusers.Names() {
		isTestUser[name] = true

		var existing stored
		if err := users.Get(ctx, name).ScanDoc(&existing); err != nil {
			if kivik.HTTPStatus(err) == http.StatusNotFound {
				continue
			}
			return fmt.Errorf("%s: %w", name, err)
		}

		gone, err := remove(ctx, users, name, existing.Rev)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if gone {
			deleted++
		}
	}
	fmt.Printf("%d test users deleted, %d did not exist\n", deleted, testusers.Count-deleted)

	sessions := client.DB(sessionsDB)
	docs, err := documents(ctx, sessions)
	if err != nil {
		return fmt.Errorf("read %s: %w", sessionsDB, err)
	}

	deleted = 0
	for _, doc := range docs {
		if !isTestUser[doc.Username] {
			continue
		}

		gone, err := remove(ctx, sessions, doc.ID, doc.Rev)
		if err != nil {
			return fmt.Errorf("session of %s: %w", doc.Username, err)
		}
		if gone {
			deleted++
		}
	}
	fmt.Printf("%d sessions of test users deleted\n", deleted)

	return nil
}
