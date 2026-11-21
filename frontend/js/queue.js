import { connect, onMessage, sendMessage } from "./websocket.js";
import { gamePageUrl, getGame } from "./game/registry.js";
import { HTTP_UNAUTHORIZED } from "./http_status.js";
import { getSetting } from "./settings.js";
import { MATCH_SOUND_MS, askNotificationPermission, markMatchFound, playMatchFound, prepareSound } from "./alerts.js";

let isSearching = false;
let searchTimer = null;
let searchSeconds = 0;

// Variables used for leaving and displaying queued match
let searchGameName = "";
let queueSocket = null;
let unsubscribeReady = null;
let joining = false;
// True from a match is found until the game page has opened
let matchFound = false;
let leaving = Promise.resolve();

function formatQueueTime(seconds) {
    const minutes = Math.floor(seconds / 60);
    const remainingSeconds = seconds % 60;

    return `${String(minutes).padStart(2, "0")}:${String(remainingSeconds).padStart(2, "0")}`;
}

function updateQueueUI() {
    const button = document.getElementById("searchForMatch-btn");
    const queueTime = document.querySelector(".queue-time");
    const queueGame = document.querySelector(".queue-game");

    if (!button) return;

    if (isSearching) {
        button.classList.add("searching");
        button.textContent = "Leave queue";

        if (queueTime) {
            queueTime.textContent = formatQueueTime(searchSeconds);
        }
        if (queueGame) { queueGame.textContent = `Searching for ${searchGameName}`; }
    } else {
        button.classList.remove("searching");
        button.textContent = "Search for match";

        if (queueTime) {
            queueTime.textContent = "";
        }
        if (queueGame) { queueGame.textContent = ""; }
    }
}

function startSearchTimer() {
    if (isSearching) return;

    isSearching = true;
    searchSeconds = 0;

    updateQueueUI();

    searchTimer = setInterval(() => {
        searchSeconds++;
        updateQueueUI();
    }, 1000);
}

// This should close the queue WebSocket and reset the button.
function leaveQueue() {
    isSearching = false;

    if (searchTimer) {
        clearInterval(searchTimer);
        searchTimer = null;
    }

    if (unsubscribeReady) {
        unsubscribeReady();
        unsubscribeReady = null;
    }

    const socket = queueSocket;
    queueSocket = null;

    if (socket && socket.readyState !== WebSocket.CLOSED) {
        // The next search waits for this, so the matchmaker has let go of the player before they join again.
        leaving = new Promise((resolve) => {
            socket.addEventListener("close", resolve, { once: true });
            setTimeout(resolve, 2000);
        });
        socket.close(1000, "Left queue");
    }

    updateQueueUI();
}

export async function searchForMatch(game) {

    // In queue? Then leave queue
    if (isSearching) {
        leaveQueue();
        return;
    }

    // Actively joining a queue, or on the way into a game? Then do nothing
    if (joining || matchFound) {
        return;
    }

    if (!game) {
        console.error("No game selected");
        return;
    }

    joining = true;

    // Done here because the browser only allows sound, and only asks about notifications after a click.
    prepareSound();
    if (getSetting("matchNotification")) {
        askNotificationPermission();
    }

    try {
        // Checked before joining the queue, so nobody is matched into a game that has no page to play it on.
        let definition;
        try {
            definition = await getGame(game);
        } catch (error) {
            console.error("Could not load the list of games:", error);
            return;
        }

        if (!definition?.playable) {
            console.error(`No game page is configured for "${game}"`);
            return;
        }

        const unsubscribe = onMessage((message) => {
            if (message.type !== "session.ready") {
                return;
            }

            if (!message.sessionId) {
                console.error("Matchmaker sent session.ready without a sessionId");
                return;
            }

            leaveQueue();
            matchFound = true;

            // Tells the game page that the queue opened it, so it can alert a user who is in another tab
            markMatchFound(message.sessionId);

            const url = gamePageUrl(game, message.sessionId);
            if (playMatchFound()) {
                // Lets the sound finish before the page changes
                setTimeout(() => window.location.assign(url), MATCH_SOUND_MS);
            } else {
                window.location.assign(url);
            }
        });
        unsubscribeReady = unsubscribe;

        const response = await fetch("/api/me", {
            method: "GET",
            credentials: "same-origin"
        });

        if (response.status === HTTP_UNAUTHORIZED) {
            leaveQueue();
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

        // Wait until a queue we just left has really been closed
        await leaving;

        const path = `queue/${encodeURIComponent(game)}?player_id=${encodeURIComponent(profile.username.trim())}`;
        const socket = await connect(path);
        queueSocket = socket;

        // If the connection fails, the queue is gone, so reset the button.
        socket.addEventListener("close", () => {
            if (queueSocket === socket) {
                leaveQueue();
            }
        });

        searchGameName = definition.name;
        startSearchTimer();
    } catch (error) {
        leaveQueue();
        console.error("Could not join the match queue:", error);
    } finally {
        joining = false;
    }
}

// Used to gauge if queue button should be clickable or not
export function inQueue() {
    return isSearching;
}