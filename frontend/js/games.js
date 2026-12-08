import { loadGames } from "./game/registry.js";
import { inQueue, searchForMatch } from "./queue.js";
import { info as homeInfo } from "./home.info.js";
import { getLastGame, setLastGame } from "./settings.js";
import { showSettings } from "./user_settings.js";

const gameList = document.querySelector("#game-list");
const mainContent = document.querySelector("#mainContent");
const gamesView = document.querySelector("#games-view");
const statisticsView = document.querySelector("#statistics-view");
const settingsView = document.querySelector("#settings-view");
const profileView = document.querySelector("#profile-view");
const friendsView = document.querySelector("#friends-view");
const matchingButton = document.getElementById("searchForMatch-btn");
const homeLinks = document.querySelectorAll(".home-link");

let games = [];
let selectedGame = null;

// Builds the game selector from the list of games in the database.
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

// Shows the name and description from the database, in the same layout as the info pages. Used for games that have no
// info file yet.
function showFallback(game) {
    const article = document.createElement("article");
    article.classList.add("info", "info-game");

    const inner = document.createElement("div");
    inner.classList.add("info-inner");

    const heading = document.createElement("h1");
    heading.classList.add("info-title");
    heading.textContent = game.name;

    const description = document.createElement("p");
    description.classList.add("info-lead");
    description.textContent = game.description;

    inner.append(heading, description);

    if (!game.playable) {
        const note = document.createElement("p");
        note.classList.add("info-note");
        note.textContent = "This game is coming soon.";
        inner.append(note);
    }

    article.append(inner);
    gamesView.replaceChildren(article);
}

function fillGameFacts(root, game) {
    const facts = {
        turnSeconds: game.turnSeconds,
        playable: game.playable,
        comingSoon: !game.playable
    };

    root.querySelectorAll("[data-if]").forEach((element) => {
        if (!facts[element.dataset.if]) {
            element.remove();
        }
    });

    root.querySelectorAll("[data-fill]").forEach((element) => {
        const value = facts[element.dataset.fill];
        if (value !== undefined && typeof value !== "boolean") {
            element.textContent = value;
        }
    });
}

// Injects the game's info HTML (js/game/<module>.info.js) into the main content. Games without an info file, or whose
// file fails to load, show their name and description from the database instead.
async function showGameInfo(game) {
    let html = "";

    if (game.loadInfo) {
        try {
            html = await game.loadInfo();
        } catch (error) {
            console.warn(`No info page for "${game.id}":`, error);
        }
    }

    // The user may have picked another game while the info was loading
    if (selectedGame !== game.id) {
        return;
    }

    if (typeof html !== "string" || html.trim() === "") {
        showFallback(game);
        return;
    }

    gamesView.innerHTML = html;
    fillGameFacts(gamesView, game);
    mainContent.scrollTop = 0;
}

// Shows the home page.
function showHome() {
    gamesView.innerHTML = homeInfo;
    if (games.length > 0) {
        renderGameCards(gamesView, games);
    }
    mainContent.scrollTop = 0;
}

// Builds the clickable game cards on the home page from the list of games in the database.
function renderGameCards(root, games) {
    const list = root.querySelector("[data-fill-list='games']");
    const template = list?.querySelector("template");
    if (!list || !template) {
        return;
    }

    const cards = games.map((game) => {
        const card = template.content.firstElementChild.cloneNode(true);
        const button = card.querySelector(".info-game-card");
        button.dataset.selectGame = game.id;
        card.querySelector("[data-fill='name']").textContent = game.name;
        card.querySelector("[data-fill='description']").textContent = game.description;
        fillGameFacts(card, game);
        return card;
    });
    list.replaceChildren(...cards);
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

    // Remembered for the next visit, if the user has turned that setting on
    setLastGame(game.id);

    // Tells the rest of the page which game was picked. statistics/statistics.js
    // listens for this to load the statistics for the game.
    window.dispatchEvent(new CustomEvent("game-selected", {
        detail: { gameId: game.id, gameName: game.name }
    }));

    // Changes the content of the games view
    showGameInfo(game);
}

// Goes back to the home page.
function deselectGame() {
    selectedGame = null;

    gameList.querySelectorAll(".game").forEach((item) => {
        item.classList.remove("active");
    });

    matchingButton.disabled = false;

    document.getElementById("selected-game-name").textContent = "No game selected";
    document.getElementById("selected-game-elo-value").textContent = "--";

    window.dispatchEvent(new CustomEvent("game-deselected"));

    showHome();
}

// One listener on the list instead of one per game.
gameList.addEventListener("click", (event) => {
    const game = event.target.closest(".game");
    if (game) {
        selectGame(game.dataset.game);
    }
});

gamesView.addEventListener("click", (event) => {
    const card = event.target.closest("[data-select-game]");
    if (card) {
        selectGame(card.dataset.selectGame);
    }
});

// Main has three views and shows one at a time:
//   games       the info about the site and the games (this file)
//   statistics  the statistics of the user (statistics/statistics.js)
//   settings    the settings of the user (js/user_settings.js)
// More can be added for friends tab
function currentView() {
    if (location.hash === "#statistics") {
        return "statistics";
    }
    if (location.hash === "#settings") {
        return "settings";
    }
    if (location.hash === "#profile") {
        return "profile";
    }
    if (location.hash === "#friends") {
        return "friends";
    }
    return "games";
}

function showView() {
    const view = currentView();

    gamesView.hidden = view !== "games";
    statisticsView.hidden = view !== "statistics";
    settingsView.hidden = view !== "settings";
    profileView.hidden = view !== "profile";
    friendsView.hidden = view !== "friends";

    // Marks the view in the header
    document.querySelectorAll("#page-top nav a").forEach((link) => {
        link.classList.toggle("active", link.dataset.view === view);
    });

    // The left bar shows the settings menu in the settings view, and the game list in the other views
    const sidebar = document.querySelector("#sidebar");
    if (view === "settings") {
        showSettings(sidebar, settingsView);
    } else if (!sidebar.contains(gameList)) {
        sidebar.replaceChildren(gameList);
    }

    mainContent.scrollTop = 0;

    window.dispatchEvent(new CustomEvent("view-changed", { detail: { view } }));
}

// Runs when "Statistics" in the header or "Settings" in the profile menu is clicked,
// and on the back and forward buttons
window.addEventListener("hashchange", showView);

// The "Remember last game" setting was turned on while a game is picked, so that game is remembered
window.addEventListener("setting-changed", (event) => {
    if (event.detail.name === "rememberGame" && event.detail.value && selectedGame !== null) {
        setLastGame(selectedGame);
    }
});

function goHome(event) {
    event.preventDefault();

    deselectGame();

    // Takes #statistics out of the address without reloading the page
    if (currentView() !== "games") {
        history.pushState(null, "", location.pathname + location.search);
    }

    showView();
}

// THis lets us have multiple links that go home, without reloading the site if we are in a queue
homeLinks.forEach((link) => {
    link.addEventListener("click", goHome);
});

matchingButton.addEventListener("click", () => {
    searchForMatch(selectedGame);
});

async function start() {
    // The home page is shown right away. Then game cards are added to it when
    // the list of games has loaded.
    showHome();
    showView();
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

    // No game has been selected yet, so the home page is still showing
    if (selectedGame === null) {
        renderGameCards(gamesView, games);
    }

    // Picks the game from the last visit, if the user has turned that setting on
    const lastGame = getLastGame();
    if (selectedGame === null && games.some((game) => game.id === lastGame)) {
        selectGame(lastGame);
    }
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
