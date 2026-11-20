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

// Funksjon som håndterer trykk på profilknappen
image.addEventListener("click", () => {
    profile.classList.toggle("active");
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