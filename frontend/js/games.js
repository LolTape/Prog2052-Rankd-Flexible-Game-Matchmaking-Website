import { loadGames } from "./game/registry.js";
import { inQueue, searchForMatch } from "./queue.js";


const gameList = document.querySelector("#game-list");
const mainContent = document.querySelector("#mainContent");
const matchingButton = document.getElementById("searchForMatch-btn");

let games = [];
let selectedGame = null;

// Builds the game selector from the list of games in the database, so a game
// added there shows up here without touching the HTML.
export function renderGames(container, games) {
    const items = games.map((game) => {
        const item = document.createElement("div");
        item.classList.add("game");
        item.dataset.game = game.id;

        const name = document.createElement("span");
        name.classList.add("game-name");
        name.textContent = game.name;

        // Icon for game placed here
        const icon = document.createElement("span");
        icon.classList.add("game-icon");

        item.append(name, icon);

        if (!game.playable) {
            const soon = document.createElement("span");
            soon.classList.add("game-soon");
            soon.textContent = "Coming soon";
            item.append(soon);
        }

        return item;
    });

    container.replaceChildren(...items);
}

function showMessage(container, text) {
    const message = document.createElement("p");
    message.classList.add("game-list-message");
    message.textContent = text;
    container.replaceChildren(message);
}

function selectGame(id) {
    const game = games.find((item) => item.id === id);
    if (!game) {
        return;
    }

    selectedGame = game.id;

    // Makes the clicked game the only one with the .active class
    gameList.querySelectorAll(".game").forEach((item) => {
        item.classList.toggle("active", item.dataset.game === game.id);
    });

    // A game without a game page can be looked at, but not queued for
    matchingButton.disabled = !game.playable && !inQueue();

    updateSelectedGameElo(game);

    // Changes the main content of the page
    const heading = document.createElement("h1");
    heading.textContent = game.name;
    const description = document.createElement("p");
    description.textContent = game.description;
    if (document.body.dataset.page === "statistics") {
        window.dispatchEvent(new CustomEvent("game-selected", {
            detail: { gameId: game.id, gameName: game.name }
        }));
    } else {
        const heading = document.createElement("h1");
        heading.textContent = game.name;
        const description = document.createElement("p");
        description.textContent = game.description;
        mainContent.replaceChildren(heading, description);
}
}

// One listener on the list instead of one per game, so it keeps working
// when the list is rendered again.
gameList.addEventListener("click", (event) => {
    const game = event.target.closest(".game");
    if (game) {
        selectGame(game.dataset.game);
    }
});

matchingButton.addEventListener("click", () => {
    searchForMatch(selectedGame);
});

async function start() {
    showMessage(gameList, "Loading games...");

    try {
        games = await loadGames();
    } catch (error) {
        console.error("Could not load games:", error);
        showMessage(gameList, "Could not load games");
        return;
    }

    if (games.length === 0) {
        showMessage(gameList, "No games available");
        return;
    }

    renderGames(gameList, games);
}

start();

async function updateSelectedGameElo(game) {
    const response = await fetch("/api/me", {
        credentials: "same-origin"
    });

    if (!response.ok) {
        return;
    }

    const profile = await response.json();
    const elo = profile.elo?.[game.id]?.elo;

    // The user may have picked another game while this was loading
    if (selectedGame !== game.id) {
        return;
    }

    document.getElementById("selected-game-name").textContent = game.name;

    document.getElementById("selected-game-elo-value").textContent =
        elo ?? "--";
}
