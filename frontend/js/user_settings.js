// The Settings view of index.html.
import { getSetting, setSetting, clearSettings } from "./settings.js";
import { askNotificationPermission, notificationPermission, playMatchFound, playYourTurn } from "./alerts.js";
import { HTTP_BAD_REQUEST, HTTP_FORBIDDEN, HTTP_UNAUTHORIZED } from "./http_status.js";

// Same rule as the server (MinPasswordLength and MaxPasswordLength in
// backend/logic/internal/consts/consts.go)
const MIN_PASSWORD_LENGTH = 8;
const MAX_PASSWORD_LENGTH = 20;

// One row with a switch. id is the name of the setting in js/settings.js.
function switchRow(id, name, help) {
    return `
        <div class="setting">
            <div class="setting-text">
                <span class="setting-name" id="${id}-name">${name}</span>
                <span class="setting-help" id="${id}-help">${help}</span>
            </div>
            <label class="toggle">
                <input type="checkbox" id="${id}" aria-labelledby="${id}-name" aria-describedby="${id}-help">
                <span class="slider"></span>
            </label>
        </div>
    `;
}

const GENERAL_HTML = `
<article class="info settings">
  <div class="info-inner settings-inner">
    <h1 class="info-title">General</h1>

    <section class="info-section">
      <h2 class="info-heading">Appearance</h2>
      ${switchRow("darkmode-toggle", "Dark mode", "Uses dark colours on every page.")}
    </section>

    <section class="info-section">
      <h2 class="info-heading">Alerts</h2>
      ${switchRow("matchSound", "Match found sound", "Plays a sound when the queue finds a match, and shows it in the tab title if you are in another tab.")}
      ${switchRow("matchNotification", "Match found notification", "")}
      ${switchRow("turnSound", "Your-turn sound", "Plays a sound when it becomes your turn in a game.")}
    </section>

    <section class="info-section">
      <h2 class="info-heading">Playing</h2>
      ${switchRow("rememberGame", "Remember last game", "Opens the site with the game you last picked already selected.")}
      ${switchRow("confirmLeave", "Confirm before leaving a game", "Asks before you leave a match that is still running.")}
    </section>

    <p class="info-note">These settings are saved in this browser, so they are remembered next time. Nothing is saved until you change a setting, and changing it back removes it again.</p>
  </div>
</article>
`;

const ACCOUNT_HTML = `
<article class="info settings">
  <div class="info-inner settings-inner">
    <h1 class="info-title">Account</h1>
    <p class="info-lead" id="account-signed-in" hidden>Signed in as <strong id="account-username"></strong>.</p>

    <section class="info-section">
      <h2 class="info-heading">Change password</h2>
      <form class="settings-form" id="password-form" novalidate>
        <label for="current-password">Current password</label>
        <input type="password" id="current-password" autocomplete="current-password">

        <label for="new-password">New password</label>
        <input type="password" id="new-password" autocomplete="new-password" aria-describedby="new-password-hint">
        <small class="setting-help" id="new-password-hint">${MIN_PASSWORD_LENGTH} to ${MAX_PASSWORD_LENGTH} characters</small>

        <label for="repeat-password">Repeat new password</label>
        <input type="password" id="repeat-password" autocomplete="new-password">

        <p class="settings-message" id="password-message" role="status" aria-live="polite"></p>
        <button type="submit" class="settings-button">Change password</button>
      </form>
    </section>

    <section class="info-section">
      <h2 class="info-heading">Delete account</h2>
      <p class="settings-text">Deletes your user, your ratings and your logins on every device, and the settings saved in this browser. The matches you have played stay in your opponents' history, but without your name. This cannot be undone.</p>
      <button type="button" class="settings-button settings-button--danger" id="delete-start">Delete account</button>

      <form class="settings-form" id="delete-form" hidden novalidate>
        <label for="delete-password">Type your password to confirm</label>
        <input type="password" id="delete-password" autocomplete="current-password">

        <p class="settings-message" id="delete-message" role="status" aria-live="polite"></p>
        <div class="settings-buttons">
          <button type="submit" class="settings-button settings-button--danger">Delete my account</button>
          <button type="button" class="settings-button settings-button--plain" id="delete-cancel">Cancel</button>
        </div>
      </form>
    </section>
  </div>
</article>
`;

