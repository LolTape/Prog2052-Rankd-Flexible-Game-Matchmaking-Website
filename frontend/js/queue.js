import { connect, onMessage, sendMessage } from "./websocket.js";
import { gamePageUrl, getGame } from "./game/registry.js";

let isSearching = false;
let searchTimer = null;
let searchSeconds = 0;

function formatQueueTime(seconds) {
    const minutes = Math.floor(seconds / 60);
    const remainingSeconds = seconds % 60;

    return `${String(minutes).padStart(2, "0")}:${String(remainingSeconds).padStart(2, "0")}`;
}

function updateQueueUI() {
    const button = document.getElementById("searchForMatch-btn");
    const queueTime = document.querySelector(".queue-time");

    if (!button) return;

    if (isSearching) {
        button.classList.add("searching");
        button.textContent = "Leave queue";

        if (queueTime) {
            queueTime.textContent = formatQueueTime(searchSeconds);
        }
    } else {
        button.classList.remove("searching");
        button.textContent = "Search for match";

        if (queueTime) {
            queueTime.textContent = "";
        }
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

// Implement leaving the queue later.
// This should close the queue WebSocket and reset the button.
function leaveQueue() {
    isSearching = false;

    if (searchTimer) {
        clearInterval(searchTimer);
        searchTimer = null;
    }

    updateQueueUI();
}

export async function searchForMatch(game) {
    if (!game) {
        console.error("No game selected");
        return;
    }


    // Checked before joining the queue, so nobody is matched into a game
    // that has no page to play it on.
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


        unsubscribe();
        leaveQueue();
        window.location.assign(gamePageUrl(game, message.sessionId));
    });

    try {
        const response = await fetch("/api/me", {
            method: "GET",
            credentials: "same-origin"
        });

        if (response.status === 401) {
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

        const path = `queue/${encodeURIComponent(game)}?player_id=${encodeURIComponent(profile.username.trim())}`;
        await connect(path);
        startSearchTimer();
    } catch (error) {
        leaveQueue();
        console.error("Could not join the match queue:", error);
    }
}