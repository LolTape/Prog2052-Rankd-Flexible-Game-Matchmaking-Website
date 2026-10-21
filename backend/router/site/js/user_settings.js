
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
        </div>
    `;

    //pointer to the toggle state
    const toggle = document.querySelector("#darkmode-toggle"); 

    //adds or removes darkmode class to content class
    toggle.addEventListener("change", () => {
        document.querySelector(".content").classList.toggle("darkmode", toggle.checked);
        document.querySelector("#page-top").classList.toggle("darkmode", toggle.checked);
        document.querySelector(".sidebar").classList.toggle("darkmode", toggle.checked);
        document.querySelector(".footer").classList.toggle("darkmode", toggle.checked);
    });
}