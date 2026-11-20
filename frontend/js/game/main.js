// Entry point for game/index.html.
// Handles everything that is the same for all games (login check, session
// connection, status line, home button, theme) and hands the rest to the
// game module picked by the ?game= URL parameter.
import { connect, sendMessage, onMessage } from "../websocket.js";
import { getGame } from "./registry.js";
import { HTTP_UNAUTHORIZED } from "../http_status.js";

const params = new URLSearchParams(window.location.search);
const sessionId = params.get("sessionId");
const gameId = params.get("game");

const root = document.getElementById("game-root");
const gameStatus = document.getElementById("game-status");
const homeButton = document.getElementById("home-button");
const themeToggle = document.getElementById("theme-toggle");
const moveTimer = document.getElementById("move-timer");
const playerBoxes = [
    document.getElementById("player-one"),
    document.getElementById("player-two")
];

themeToggle.addEventListener("click", () => {
    document.body.classList.toggle("darkmode");
    document.querySelector("#page-top").classList.toggle("darkmode");

    themeToggle.textContent = document.body.classList.contains("darkmode")
        ? "Light mode"
        : "Dark mode";
});


const OPPONENT_GRACE_MS = 2000;
let turnSeconds = 0;
let turnDeadline = null;
let turnIsMine = false;
let turnInterval = null;
let onTurnTimeout = null;

function showTime(seconds) {
    const minutes = String(Math.floor(seconds / 60)).padStart(2, "0");
    const rest = String(seconds % 60).padStart(2, "0");
    moveTimer.textContent = `${minutes}:${rest}`;
}

function stopTimer() {
    clearInterval(turnInterval);
    turnInterval = null;
    turnDeadline = null;
    moveTimer.classList.remove("my-turn", "low-time");
}

function tickTimer() {
    const msLeft = turnDeadline - Date.now();
    const remaining = Math.max(0, Math.ceil(msLeft / 1000));
    showTime(remaining);
    moveTimer.classList.toggle("low-time", remaining <= 5);

    if (msLeft <= (turnIsMine ? 0 : -OPPONENT_GRACE_MS)) {
        const mine = turnIsMine;
        stopTimer();
        onTurnTimeout?.({ mine });
    }
}

// seconds is optional, for a phase that should last longer or shorter than a
// normal turn. Games without turnSeconds have no timer. This was used in battleship to give extra time to place the ships
function startTurn(mine, seconds = turnSeconds) {
    stopTimer();
    if (!turnSeconds || !(seconds > 0)) {
        return;
    }

    turnIsMine = mine;
    turnDeadline = Date.now() + seconds * 1000;
    moveTimer.classList.toggle("my-turn", mine);
    tickTimer();
    turnInterval = setInterval(tickTimer, 250);
}

function showHomeButton() {
    homeButton.hidden = false;
}

const ctx = {
    root,
    sessionId,
    gameId,
    setStatus(text) {
        gameStatus.textContent = text;
    },
    setPlayers(first, second) {
        playerBoxes[0].textContent = first;
        playerBoxes[1].textContent = second;
    },
    send(message) {
        sendMessage(message);
    },
    // startTurn(mine, seconds) overrides the game's normal turn length once.
    startTurn,
    // Stops the move timer, e.g. when the game is decided.
    stopTimer,
    // Shows the home button to the user
    showHomeButton
};

function loadStylesheet(file) {
    return new Promise((resolve) => {
        const link = document.createElement("link");
        link.rel = "stylesheet";
        link.href = `../css/${file}`;
        link.onload = resolve;
        link.onerror = resolve; // a missing stylesheet should not stop the game
        document.head.appendChild(link);
    });
}

async function loadGame() {
    const definition = await getGame(gameId);

    if (!definition?.playable) {
        throw new Error(`No game page is configured for "${gameId}"`);
    }

    document.title = definition.name;
    document.getElementById("game-name").textContent = definition.name;
    turnSeconds = definition.turnSeconds;
    if (turnSeconds) {
        showTime(turnSeconds);
    }

    const [module] = await Promise.all([
        definition.load(),
        definition.css ? loadStylesheet(definition.css) : null
    ]);

    // mount() draws the game into ctx.root and returns the handlers it wants.
    return module.mount(ctx) ?? {};
}

function listenToSession(game) {
    onTurnTimeout = (turn) => game.onTurnTimeout?.(turn);

    onMessage((message) => {
        if (message.type === "session.waiting") {
            ctx.setStatus("Waiting for your opponent to connect...");
        }

        if (message.type === "session.ready") {
            if (message.sessionId !== sessionId) {
                console.error("Received session.ready for an unexpected session");
                return;
            }

            if (message.game && message.game !== gameId) {
                console.error("Received session.ready for an unexpected game:", message.game);
                return;
            }

            game.onReady?.({
                playerIndex: message.playerIndex,
                username: message.playerUsername,
                opponent: message.opponent
            });
        }

        if (message.type === "game.message") {
            game.onGameMessage?.(message.payload);
        }

        if (message.type === "game_over") {
            stopTimer();
            showHomeButton();
            game.onGameOver?.();
        }

        if (message.type === "session.opponent_disconnected") {
            stopTimer();
            showHomeButton();
            game.onOpponentDisconnected?.();
            ctx.setStatus("Your opponent disconnected");
        }
    });
}

async function connectToSession() {
    if (!sessionId) {
        throw new Error("The game URL is missing the sessionId query parameter");
    }

    const response = await fetch("/api/me", {
        method: "GET",
        credentials: "same-origin"
    });

    if (response.status === HTTP_UNAUTHORIZED) {
        window.location.href = "/login/";
        return;
    }

    if (!response.ok) {
        throw new Error("Failed to fetch user");
    }

    const profile = await response.json();

    if (typeof profile.username !== "string" || profile.username.trim() === "") {
        throw new Error("Username is missing from user profile");
    }

    await connect(`play/${encodeURIComponent(sessionId)}`);

    ctx.setStatus("Connected. Waiting for your opponent...");
    console.log("Connected to match as:", profile.username);
}

async function start() {
    let game;

    try {
        game = await loadGame();
    } catch (error) {
        console.error("Could not load the game:", error);
        ctx.setStatus("Could not load this game");
        showHomeButton();
        return;
    }

    // Listen before connecting so no early message is missed.
    listenToSession(game);

    try {
        await connectToSession();
    } catch (error) {
        console.error("Connection failed: ", error);
        showHomeButton();
    }
}

start();
