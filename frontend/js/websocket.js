export let conn = null;
let connectionPromise = null;
const handlers = new Set();

export function connect() {
    if (conn?.readyState === WebSocket.OPEN) {
        return Promise.resolve(conn);
    }

    if (conn?.readyState === WebSocket.CONNECTING && connectionPromise) {
        return connectionPromise;
    }

    const protocol = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(`${protocol}//${location.host}/ws`);
    conn = ws;

    connectionPromise = new Promise((resolve, reject) => {
        let settled = false;

        ws.onopen = () => {
            settled = true;
            resolve(ws);
        };

        ws.onmessage = (event) => {
            try {
                const message = JSON.parse(event.data);
                handlers.forEach((handler) => {
                    try {
                        handler(message);
                    } catch (error) {
                        console.error("WebSocket message handler failed:", error);
                    }
                });
            } catch (error) {
                console.error("Invalid WebSocket message:", error);
            }
        };

        ws.onerror = (error) => {
            console.error("WebSocket error:", error);
            if (!settled) {
                settled = true;
                reject(new Error("WebSocket connection failed"));
            }
        };

        ws.onclose = (event) => {
            console.info("WebSocket closed", {
                code: event.code,
                reason: event.reason,
                clean: event.wasClean
            });

            if (!settled) {
                settled = true;
                reject(new Error("WebSocket connection closed before it was established"));
            }

            if (conn === ws) {
                conn = null;
                connectionPromise = null;
            }
        };
    });

    return connectionPromise;
}

export function sendMessage(message) {
    if (!conn || conn.readyState !== WebSocket.OPEN) {
        throw new Error("WebSocket is not connected");
    }

    conn.send(JSON.stringify(message));
}

export function onMessage(handler) {
    handlers.add(handler);
    return () => handlers.delete(handler);
}

export async function registerPlayer(username) {
    if (typeof username !== "string" || username.trim() === "") {
        throw new Error("A username is required to register the player");
    }

    await connect();
    sendMessage({
        type: "player.register",
        playerId: username.trim()
    });
}

export async function joinSession(game) {
    if (typeof game !== "string" || game.trim() === "") {
        throw new Error("A game name is required to join a session");
    }

    await connect();
    sendMessage({
        type: "session.join",
        game: game.trim()
    });
}
