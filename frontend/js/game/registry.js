// Every game the site knows about
//
// To add a game:
//   1. Create js/game/<your-game>.js that exports mount(ctx) (see tic-tac-toe.js).
//   2. Optionally create css/<your-game>.css for its board.
//   3. Add an entry below. Leave out `load` while a game has no page yet.
//
//   name  - shown in the footer, tab title and on the home page
//   css   - stylesheet in /css, loaded only when this game is played (optional)
//   load  - dynamic import of the game module, so only the played game is downloaded
//   turnSeconds - how long a player has to make a move (optional, no timer without it)
export const games = {
    ticTacToe: {
        name: "Tic-Tac-Toe",
        css: "tic-tac-toe.css",
        turnSeconds: 120,
        load: () => import("./tic-tac-toe.js")
    },
    battleship: {
        name: "Battleship"
        // css: "battleship.css",
        // load: () => import("./battleship.js")
    }
};

export function getGame(id) {
    return Object.hasOwn(games, id) ? games[id] : null;
}

// True when the game has a module that game/index.html can show.
export function isPlayable(id) {
    return typeof getGame(id)?.load === "function";
}

export function gamePageUrl(id, sessionId) {
    const params = new URLSearchParams({ sessionId, game: id });
    return `/game/?${params.toString()}`;
}
