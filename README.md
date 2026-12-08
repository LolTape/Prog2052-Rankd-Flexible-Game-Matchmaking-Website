# rankd

## Servers

Each server has its own README that explains what it does and how to spin it up.

| Server | What it does | README |
|---|---|---|
| Router | Serves the frontend, checks the login and forwards requests to the other servers | [backend/router](backend/router/README.md) |
| Logic | Login, registration and the rest of `/api/` | [backend/logic](backend/logic/README.md) |
| Matchmaker | Holds the queue and pairs players | [backend/matchmaker](backend/matchmaker/README.md) |
| Game server | Runs the matches and saves the results | [backend/spillserver](backend/spillserver/README.md) |
| Test scripts | Test users and the load test | [testing_application](testing_application/README.md) |

---

## How to add games

A game is two frontend files plus one document in the `games` database. Battleship is used as the example.

### 1. Game module: `frontend/js/game/battleship.js`

Export a `mount(ctx)` function. It draws the game into `ctx.root` and returns the handlers it needs (all optional):

```js
export function mount(ctx) {
    ctx.root.innerHTML = `...boards...`;

    return {
        onReady({ playerIndex, username, opponent }) {}, // both players connected
        onGameMessage(payload) {},                       // opponent sent a game.message
        onTurnTimeout({ mine }) {},                      // the move timer ran out
        onGameOver() {},                                 // the server ended the match
        onOpponentDisconnected() {}
    };
}
```

`ctx` is the only thing a game uses to talk to the page and the server:

| |                                                                                   |
|---|-----------------------------------------------------------------------------------|
| `ctx.send(message)` | Send to the server, `{ type: "game.message", payload: { action: "fire", cell } }` |
| `ctx.setStatus(text)` | Text in the status line                                                           |
| `ctx.setPlayers(a, b)` | Names above the board                                                             |
| `ctx.startTurn(mine, seconds?)` | Restart the move timer; `mine` is true on this player's turn                      |
| `ctx.stopTimer()` | Stop the timer when the game is decided                                           |
| `ctx.gameId`, `ctx.sessionId` | The game id and the match id                                                      |

The game server only relays `game.message` between the two players, so it does not check if the messages are correct or legal. When the game is won, the winner reports it:

```js
ctx.send({
    type: "match_result",
    payload: { type: ctx.gameId, winner: "player1", player1: nameOfPlayer0, player2: nameOfPlayer1 }
});
```

`winner` is `"player1"`, `"player2"` or `"draw"`.

### 2. Stylesheet: `frontend/css/battleship.css`

Loaded automatically when we are redirected to the games page. It must have the same file name as the module.

### 3. Info page: `frontend/js/game/battleship.info.js`

Export an `info` string with the HTML shown in the main content of the home page when the game is selected in the sidebar. This is optional, so without it the home page shows the name and description from the database.

```js
export const info = `
<article class="info info-game">
  <div class="info-inner">
    <header class="info-hero">
      <div class="info-hero-text">
        <h1 class="info-title">Battleship</h1>
        <p class="info-lead">Hide your fleet, then take turns firing.</p>
      </div>
    </header>
  </div>
</article>
`;
```

- The file must have the same name as the module, with `.info.js` instead of `.js`. It is only downloaded when the game is selected.
- It is a static HTML file and inserted with `innerHTML`. 
- Wrap everything in `<article class="info">` and use the classes in `frontend/css/info.css` (`info-hero`, `info-meta`, `info-steps`, `info-rules`, `info-fleet`, `info-board`, ...). That stylesheet is scoped under `.info`, so it cannot affect the header, sidebar or footer, and it follows the dark mode toggle.
- The move timer is saved in the database as (`turnSeconds`) and it can change. `<span data-fill="turnSeconds"></span>` is filled in with the number from the database, and an element with `data-if="turnSeconds"` is removed when the game has no move timer.

### 4. Database document in `games`

```json
{
  "_id": "battleship",
  "name": "Battleship",
  "description": "Find and sink your opponent's fleet.",
  "module": "battleship",
  "turnSeconds": 30,
  "order": 2
}
```

- `_id` is the game id used in the queue, Elo and match results.
- `module` is the file name from steps 1 and 2, without extension. Lowercase letters, digits and hyphens only. Without a module the game will be listed as "Coming soon".
- `turnSeconds` is the time per move. You can leave it out for no timer.
- `order` is the position in the game selector, lowest first. Here battleship will have position two since the only other games is tic tac toe with position one. If you give it the same position as another game, they will be sorted alphabetically. 

### 5. Docker images and routing with `config/servers`

Spin up docker images for a game server and matchmaker for the game and add them to `config/servers`

First choose ports to use, for battleship we are using 9090. Spin up the docker images using this port and sett the `game` environmental variable to the games module name.

