// Dark mode for every page.
(function () {
    const KEY = "rankd-dark-mode";

    // Storage can be blocked, for example in private mode. Dark mode then still
    // works, but it is not remembered.
    function isSaved() {
        try {
            return localStorage.getItem(KEY) === "on";
        } catch (error) {
            return false;
        }
    }

    function save(dark) {
        try {
            if (dark) {
                localStorage.setItem(KEY, "on");
            } else {
                localStorage.removeItem(KEY);
            }
        } catch (error) {
            console.warn("Could not save the dark mode setting:", error);
        }
    }

    function apply(dark) {
        document.body.classList.toggle("darkmode", dark);

        // Keeps the switch in Settings in step, if it is showing
        const toggle = document.querySelector("#darkmode-toggle");
        if (toggle) {
            toggle.checked = dark;
        }
    }

    window.theme = {
        isDark() {
            return document.body.classList.contains("darkmode");
        },
        setDark(dark) {
            apply(dark);
            save(dark);
        }
    };

    apply(isSaved());

    // The setting was changed in another tab
    window.addEventListener("storage", (event) => {
        if (event.key === KEY || event.key === null) {
            apply(isSaved());
        }
    });
})();
