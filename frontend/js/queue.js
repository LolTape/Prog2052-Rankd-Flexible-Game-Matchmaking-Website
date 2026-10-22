import {connect, sendMessage} from "./websocket.js";

export async function searchForMatch(game) {
    if (!game) {
        console.error("No game selected");
        return;
    }

    try {
        const response = await fetch("/api/me", {
            method: "GET",
            credentials: "same-origin"
        });

        if (response.status === 401) {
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

        let path = `queue/${game}?player_id=${profile.username.trim()}`;

        await connect(path);

        // Ask to be put in queue
        sendMessage({
            Type: "session.join",
            Game: game
            });

    }
    catch( error) {
        console.error("Connection failed: ", error);
        return;
    }

    /*
    if (game === "tictactoe") {
        window.location.href = "../tic-tac-toe/index.html";
        return;
    }
    */
    console.log(game);
    //below is for testing temporary
}