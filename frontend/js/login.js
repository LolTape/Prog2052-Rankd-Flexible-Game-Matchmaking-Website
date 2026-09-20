
const loginButton = document.getElementById("login-button");
const registerButton = document.getElementById("register-button");
const headingTitle = document.getElementById("auth-title");

const loginForm = document.getElementById("login-form");
const registerForm = document.getElementById("register-form");


// Bytter til login hvis man skal logge inn
loginButton.addEventListener("click", () => {
    loginForm.classList.remove("hidden");
    registerForm.classList.add("hidden");
    headingTitle.textContent = "Login"
});

// Bytter til register hvis man skal registrere for første gang
registerButton.addEventListener("click", () => {
    loginForm.classList.add("hidden");
    registerForm.classList.remove("hidden");
    headingTitle.textContent = "Register"

});

