import { searchForMatch } from "./queue.js";
import { games, getGame, isPlayable } from "./game/registry.js";

const gameList = document.querySelector("#game-list");
const mainContent = document.querySelector("#mainContent");
const matchingButton = document.getElementById("searchForMatch-btn");

let selectedGame = null;

// Builds the game selector from the registry, so a game added there shows up
// here without touching the HTML.
export function renderGames(container) {
    const items = Object.entries(games).map(([id, game]) => {
        const item = document.createElement("div");
        item.classList.add("game");
        item.dataset.game = id;

        const name = document.createElement("span");
        name.classList.add("game-name");
        name.textContent = game.name;

        // Icon for game placed here
        const icon = document.createElement("span");
        icon.classList.add("game-icon");

        item.append(name, icon);

        if (!isPlayable(id)) {
            const soon = document.createElement("span");
            soon.classList.add("game-soon");
            soon.textContent = "Coming soon";
            item.append(soon);
        }

        return item;
    });

    container.replaceChildren(...items);
}

function selectGame(id) {
    selectedGame = id;

    // Makes the clicked game the only one with the .active class
    gameList.querySelectorAll(".game").forEach(game => {
        game.classList.toggle("active", game.dataset.game === id);
    });

    // A game without a game page can be looked at, but not queued for
    matchingButton.disabled = !isPlayable(id);

    updateSelectedGameElo(id);

    // Changes the main content of the page
    const heading = document.createElement("h1");
    heading.textContent = getGame(id)?.name ?? "Unknown game";
    mainContent.replaceChildren(heading);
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

renderGames(gameList);

async function updateSelectedGameElo(game) {
    const response = await fetch("/api/me", {
        credentials: "same-origin"
    });

    if (!response.ok) {
        return;
    }

    const profile = await response.json();
    const elo = profile.elo?.[game]?.elo;

    document.getElementById("selected-game-name").textContent =
        getGame(game)?.name ?? "Unknown game";

    document.getElementById("selected-game-elo-value").textContent =
        elo ?? "--";
}
