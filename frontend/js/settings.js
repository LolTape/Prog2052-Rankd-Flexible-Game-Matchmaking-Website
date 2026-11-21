// The user's settings, saved in the browser with localStorage.
//
// A setting is only saved when the user changes it away from its default, and
// changing it back removes it again. So nothing is stored for a user who has
// not touched the settings. Nothing here is sent to the server.

const SETTINGS_KEY = "rankd-settings";
const LAST_GAME_KEY = "rankd-last-game";

export const DEFAULTS = {
    matchSound: true,           // a sound and a tab title when the queue finds a match
    matchNotification: true,    // a browser notification when the queue finds a match
    turnSound: true,            // a sound when it becomes your turn in a game
    rememberGame: false,        // start with the game you last picked already selected
    confirmLeave: true          // ask before leaving a match that is still running
};

// Storage can be blocked, for example in private mode. The settings then still
// work until the page is closed, but they are not remembered.
function read(key) {
    try {
        return localStorage.getItem(key);
    } catch (error) {
        return null;
    }
}

function write(key, value) {
    try {
        if (value === null) {
            localStorage.removeItem(key);
        } else {
            localStorage.setItem(key, value);
        }
    } catch (error) {
        console.warn("Could not save the setting:", error);
    }
}

function readSaved() {
    try {
        const saved = JSON.parse(read(SETTINGS_KEY));
        return saved && typeof saved === "object" ? saved : {};
    } catch (error) {
        return {};
    }
}

// The settings that differ from the defaults
let saved = readSaved();

export function getSetting(name) {
    return typeof saved[name] === "boolean" ? saved[name] : DEFAULTS[name];
}

export function setSetting(name, value) {
    if (value === DEFAULTS[name]) {
        delete saved[name];
    } else {
        saved[name] = value;
    }

    write(SETTINGS_KEY, Object.keys(saved).length > 0 ? JSON.stringify(saved) : null);

    // The remembered game is removed when the user no longer wants it remembered
    if (name === "rememberGame" && !value) {
        write(LAST_GAME_KEY, null);
    }

    // Lets other scripts react right away (js/games.js does, for rememberGame)
    window.dispatchEvent(new CustomEvent("setting-changed", { detail: { name, value } }));
}

// The game that was picked last. Only saved while the rememberGame setting is on.
export function getLastGame() {
    return getSetting("rememberGame") ? read(LAST_GAME_KEY) : null;
}

export function setLastGame(gameId) {
    if (getSetting("rememberGame")) {
        write(LAST_GAME_KEY, gameId);
    }
}

// Removes everything this file has saved. Used when the account is deleted.
export function clearSettings() {
    saved = {};
    write(SETTINGS_KEY, null);
    write(LAST_GAME_KEY, null);
}

// The settings were changed in another tab
window.addEventListener("storage", (event) => {
    if (event.key === SETTINGS_KEY || event.key === null) {
        saved = readSaved();
    }
});
