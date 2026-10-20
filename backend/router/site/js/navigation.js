import { renderUserSettings } from "./user_settings.js";

export function setupNavigation() {

    const sidebar = document.querySelector("#sidebar");
    const settingsLink = document.querySelector("#settings-link");

    settingsLink.addEventListener("click", (event) => {
        event.preventDefault();

        renderUserSettings(sidebar);
    });  
}