Then insert this into the server list:

```json
{
  "_id": "servers",
  "_rev": "5-cdf22d6a3a024a96d6a63456a4b6f24c",
  "routers": [
    "192.168.0.115:8080"
  ],
  "matchmaker": [
    "192.168.0.191:8080",
    "192.168.0.191:9090"    <---
  ],
  "matchmakertype": [
    "ticTacToe",
    "battleship"            <---
  ],
  "spillserver": [
    "192.168.0.10:8080",
    "192.168.0.10:9090"     <---
  ],
  "spillservertype": [
    "ticTacToe",
    "battleship"            <---
  ],
  "logikk": [
    "192.168.0.13:8080"
  ]
}
```

Here wwe change four fields. We insert the ip address into the matchmaker and game server fields, and then we tell the router/matchmaker what the server is in the type fields, this has to be at the same index as the ip. We use a games id to tell the type. 

Who reads the list:

- The router uses `matchmaker` and `matchmakertype` to find the matchmaker for a game.
- The matchmaker uses `spillserver` and `spillservertype` to find a game server when it creates a match.
  - Write the address with the port, as above. An address without a port gets `8080`.
  - The list is read again every 30 seconds, so a new game server is used without restarting the matchmaker.
  - With several game servers for the same game they take turns.
  - A game server that does not answer within 3 seconds, or answers with a server error, is left out from the matchmakers list for 2 minutes and the next one is tried.
- The matchmaker sends the address it used to the game server, which saves it in the match document. The router reads it there to send the players to the right game server. If a request has no address, the game server uses its own `SPILLSERVER_IP` and adds the port it listens on (`PORT`) when the variable holds only the IP.

### 6. Nothing to change in the backend code

The servers do not have a list of games in their code. They use the id of the game document from step 4 above:

- **Ratings** are stored in the user document under `userelos.<game id>`. A new user gets a rating of 500 for every game that is in `games` when they register. A user who registered before the game was added has no rating for it, and that counts as 500 everywhere: in the queue, on the home page and in the first match. The rating is written to the user document when their first match in the game is finished.
- **The matchmaker** opens a queue for the games that are in `games` when it starts. A game it has not heard of is looked up in `games` the first time a player tries to queue for it, so a new game does not need a restart. If it does not exist then the server replies with a 404 error.
- **The game server** takes the game and the two players of a match from the matchmaker. From the browser it only takes who won.
- The starting rating 500 is a constant in three places, since the servers share no code: `startingElo` in `backend/logic/internal/auth/ratings.go`, `StartingElo` in `backend/matchmaker/internal/consts/consts.go` and `StartingElo` in `backend/spillserver/internal/elo/eloStruct.go`.

---

## Dark mode

`frontend/js/theme.js` is loaded first in `<body>` on every page. If the user has turned dark mode on in Settings, it puts the class `darkmode` on `<body>` before the page is drawn.

- Write dark styles as `body.darkmode .your-class { ... }`. Do not put the `darkmode` class on other elements.
- A new page needs `<script src="js/theme.js"></script>` as the first thing in `<body>`. It must not be `type="module"`, because modules run after the page is drawn.
- Other scripts use `window.theme.isDark()` and `window.theme.setDark(true)`.
- The choice is saved in the user's browser with `localStorage` (key `rankd-dark-mode`). Nothing is saved until the user turns dark mode on, turning it off removes it from storage.

---

## Settings

The Settings view is `index.html#settings`. The left bar shows the categories (General and Account), and main shows the settings of the one that is picked. It is built by `frontend/js/user_settings.js`.

- A setting is a name and a default in `DEFAULTS` in `frontend/js/settings.js`, and a row in `user_settings.js`. Read it with `getSetting("name")` where it is used.
- Settings are saved in the user's browser with `localStorage` (key `rankd-settings`). Only settings that differ from the default are saved, so nothing is stored for a user who has not changed anything. The last picked game (key `rankd-last-game`) is only saved while "Remember last game" is on.
- The sounds, the tab title and the notification are in `frontend/js/alerts.js`. The sounds are made in the browser, so there are no sound files.
- Account uses two endpoints in the logic server (`backend/logic/internal/auth/account.go`). Both ask for the password again.

| Method | Path | Body | Answer |
|---|---|---|---|
| `POST` | `/api/password` | `{"currentPassword": "...", "newPassword": "..."}` | `204`. `403` when the current password is wrong, `400` when the new one breaks the length rule. |
| `DELETE` | `/api/account` | `{"password": "..."}` | `204`. `403` when the password is wrong. |

Deleting an account removes the user document, with the ratings in it, and every session of the user. Archived matches are kept for the opponents, with the username replaced by `[deleted]`.
