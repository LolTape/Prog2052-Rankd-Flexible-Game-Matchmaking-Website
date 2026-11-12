
import { onMessage, sendMessage } from "./websocket.js"

const messageBox = document.getElementById("message-box");
const sendButton = document.getElementById("chat-send");
const chat = document.querySelector(".chatbar-scroll");

// Displays a new message on the chatbox
function displayMessage(username, text) {
    const message = document.createElement("div");
    message.classList.add("message");

    const messageUser = document.createElement("div");
    messageUser.classList.add("message-user");

    const messageText = document.createElement("div");
    messageText.classList.add("message-text");

    messageUser.textContent = username;
    messageText.textContent = text;

    message.appendChild(messageUser);
    message.appendChild(messageText);

    chat.appendChild(message);

}

// Responsible for sending messages in the chatbox
function handleSendMessage() {
    try {
        const text = messageBox.value.trim();

        if (text === "") {
            return;
        }

        // Sends message through websocket
        sendMessage({
            type: "chat.message",
            payload: {
                text: text
            }
        });

        displayMessage(localPlayerID, text);

        // Empty the box after message is sent
        messageBox.value = "";
    }
    catch (error) {
        console.error("Failed to send chat message:", error);
    }
}

sendButton.addEventListener("click", handleSendMessage)

let localPlayerID = "";
let opponentPlayerID = "";
let localPlayerIndex = -1;


onMessage((message) => {
    // Get the players usernames
    if (message.type === "session.ready") {
        localPlayerID = message.playerUsername;
        opponentPlayerID = message.opponent;
        localPlayerIndex = message.playerIndex;
        return;
    }

    if (message.type !== "chat.message") {
        return;
    }

    const text = message.payload?.text;
    if (text.trim() === "" || typeof text !== "string") {
        return;
    }

    const username = message.playerIndex === localPlayerIndex ? localPlayerID : opponentPlayerID;

    displayMessage(username, text);
    
})





    