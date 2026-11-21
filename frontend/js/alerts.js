// Sounds, the tab title and browser notifications that tell the user that a
// match is found or that it is their turn. Each one checks its setting in
// js/settings.js.
//
// The sounds are made with the Web Audio API, so there are no sound files.
import { getSetting } from "./settings.js";

const ICON = "/assets/Logoer/Logoer/rankd_icon.png";

// Set by the queue when it finds a match, and read by the game page it opens.
// sessionStorage is used because it is gone when the tab is closed.
const MATCH_FOUND_KEY = "rankd-match-found";

// How long the match found sound lasts, in milliseconds
export const MATCH_SOUND_MS = 600;

// Sound

let audio = null;

// Browsers only let a page make sound after the user has clicked or pressed a
// key on it. This gets the sound ready, and is harmless to call many times.
export function prepareSound() {
    const AudioContext = window.AudioContext || window.webkitAudioContext;
    if (!AudioContext) {
        return;
    }
    if (!audio) {
        audio = new AudioContext();
    }
    if (audio.state === "suspended") {
        audio.resume().catch(() => {});
    }
}

["pointerdown", "keydown"].forEach((type) => {
    window.addEventListener(type, prepareSound, { capture: true });
});

function scheduleTones(tones) {
    const now = audio.currentTime;
    tones.forEach(([frequency, start, length]) => {
        const oscillator = audio.createOscillator();
        const volume = audio.createGain();

        oscillator.type = "sine";
        oscillator.frequency.value = frequency;

        // Fades in and out, so the tone does not click
        volume.gain.setValueAtTime(0, now + start);
        volume.gain.linearRampToValueAtTime(0.18, now + start + 0.02);
        volume.gain.exponentialRampToValueAtTime(0.001, now + start + length);

        oscillator.connect(volume).connect(audio.destination);
        oscillator.start(now + start);
        oscillator.stop(now + start + length + 0.02);
    });
}

// Plays short tones after each other. Each tone is [frequency in Hz, start in
// seconds, length in seconds]. Returns true when the sound started right away.
function playTones(tones) {
    prepareSound();
    if (!audio) {
        return false;
    }

    if (audio.state === "running") {
        scheduleTones(tones);
        return true;
    }

    // The browser may be about to allow sound, because the user has just
    // clicked. The sound is played if that happens within half a second, and
    // dropped if not, so it never plays long after what it was for.
    const asked = performance.now();
    audio.resume().then(() => {
        if (performance.now() - asked < 500) {
            scheduleTones(tones);
        }
    }).catch(() => {});
    return false;
}

// Three rising notes. Returns true when the sound is playing.
export function playMatchFound() {
    if (!getSetting("matchSound")) {
        return false;
    }
    return playTones([[523.25, 0, 0.18], [659.25, 0.14, 0.18], [783.99, 0.28, 0.3]]);
}

// One short note
export function playYourTurn() {
    if (!getSetting("turnSound")) {
        return false;
    }
    return playTones([[659.25, 0, 0.22]]);
}

// Tab title

// Shows a message in the tab title, switching with the normal title, until the
// user looks at the tab again. Does nothing when the tab is already showing.
function alertInTitle(message) {
    if (!document.hidden) {
        return;
    }

    const normalTitle = document.title;
    let showMessage = true;

    const timer = setInterval(() => {
        showMessage = !showMessage;
        document.title = showMessage ? message : normalTitle;
    }, 1000);
    document.title = message;

    document.addEventListener("visibilitychange", function stop() {
        if (document.hidden) {
            return;
        }
        clearInterval(timer);
        document.title = normalTitle;
        document.removeEventListener("visibilitychange", stop);
    });
}

// Browser notifications

// "granted", "denied", "default" (not asked yet) or "unsupported"
export function notificationPermission() {
    return "Notification" in window ? Notification.permission : "unsupported";
}

// Makes the browser ask the user for permission, if it has not asked before.
// Has to be called from a click and returns the permission afterwards.
export async function askNotificationPermission() {
    if (notificationPermission() !== "default") {
        return notificationPermission();
    }
    try {
        return await Notification.requestPermission();
    } catch (error) {
        return notificationPermission();
    }
}

function showNotification(title, body) {
    if (!getSetting("matchNotification") || notificationPermission() !== "granted") {
        return;
    }
    try {
        const notification = new Notification(title, { body, icon: ICON, tag: "rankd-match" });
        notification.onclick = () => {
            window.focus();
            notification.close();
        };
    } catch (error) {
        // Some mobile browsers only allow notifications from a service worker
        console.warn("Could not show the notification:", error);
    }
}

// Match found

// Called by the queue right before it opens the game page
export function markMatchFound(sessionId) {
    try {
        sessionStorage.setItem(MATCH_FOUND_KEY, sessionId);
    } catch (error) {
        // Without the mark, the game page just does not announce the match
    }
}

// Called by the game page when the game has loaded. If the page was opened by
// the queue while the user was in another tab or window, the tab title and a
// notification tell them that the match is ready.
export function announceMatchFound(sessionId, gameName) {
    let marked = null;
    try {
        marked = sessionStorage.getItem(MATCH_FOUND_KEY);
        sessionStorage.removeItem(MATCH_FOUND_KEY);
    } catch (error) {
        return;
    }

    if (marked !== sessionId || !document.hidden) {
        return;
    }

    if (getSetting("matchSound")) {
        alertInTitle(`Match found: ${gameName}`);
    }
    showNotification("Match found", `Your ${gameName} match is ready.`);
}
