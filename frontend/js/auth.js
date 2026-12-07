/* ================================================================
   Экран входа / первичной настройки.
   ================================================================ */
(function () {
    "use strict";

    let mode = "login";
    let onAuthed = null;

    function showAuth(m) {
        mode = m;
        App.el("authOverlay").classList.remove("hidden");
        App.el("authError").textContent = "";
        App.el("authTitle").textContent = m === "setup" ? "FIRST RUN SETUP" : "SIGN IN";
        App.el("authHint").textContent = m === "setup"
            ? "Create a login and password. Stored encrypted in users.json."
            : "Enter your credentials to access the panel.";
        App.el("authBtn").textContent = m === "setup" ? "CREATE" : "SIGN IN";
        App.el("pw2").classList.toggle("hidden", m !== "setup");
        App.el("authUser").value = App.el("authPass").value = App.el("authPass2").value = "";
        App.el("authPass").type = App.el("authPass2").type = "password";
    }

    function togglePw(id, btn) {
        const input = App.el(id);
        const show = input.type === "password";
        input.type = show ? "text" : "password";
        btn.textContent = show ? "🙈" : "👁";
    }

    async function submit() {
        const user = App.el("authUser").value.trim();
        const pass = App.el("authPass").value;
        App.el("authError").textContent = "";

        if (mode === "setup" && pass !== App.el("authPass2").value) {
            App.el("authError").textContent = "Passwords do not match";
            return;
        }

        const res = mode === "setup" ? await App.api.setup(user, pass) : await App.api.login(user, pass);
        if (res.body.err_msg) {
            App.el("authError").textContent = res.body.err_msg;
            return;
        }
        App.setTokens(res.body);
        App.el("authOverlay").classList.add("hidden");
        if (onAuthed) onAuthed();
    }

    function logout() {
        App.clearTokens();
        showAuth("login");
    }

    function initAuth(onAuthedCb) {
        onAuthed = onAuthedCb;
        App.el("authBtn").addEventListener("click", submit);
        App.el("authOverlay").querySelectorAll(".eye").forEach(btn => {
            btn.addEventListener("click", () => {
                const input = btn.previousElementSibling;
                togglePw(input.id, btn);
            });
        });
        document.getElementById("logoutBtn").addEventListener("click", logout);
    }

    window.App = window.App || {};
    Object.assign(window.App, { showAuth, logout, initAuth });
})();
