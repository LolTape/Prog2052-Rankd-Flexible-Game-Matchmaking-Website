# Test scripts

This README explains scripts for testing rankd.

They are as follows:
- seedusers: This script is primarily used to create or delete test users. 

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