// The notification switch also depends on what the browser allows
function notificationHelp() {
    const base = "Shows a notification when a match is found while you are in another tab or window.";

    switch (notificationPermission()) {
        case "unsupported":
            return "This browser does not support notifications.";
        case "denied":
            return "Notifications are blocked for this site in your browser. Allow them in the browser's site settings to use this.";
        case "default":
            return `${base} Your browser asks for permission the next time you search for a match.`;
        default:
            return base;
    }
}

function updateNotificationRow(view) {
    const input = view.querySelector("#matchNotification");
    const permission = notificationPermission();
    const blocked = permission === "unsupported" || permission === "denied";

    input.disabled = blocked;
    input.checked = !blocked && getSetting("matchNotification");
    view.querySelector("#matchNotification-help").textContent = notificationHelp();
}

function setupGeneral(view) {
    // Dark mode is saved by js/theme.js
    const darkMode = view.querySelector("#darkmode-toggle");
    darkMode.checked = window.theme.isDark();
    darkMode.addEventListener("change", () => {
        window.theme.setDark(darkMode.checked);
    });

    // The switches that only save a setting. Turning a sound on plays it once,
    // so the user hears what it is.
    const previews = { matchSound: playMatchFound, turnSound: playYourTurn };
    ["matchSound", "turnSound", "rememberGame", "confirmLeave"].forEach((name) => {
        const input = view.querySelector(`#${name}`);
        input.checked = getSetting(name);
        input.addEventListener("change", () => {
            setSetting(name, input.checked);
            if (input.checked) {
                previews[name]?.();
            }
        });
    });

    // Turning notifications on makes the browser ask for permission, if it has not asked before
    const notification = view.querySelector("#matchNotification");
    updateNotificationRow(view);
    notification.addEventListener("change", async () => {
        setSetting("matchNotification", notification.checked);
        if (notification.checked) {
            await askNotificationPermission();
        }
        updateNotificationRow(view);
    });
}

// Account settings

function showMessage(element, text, isError) {
    element.textContent = text;
    element.classList.toggle("settings-message--error", isError);
    element.classList.toggle("settings-message--ok", !isError);
}

function sendJson(path, method, body) {
    return fetch(path, {
        method,
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body)
    });
}

function setupPasswordForm(view) {
    const form = view.querySelector("#password-form");
    const current = view.querySelector("#current-password");
    const next = view.querySelector("#new-password");
    const repeat = view.querySelector("#repeat-password");
    const message = view.querySelector("#password-message");
    const button = form.querySelector("button[type='submit']");

    form.addEventListener("submit", async (event) => {
        event.preventDefault();

        // Counted in characters like the server does, so æ, ø and å count as one each
        const length = [...next.value].length;
        if (current.value === "") {
            showMessage(message, "Type your current password.", true);
            return;
        }
        if (length < MIN_PASSWORD_LENGTH || length > MAX_PASSWORD_LENGTH) {
            showMessage(message, `The new password must be ${MIN_PASSWORD_LENGTH} to ${MAX_PASSWORD_LENGTH} characters.`, true);
            return;
        }
        if (next.value !== repeat.value) {
            showMessage(message, "The two new passwords are not the same.", true);
            return;
        }

        button.disabled = true;
        try {
            const response = await sendJson("/api/password", "POST", {
                currentPassword: current.value,
                newPassword: next.value
            });

            if (response.status === HTTP_UNAUTHORIZED) {
                window.location.href = "/login/";
                return;
            }
            if (response.status === HTTP_FORBIDDEN) {
                showMessage(message, "The current password is wrong.", true);
                return;
            }
            if (response.status === HTTP_BAD_REQUEST) {
                showMessage(message, `The new password must be ${MIN_PASSWORD_LENGTH} to ${MAX_PASSWORD_LENGTH} characters.`, true);
                return;
            }
            if (!response.ok) {
                throw new Error(`The server answered ${response.status}`);
            }

            form.reset();
            showMessage(message, "Your password is changed. You are logged out on your other devices.", false);
        } catch (error) {
            console.error("Could not change the password:", error);
            showMessage(message, "Could not change the password. Try again.", true);
        } finally {
            button.disabled = false;
        }
    });
}

