# Test scripts

This README explains scripts for testing rankd.

They are as follows:
- `seedusers` sets up and cleans up test data in CouchDB.
- `loadtest` plays tic-tac-toe as the test users to put load on the site.

## seedusers

This script is used to create/remove test users, or clear out the matchlogg or statistics databases. 

### Running it

Run it from `/testscripts`:

```
go run ./cmd/seedusers <mode> [flags]
```

It connects with the same variables as the servers: `COUCHDB_URL` (host only), `COUCHDB_USER` and `COUCHDB_PASSWORD`. They are read from `.env` in this folder, from another file with `-env`, or from the environment.

| Mode | What it does                                                                                                         |
|---|----------------------------------------------------------------------------------------------------------------------|
| `create` | Creates the test users. One that exists already is left as it is.                                                    |
| `delete` | Deletes the test users and their sessions. No other users are touched.                                               |
| `clear-statistics` | Deletes every match in the `statistikk` database, for all users.                                                     |
| `clear-matchlogg` | Deletes every match in the `matchlogg` database, for all users. This will stop running games from working correctly. |

| Flag | Used by | What it does |
|---|---|---|
| `-env <file>` | all modes | File with the `COUCHDB_*` variables. The default is `.env`. |
| `-reset` | `create` | Also gives test users that exist the password and the rating of a new one. |
| `-yes` | the clear modes | Deletes without asking first. |

A clean start before a test run (in this case on the router using its .env file):

```
go run ./cmd/seedusers clear-matchlogg -yes -env ../backend/router/.env
go run ./cmd/seedusers clear-statistics -yes -env ../backend/router/.env
go run ./cmd/seedusers create -reset -env ../backend/router/.env
```

### The test users

- **Names:** `testuser1` to `testuser50`.
- **Password:** `testpassword` for all of them.
- **Rating:** from 200 to 1000, the same in every game. The ratings are scrambled, so they do not follow the number of the user, but they are the same every time the script runs.

Other test scripts in this module can get them from `internal/testusers`: `Name(n)`, `Names()`, `Password` and `Elo(n)`.

### Good to know

- The clear modes cannot be undone, but they ask before they delete unless `-yes` is given.
- Run `clear-matchlogg` before `clear-statistics`. The logic server moves finished matches from `matchlogg` to `statistikk` every minute.
- Do not clear `matchlogg` while matches are being played. The game server and the router read the match from it.
- `create` stops with an error if a test user exists with another password. Run it with `-reset` to replace that user.
- The test users have a known password, so delete them when they are not needed.

## loadtest

```
go run ./cmd/loadtest -url https://<ip-address>:port(if needed)
```

Every selected test user does what a browser does: logs in, joins the tic-tac-toe queue, plays the match it gets and logs out. All the users run at the same time. It only talks to the site, so it needs no `.env`, but the test users have to exist (`seedusers create`).

| Flag | Default                  | What it does                                                                                            |
|---|--------------------------|---------------------------------------------------------------------------------------------------------|
| `-url` | `https://10.212.171.182` | Address of the site.                                                                                    |
| `-users` | `1-50`                   | The test users to run, for example `1-20`. This allows us to run on multiple machines at the same time. |
| `-rounds` | `1`                      | Games per user, each with a login before and a logout after.                                            |
| `-think` | `500ms`                  | Pause before every move. Write it as a number with a unit (ms, s, m), example: 500ms, 2s, 3m            |
| `-pattern` | `mixed`                  | How the games end: `xwins`, `owins`, `draw`, or `mixed` for all three.                                  |
| `-queue-timeout` | `3m`                     | How long a user waits in the queue before it gives up.                                                  |
| `-game` | looked up                | Id of the game to queue for. Without it, the game with the module `tic-tac-toe` is used.                |
| `-insecure` | off | Does not check the certificate of the site. Needed for https with a self-signed certificate.            |

Two or more programs can run at the same time when they have users of their own:

```
go run ./cmd/loadtest -url http://10.212.171.182 -users 1-20
go run ./cmd/loadtest -url http://10.212.171.182 -users 21-50
```

When the site uses https with a self-signed certificate, write `https` in `-url` and add `-insecure`:

```
go run ./cmd/loadtest -url https://10.212.171.182 -insecure
```

Good to know:

- With `http` such a site answers `301 Moved Permanently`, and with `https` without `-insecure` the certificate is refused. `-insecure` keeps the connection encrypted but does not check who the server is, so only use it against your own server.
- The programs share the queue of the site, so their users meet each other, and real players who are in the queue.
- Do not give two programs the same users. A user can only be in the queue once.
- The run ends with a summary: logins, games, results, how long each step took, and the problems. The exit code is 0 only when every user played every game.
- Ctrl-C stops in an orderly way: users leave the queue, matches that have started are played to the end and everybody is logged out. Ctrl-C again stops at once.
- With an odd number of users, one is left without an opponent and gives up after `-queue-timeout`.
- A longer `-think`, for example `5s`, makes the games last longer, so more matches are open at the same time.

The planned games are in `internal/tictactoe`. `go test ./internal/...` runs their tests. To test against other games you have to add a file for that game here. Since there currently is no rules on the spillserver, the games will go through, even when we choose battleship, and the bots play tic-tac-toe. 