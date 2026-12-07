/* ================================================================
   Экран входа / первичной настройки.
   ================================================================ */

import { api, setTokens, clearTokens } from "./api.js";
import { el } from "./state.js";

let mode = "login";
let onAuthed = null;

export function showAuth(m) {
    mode = m;
    el("authOverlay").classList.remove("hidden");
    el("authError").textContent = "";
    el("authTitle").textContent = m === "setup" ? "FIRST RUN SETUP" : "SIGN IN";
    el("authHint").textContent = m === "setup"
        ? "Create a login and password. Stored encrypted in users.json."
        : "Enter your credentials to access the panel.";
    el("authBtn").textContent = m === "setup" ? "CREATE" : "SIGN IN";
    el("pw2").classList.toggle("hidden", m !== "setup");
    el("authUser").value = el("authPass").value = el("authPass2").value = "";
    el("authPass").type = el("authPass2").type = "password";
}

function togglePw(id, btn) {
    const input = el(id);
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    btn.textContent = show ? "🙈" : "👁";
}

async function submit() {
    const user = el("authUser").value.trim();
    const pass = el("authPass").value;
    el("authError").textContent = "";

    if (mode === "setup" && pass !== el("authPass2").value) {
        el("authError").textContent = "Passwords do not match";
        return;
    }

    const res = mode === "setup" ? await api.setup(user, pass) : await api.login(user, pass);
    if (res.body.err_msg) {
        el("authError").textContent = res.body.err_msg;
        return;
    }
    setTokens(res.body);
    el("authOverlay").classList.add("hidden");
    if (onAuthed) onAuthed();
}

export function logout() {
    clearTokens();
    showAuth("login");
}

// initAuth подключает обработчики и сохраняет колбэк повторной загрузки.
export function initAuth(onAuthedCb) {
    onAuthed = onAuthedCb;
    el("authBtn").addEventListener("click", submit);
    el("authOverlay").querySelectorAll(".eye").forEach(btn => {
        btn.addEventListener("click", () => {
            const input = btn.previousElementSibling;
            togglePw(input.id, btn);
        });
    });
    document.getElementById("logoutBtn").addEventListener("click", logout);
}