function setupDeleteForm(view) {
    const start = view.querySelector("#delete-start");
    const form = view.querySelector("#delete-form");
    const password = view.querySelector("#delete-password");
    const message = view.querySelector("#delete-message");
    const button = form.querySelector("button[type='submit']");

    // The first button only shows the form, so one click cannot delete the account
    start.addEventListener("click", () => {
        start.hidden = true;
        form.hidden = false;
        password.focus();
    });

    view.querySelector("#delete-cancel").addEventListener("click", () => {
        form.reset();
        message.textContent = "";
        form.hidden = true;
        start.hidden = false;
        start.focus();
    });

    form.addEventListener("submit", async (event) => {
        event.preventDefault();

        if (password.value === "") {
            showMessage(message, "Type your password to confirm.", true);
            return;
        }

        button.disabled = true;
        try {
            const response = await sendJson("/api/account", "DELETE", { password: password.value });

            if (response.status === HTTP_UNAUTHORIZED) {
                window.location.href = "/login/";
                return;
            }
            if (response.status === HTTP_FORBIDDEN) {
                showMessage(message, "The password is wrong.", true);
                return;
            }
            if (!response.ok) {
                throw new Error(`The server answered ${response.status}`);
            }

            // The account is gone, so what this browser has saved goes too
            clearSettings();
            window.theme.setDark(false);
            window.location.href = "/login/";
        } catch (error) {
            console.error("Could not delete the account:", error);
            showMessage(message, "Could not delete the account. Try again.", true);
        } finally {
            button.disabled = false;
        }
    });
}

function setupAccount(view) {
    // The username is put in the header by js/script.js
    const username = document.getElementById("username")?.textContent.trim();
    if (username) {
        view.querySelector("#account-username").textContent = username;
        view.querySelector("#account-signed-in").hidden = false;
    }

    setupPasswordForm(view);
    setupDeleteForm(view);
}

// The menu in the left bar

const CATEGORIES = [
    { id: "general", name: "General", html: GENERAL_HTML, setup: setupGeneral },
    { id: "account", name: "Account", html: ACCOUNT_HTML, setup: setupAccount }
];

let settingsView = null;

const menu = document.createElement("div");
menu.classList.add("sidebar-scroll");
menu.id = "settings-menu";

CATEGORIES.forEach((category) => {
    const item = document.createElement("button");
    item.type = "button";
    item.classList.add("sidebar-item");
    item.dataset.category = category.id;
    item.textContent = category.name;
    menu.append(item);
});

// One category is always picked
function selectCategory(id) {
    const category = CATEGORIES.find((item) => item.id === id);
    if (!category || !settingsView) {
        return;
    }

    menu.querySelectorAll(".sidebar-item").forEach((item) => {
        const picked = item.dataset.category === id;
        item.classList.toggle("active", picked);
        if (picked) {
            item.setAttribute("aria-current", "page");
        } else {
            item.removeAttribute("aria-current");
        }
    });

    settingsView.innerHTML = category.html;
    category.setup(settingsView);

    if (settingsView.parentElement) {
        settingsView.parentElement.scrollTop = 0;
    }
}

menu.addEventListener("click", (event) => {
    const item = event.target.closest(".sidebar-item");
    if (item) {
        selectCategory(item.dataset.category);
    }
});

// Opens the Settings view: puts the menu in the left bar and shows General,
// which is always the category that is picked first.
export function showSettings(sidebar, view) {
    settingsView = view;
    sidebar.replaceChildren(menu);
    selectCategory("general");
}
