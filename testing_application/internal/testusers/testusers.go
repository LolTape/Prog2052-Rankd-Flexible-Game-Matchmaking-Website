// Package testusers describes the users that cmd/seedusers creates, so every
// test script agrees on what they are called, how to log in as them and which
// rating they start with.
package testusers

import (
	"fmt"
	"math/rand"
)

const (
	// Prefix is the part of the username all the test users share.
	Prefix = "testuser"

	// Count is how many test users there are: testuser1 to testuser50.
	Count = 50

	// Password is the password of every test user. It has to follow the same
	// rule as /api/register, 8 to 20 characters.
	Password = "testpassword"

	// MinElo is the lowest rating a test user is created with and MaxElo the
	// highest.
	MinElo = 200
	MaxElo = 1000

	// eloSeed decides which test user gets which rating. Changing it deals
	// the ratings out in another order.
	eloSeed = 5
)

// Name returns the username of test user n, where n goes from 1 to Count.
func Name(n int) string {
	return fmt.Sprintf("%s%d", Prefix, n)
}

// Names returns every username, starting with testuser1.
func Names() []string {
	names := make([]string, Count)
	for i := range names {
		names[i] = Name(i + 1)
	}
	return names
}

// elos holds the rating of every test user, testuser1 first.
var elos = scrambledElos()

// scrambledElos spreads the ratings evenly from MinElo to MaxElo, about 16
// apart, and deals them out to the test users in a scrambled order. The order
// comes from a fixed seed and not from the clock, so every run and every
// script gets the same one.
func scrambledElos() [Count]int {
	var elos [Count]int
	for i, place := range rand.New(rand.NewSource(eloSeed)).Perm(Count) {
		elos[i] = MinElo + place*(MaxElo-MinElo)/(Count-1)
	}
	return elos
}

// Elo returns the rating test user n is created with, where n goes from 1 to
// Count. It is the same in every game. The ratings do not follow the number
// of the user: testuser1 has 444, testuser2 689 and testuser7 the lowest, 200.
func Elo(n int) int {
	return elos[n-1]
}
