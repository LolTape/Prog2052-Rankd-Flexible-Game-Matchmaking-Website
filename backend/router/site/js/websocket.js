export let conn = null;
let connectionPromise = null;   // Bruker promise slik at 
const handlers = new Set();     // Inneholder server messages (enten text message eller player interaksjoner)

// Kobler brukere til en WebSocket for live interaksjon
export function connect() {
    // Hvis det allerede eksisterer en connection, bruk den.
    if (conn && conn.readyState === WebSocket.OPEN) {
        return Promise.resolve(conn);
    }

    if (conn && conn.readyState === WebSocket.CONNECTING && connectionPromise) {
        return connectionPromise;
    }

    const protocol = location.protocol === "https:" ? "wss:" : "ws:";

    // Kaller server-side websockets for å koble til den
    const ws = new WebSocket(`${protocol}//${document.location.host}/ws`);

    conn = ws;

    connectionPromise =  new Promise((resolve, reject) => {
        let settled = false;    // tracker om connection er satt eller ei
        ws.onopen = () => {
            settled = true;

            console.log("Websocket connection established");
            resolve(ws);
        };
        
        // Parse meldingen som man får fra brukeren 
        ws.onmessage = (event) => {
            try {
                const message = JSON.parse(event.data);
                console.log("Received: ", message);

                // Kaller tilsvarende handler basert på event (f.eks. message.type === Game.move eller session.ready, tenk Webhooks)
                handlers.forEach(handler => {
                    try {
                        handler(message);
                    } catch (error) {
                        console.error("Message handler failed: ", error);
                    }
                });  
            } catch (error) {
                console.error("Invalid server message", error);
            }
        };

        ws.onerror = (error) => {
            console.log("Websocket error: ", error);

            if (!settled) {
                settled = true;
                reject(new Error("Websocket connection failed"));
            }
        };

        ws.onclose = (event) => {
            // TODO: Remove after matchmaking is done and successful
            console.log("Websocket CLOSED", {
                code: event.code,
                reason: event.reason,
                clean: event.wasClean
            });
            
            // Hvis det var aldri en connection
            if (!settled) {
                settled = true;
                reject(new Error("Websocket connection failed"));
            }

            // Hvis det er en connection før .onopen kjører, slutt connection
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
        throw new Error("Websocket is not connected");
    }
    conn.send(JSON.stringify(message));
    return true;
}

// Funksjonen som brukes til å abonnere på events (litt Webhooks opplegg)
export function onMessage(handler) {
    handlers.add(handler);
    return () => handlers.delete(handler);
}


    