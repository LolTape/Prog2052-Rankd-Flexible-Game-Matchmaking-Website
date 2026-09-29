
const loginButton = document.getElementById("login-button");
const registerButton = document.getElementById("register-button");
const authTitle = document.getElementById("auth-title");

const loginForm = document.getElementById("login-form");
const registerForm = document.getElementById("register-form");


// Bytter til login hvis man skal logge inn
loginButton.addEventListener("click", () => {
    loginForm.classList.remove("hidden");
    registerForm.classList.add("hidden");
    headingTitle.textContent = "Login";

    loginButton.style.display = "none";
    registerButton.style.display = "block";
});

// Bytter til register hvis man skal registrere for første gang
registerButton.addEventListener("click", () => {
    loginForm.classList.add("hidden");
    registerForm.classList.remove("hidden");
    headingTitle.textContent = "Register"

    loginButton.style.display = "block";
    registerButton.style.display = "none";

});

loginForm.addEventListener("submit", async (event) => {
    event.preventDefault();

    const loginUsername = document.getElementById("login-username");
    const loginPassword = document.getElementById("login-password");
    
    const response = await fetch("/api/login", {
        method: "POST",

        headers: {
            "Content-Type": "application/json"
        },
        credentials: "include",
        body: JSON.stringify({
            username: loginUsername.value,
            password: loginPassword.value,
        })
    });

    if (response.ok) {
        window.location.href = "../index.html";
    }
    else {
        console.log("Error");
    }
    
});


registerForm.addEventListener("submit", async (event) => {
    event.preventDefault();

    const registerUsername = document.getElementById("register-username");
    const registerPassword = document.getElementById("register-password");
    
    // Send en request til APIen
    const response = await fetch("/api/register", {
        method: "POST",

        headers: {
            "Content-Type": "application/json"
        },
        
        body: JSON.stringify({
            username: registerUsername.value,
            password: registerPassword.value,
        })
    });



    const data = await response.json();

    if (response.ok) {
        showLogin();
    }
    else {
        console.log("Error");
    }
    

});


function showLogin() {
    loginForm.classList.remove("hidden");
    registerForm.classList.add("hidden");
    authTitle.textContent = "Login";
    authSwitch.classList.remove("register-selected");
}