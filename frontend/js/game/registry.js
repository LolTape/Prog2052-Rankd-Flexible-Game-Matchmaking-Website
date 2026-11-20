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

// AI was used to help generate this check, which is to make sure only safe stuff is passed along and not anything harmful like scripts or links.

import { HTTP_UNAUTHORIZED } from "../http_status.js";

const MODULE_NAME = /^[a-z0-9][a-z0-9-]*$/;

let gamesPromise = null;

function toGame(doc) {
    const module = typeof doc.module === "string" && MODULE_NAME.test(doc.module)
        ? doc.module
        : null;

    return {
        id: doc.id,
        name: doc.name || doc.id,
        description: doc.description || "",
        turnSeconds: Number(doc.turnSeconds) || 0,
        // True when the game has a module that game/index.html can show.
        playable: module !== null,
        css: module ? `${module}.css` : null,
        // Dynamic import, so only the game being played is downloaded.
        load: module ? () => import(`./${module}.js`) : null,
        loadInfo: module ? () => import(`./${module}.info.js`).then((m) => m.info) : null
    };
}

async function fetchGames() {
    const response = await fetch("/api/games", {
        method: "GET",
        credentials: "same-origin"
    });

    if (response.status === HTTP_UNAUTHORIZED) {
        window.location.href = "/login/";
        return [];
    }

    if (!response.ok) {
        throw new Error("Could not load the list of games");
    }

    const docs = await response.json();
    return docs.filter((doc) => typeof doc.id === "string" && doc.id !== "").map(toGame);
}

// All games, in display order. Fetched once per page load.
export function loadGames() {
    if (!gamesPromise) {
        gamesPromise = fetchGames().catch((error) => {
            gamesPromise = null; // let the next call try again
            throw error;
        });
    }
    return gamesPromise;
}

export async function getGame(id) {
    const games = await loadGames();
    return games.find((game) => game.id === id) ?? null;
}

export function gamePageUrl(id, sessionId) {
    const params = new URLSearchParams({ sessionId, game: id });
    return `/game/?${params.toString()}`;
}
