
export function renderUserSettings(sidebar) {
        //updates the sidebar
    sidebar.innerHTML = `
        <div class="sidebar-scroll">
            <div class="setting-row">
                <p>Darkmode</p>
                <label class="toggle">
                    <input type="checkbox" id="darkmode-toggle">
                    <span class="slider"></span>
                </label>
            </div>
            <p class="setting-note">Your choice is saved in this browser, so it is remembered next time. Turning it off removes it again.</p>
        </div>
    `;

    //pointer to the toggle state
    const toggle = document.querySelector("#darkmode-toggle"); 

    //shows the current state, so the switch is on when dark mode already is
    toggle.checked = window.theme.isDark();

    //turns dark mode on or off on every page and remembers the choice
    toggle.addEventListener("change", () => {
        window.theme.setDark(toggle.checked);
    });
}