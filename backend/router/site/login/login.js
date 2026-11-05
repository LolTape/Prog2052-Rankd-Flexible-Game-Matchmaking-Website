
const loginButton = document.getElementById("login-button");
const registerButton = document.getElementById("register-button");
const authTitle = document.getElementById("auth-title");

const loginForm = document.getElementById("login-form");
const registerForm = document.getElementById("register-form");


// Bytter til login hvis man skal logge inn
function showLogin () {
    loginForm.classList.remove("hidden");
    registerForm.classList.add("hidden");
    authTitle.textContent = "Login";

    loginButton.style.display = "none";
    registerButton.style.display = "block";
};

// Bytter til register hvis man skal registrere for første gang
function showRegister () {
    loginForm.classList.add("hidden");
    registerForm.classList.remove("hidden");
    authTitle.textContent = "Register";
    
    loginButton.style.display = "block";
    registerButton.style.display = "none";
    
};

loginButton.addEventListener("click", showLogin);
registerButton.addEventListener("click", showRegister);

async function loginRequest (innUsername, innPassword) {
    try {
        const response = await fetch("/api/login", {
            method: "POST",
            headers: {
                "Content-Type": "application/json"
            },
            credentials: "include",
            body: JSON.stringify({
                username: innUsername.value,
                password: innPassword.value
            })
        });

        if (response.ok) {
            window.location.href = "../index.html";
        } else {
            alert("Could not log in");
        }
    } catch (error) {
        console.error("Login error:", error);
        alert("Could not connect to the server");
    }
}

loginForm.addEventListener("submit", async (event) => {
    event.preventDefault();

    const loginUsername = document.getElementById("login-username");
    const loginPassword = document.getElementById("login-password");
    
    await loginRequest(loginUsername, loginPassword);
    
});


registerForm.addEventListener("submit", async (event) => {
    event.preventDefault();

    const registerUsername = document.getElementById("register-username");
    const registerPassword = document.getElementById("register-password");
    
    // Send en request til APIen
    try {
        const response = await fetch("/api/register", {
            method: "POST",
            headers: {
                "Content-Type": "application/json"
            },
            body: JSON.stringify({
                username: registerUsername.value,
                password: registerPassword.value
            })
        });

        if (response.ok) {
            // Logger inn automatisk etter registrering
            await loginRequest(registerUsername, registerPassword);
        } else {
            alert("Could not create user");
        }
    } catch (error) {
        console.error("Registration error:", error);
        alert("Could not connect to the server");
    }
});
