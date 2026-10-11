
import { onMessage, sendMessage } from "./websocket.js"

const messageBox = document.getElementById("message-box");
const sendButton = document.getElementById("chat-send");

// Handles message sending between two players in a match
sendButton.addEventListener("click", () => {
    if (messageBox.value === "") {
        return;
    }
    sendMessage();

    const message = document.createElement("div");
    message.classList.add("message");

    const messageUser = document.createElement("div");
    messageUser.classList.add("message-user");

    const messageText = document.createElement("div");
    messageText.classList.add("message-text");

    message.appendChild(messageUser);
    message.appendChild(messageText);

    messageUser.textContent = "Alice";
    messageText.textContent = messageBox.value;
    
    const chat = document.querySelector(".chatbar-scroll");
    chat.appendChild(message);
    messageBox.value = "";
});





    