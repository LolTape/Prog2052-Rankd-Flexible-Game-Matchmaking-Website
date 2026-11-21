import { setupNavigation } from "./navigation.js";
import { HTTP_UNAUTHORIZED } from "./http_status.js";

const links = document.querySelectorAll("#page-top nav a");
const profile = document.querySelector(".profile");
const image = profile.querySelector("img");
const logoutButton = document.getElementById("logout-link")


// Funksjon som setter søkelys på et felt i navigasjonsbar
// Sletter .active fra alle alternativ og setter det til den som brukeren trykker
links.forEach(link => {
    link.addEventListener("click", () => {

        links.forEach(item => {
            item.classList.remove("active");
        });
        
        link.classList.add("active");
    
    });
})

// Profilmenyen åpnes når brukeren trykker på profilbildet. Den lukkes igjen når
// brukeren velger noe i den, trykker utenfor den eller trykker Escape.
function setProfileMenu(open) {
    profile.classList.toggle("active", open);
    image.setAttribute("aria-expanded", open);
}

// Gjør at bildet også virker som en knapp med tastaturet (Tab, så Enter)
image.tabIndex = 0;
image.setAttribute("role", "button");
image.setAttribute("aria-label", "Profile menu");
setProfileMenu(false);

image.addEventListener("click", () => {
    setProfileMenu(!profile.classList.contains("active"));
});

image.addEventListener("keydown", (event) => {
    if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        setProfileMenu(!profile.classList.contains("active"));
    }
});

profile.querySelector(".profile-menu").addEventListener("click", () => {
    setProfileMenu(false);
});

document.addEventListener("click", (event) => {
    if (!profile.contains(event.target)) {
        setProfileMenu(false);
    }
});

document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
        setProfileMenu(false);
    }
});

setupNavigation();

logoutButton.addEventListener("click", async () => {
    fetch("/api/logout", {
        method: "POST"
    });

    window.location.href = "/login/"
});

async function loadProfile() {
    const response = await fetch("/api/me", {
        method: "GET",
        credentials: "same-origin"
    });

    if (response.status === HTTP_UNAUTHORIZED) {
        window.location.href = "/login/"
        return;
    }

    if (!response.ok) {
        throw new Error("Could not load user profile");
    }

    const user = await response.json();

    document.getElementById("username").textContent = user.username;
}

// Når page har blitt loaded, skal vi kalle loadProfile
document.addEventListener("DOMContentLoaded", loadProfile);