import { connect, onMessage, sendMessage } from "./websocket.js";

export async function searchForMatch(game) {
    if (!game) {
        console.error("No game selected");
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

        if (game !== "tictactoe") {
            console.error(`No game page is configured for "${game}"`);
            return;
        }

        unsubscribe();
        const params = new URLSearchParams({
            sessionId: message.sessionId,
            game
        });
        window.location.assign(`/tic-tac-toe/index.html?${params.toString()}`);
    });

    try {
        const response = await fetch("/api/me", {
            method: "GET",
            credentials: "same-origin"
        });

        if (response.status === 401) {
            unsubscribe();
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
        sendMessage({
            type: "session.join",
            game
        });
    } catch (error) {
        unsubscribe();
        console.error("Could not join the match queue:", error);
    }
}
