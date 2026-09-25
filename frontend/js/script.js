import { setupNavigation } from "./navigation.js";
import "./games.js";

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

    window.location.href = "http://localhost:8080/api/login"
});