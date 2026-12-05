/* ================================================================
   XK PROVIDER — логика (восстановлено из Python-версии + частицы,
   локальные флаги, err_msg)
   ================================================================ */
"use strict";

const el = id => document.getElementById(id);
let AUTH_TOKEN = ""; // токен в памяти — логин нужен при каждом открытии

// локальная копия /api/state
let S = {
    config_dir: "", source: "", nodes: [], active: "", auto: false,
    interval: 300, enabled: true, running: false, warming: false,
    xray_version: "", xray_transport: ""
};
let AUTH_MODE = "login";

/* ---------- утилиты ---------- */
const esc = s => String(s ?? "").replace(/[&<>"]/g, c =>
    ({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;"}[c]));

// ISO-код страны -> emoji-флаг (локально, без внешних CDN)
function flagHtml(code) {
    if (!code) return '<span class="cc">??</span>';
    return `<img class="fl" src="../img/flags/${code.toLowerCase()}.svg" alt="${code}"
      onerror="this.style.display='none';this.nextElementSibling.style.display='inline-block'">
      <span class="cc" style="display:none">${code}</span>`;
}

const getAuth = () => AUTH_TOKEN;
function setAuth(user, pass) {
    AUTH_TOKEN = btoa(unescape(encodeURIComponent(user + ":" + pass)));
}

function toast(text, isError) {
    const box = document.createElement("div");
    box.className = "toast" + (isError ? " err" : "");
    box.textContent = text;
    el("toasts").appendChild(box);
    setTimeout(() => {
        box.style.transition = ".3s";
        box.style.opacity = "0";
        setTimeout(() => box.remove(), 300);
    }, 3800);
}

/* ---------- обёртка над fetch ---------- */
async function api(path, data) {
    const headers = {};
    const auth = getAuth();
    if (auth) headers["Authorization"] = "Basic " + auth;
    if (data !== undefined) headers["Content-Type"] = "application/json";
    const response = await fetch(path, {
        method: data === undefined ? "GET" : "POST",
        headers,
        cache: "no-store",
        body: data === undefined ? undefined : JSON.stringify(data),
    });
    if (response.status === 401) { showAuth("login"); throw new Error("unauthorized"); }
    const text = await response.text();
    let result;
    try { result = JSON.parse(text); } catch (e) { result = { err_msg: text.slice(0, 300) }; }
    if (!response.ok && !result.err_msg) result.err_msg = "HTTP " + response.status;
    return result;
}

function togglePw(id, btn) {
    const input = el(id);
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    btn.textContent = show ? "🙈" : "👁";
    btn.title = show ? "Hide password" : "Show password";
}

/* ---------- экран входа / настройки ---------- */
function showAuth(mode) {
    AUTH_MODE = mode;
    el("authOverlay").classList.remove("hidden");
    el("authError").textContent = "";
    el("authTitle").textContent = mode === "setup" ? "FIRST RUN SETUP" : "SIGN IN";
    el("authHint").textContent = mode === "setup"
        ? "Create a login and password. They will be stored in config.json."
        : "Enter your credentials to access the panel.";
    el("authBtn").textContent = mode === "setup" ? "CREATE" : "SIGN IN";
    el("pw2").classList.toggle("hidden", mode !== "setup");
    el("authUser").value = el("authPass").value = el("authPass2").value = "";
    el("authPass").type = el("authPass2").type = "password";
}

async function submitAuth() {
    const user = el("authUser").value.trim();
    const pass = el("authPass").value;
    el("authError").textContent = "";
    if (AUTH_MODE === "setup") {
        if (pass !== el("authPass2").value) { el("authError").textContent = "Passwords do not match"; return; }
        const result = await api("/api/auth/setup", { username: user, password: pass });
        if (result.err_msg) { el("authError").textContent = result.err_msg; return; }
        setAuth(user, pass);
        el("authOverlay").classList.add("hidden");
        await boot();
        return;
    }
    setAuth(user, pass);
    const check = await api("/api/state");
    if (check.err_msg) { AUTH_TOKEN = ""; el("authError").textContent = "Invalid login or password"; return; }
    el("authOverlay").classList.add("hidden");
    await boot();
}

function logout() { AUTH_TOKEN = ""; location.reload(); }

/* ---------- пинг узла ---------- */
const pingClass = p => p == null ? "" : p < 90 ? "g" : p < 220 ? "y" : "r";
const msOf = n => n.exit_ms != null ? n.exit_ms : (n.checked ? null : n.ping);

function render() {
    const query = (el("q").value || "").toLowerCase();
    const sortMode = el("sort").value;

    // Во время обновления/прогрева скрываем список — не мешаем активному
    // соединению и не показываем промежуточное состояние серверов.
    const listp = el("listPanel");
    const overlay = el("warmingOverlay");
    if (S.warming) {
        listp.classList.add("busy");
        overlay.classList.remove("hidden");
        return;
    }
    listp.classList.remove("busy");
    overlay.classList.add("hidden");

    let items = (S.nodes || []).map((node, index) => ({ node, index }));
    if (query) items = items.filter(x =>
        x.node.name.toLowerCase().includes(query) ||
        x.node.host.includes(query) ||
        (x.node.ip || "").includes(query) ||
        (x.node.exit_ip || "").includes(query) ||
        (x.node.country || "").toLowerCase().includes(query));
    items.sort((a, b) => sortMode === "name"
        ? a.node.name.localeCompare(b.node.name)
        : ((msOf(a.node) ?? 1e9) - (msOf(b.node) ?? 1e9)));

    el("stCount").textContent = (S.nodes || []).length;
    el("stDir").textContent = S.config_dir || "not set";
    const alive = (S.nodes || []).filter(n => msOf(n) != null).sort((a, b) => msOf(a) - msOf(b));
    el("stBest").textContent = alive.length ? msOf(alive[0]) + " ms" : "—";

    const box = el("rows");
    if (!items.length) {
        box.innerHTML = '<div class="empty">' + (S.nodes.length ? "NOTHING FOUND" : "NO NODES — LOAD A SOURCE") + "</div>";
        return;
    }

    box.innerHTML = items.map(({ node, index }) => {
        const ms = msOf(node);
        const dead = node.checked && !node.exit_ip;
        const color = dead ? "r" : pingClass(ms);
        const signal = (dead || ms == null) ? 0 : ms < 80 ? 4 : ms < 160 ? 3 : ms < 300 ? 2 : 1;
        const warn = node.problem ? ` <span class="warn" title="${esc(node.problem)}">⚠</span>` : "";
        const addr = node.exit_ip
            ? `→ <b>${esc(node.exit_ip)}</b><span class="via">${esc(node.host)}:${node.port}</span>`
            : `${esc(node.ip || node.host)}:${node.port}`;
        return `<div class="nrow ${node.key === S.active ? "act" : ""}">
        <span class="rank ${index < 3 ? "b" : ""}">${String(index + 1).padStart(2, "0")}</span>
        <span class="nm">${flagHtml(node.country)}<span>${esc(node.name)}</span>${warn}</span>
        <span class="addr" title="${esc(node.host)}:${node.port}">${addr}</span>
        <span class="ping ${color}">${dead ? "✗" : (ms == null ? "—" : ms + "ms")}
          <span class="sig">${[1, 2, 3, 4].map(k => `<i class="${k <= signal ? "on" : ""}"></i>`).join("")}</span>
        </span>
        <button class="${node.key === S.active ? "" : "pri"}" onclick="applyNode(${index})">${node.key === S.active ? "ACTIVE" : "ON"}</button>
      </div>`;
    }).join("");
}

/* ---------- загрузка состояния ---------- */
async function boot() {
    try {
        const status = await api("/api/auth/status");
        if (!status.configured) { showAuth("setup"); return; }
        if (!getAuth()) { showAuth("login"); return; }
        const state = await api("/api/state");
        if (state.err_msg) { toast(state.err_msg, true); return; }
        S = state;
        el("source").value = S.source || "";
        el("auto").checked = !!S.auto;
        el("interval").value = S.interval || 300;
        el("dot").className = "dot" + (S.running ? " on" : "");
        el("statusText").textContent = S.running ? "ONLINE" : "OFFLINE";
        el("powerBtn").textContent = S.enabled ? "⏻ Disconnect" : "▶ Connect";
        el("powerBtn").className = S.enabled ? "danger" : "pri";
        if (!S.config_dir) { el("cfgPath").value = "/opt/etc/xray/configs"; el("pathOverlay").classList.remove("hidden"); }
        render();
    } catch (e) { /* 401 уже обработан */ }
}

/* ---------- действия ---------- */
function openSetup() {
    el("cfgPath").value = S.config_dir || "/opt/etc/xray/configs";
    el("pathOverlay").classList.remove("hidden");
}

async function savePath() {
    const path = el("cfgPath").value.trim();
    const result = await api("/api/config", { path });
    if (result.err_msg) return toast(result.err_msg, true);
    el("pathOverlay").classList.add("hidden");
    toast("Path saved");
    await boot();
}

async function setSource() {
    const value = el("source").value.trim();
    if (!value) return toast("Paste a link", true);
    toast("Loading…");
    const result = await api("/api/source", { value });
    const suffix = result.incompatible ? ` (${result.incompatible} incompatible)` : "";
    toast(result.err_msg || ("Done, nodes: " + result.count + suffix), !!result.err_msg);
    await boot();
}

async function refresh() {
    const value = el("source").value.trim();
    if (value && value !== S.source) {
        const r = await api("/api/source", { value });
        if (r.err_msg) { toast(r.err_msg, true); return; }
    }
    toast("Refreshing subscription…");
    const r = await api("/api/refresh", {});
    toast(r.err_msg || "Done", !!r.err_msg);
    await boot();
}

async function applyNode(index) {
    const node = S.nodes[index];
    if (!node) return;
    toast("Applying: " + node.name);
    const result = await api("/api/apply", { index });
    toast(result.err_msg || "Applied", !!result.err_msg);
    await boot();
}

async function best() {
    const fastest = (S.nodes || []).filter(n => msOf(n) != null).sort((a, b) => msOf(a) - msOf(b))[0];
    if (!fastest) return toast("Run ping first", true);
    applyNode(S.nodes.indexOf(fastest));
}

async function setAuto() {
    const result = await api("/api/auto", { enabled: el("auto").checked, interval: +el("interval").value || 300 });
    if (result.err_msg) toast(result.err_msg, true);
}

async function togglePower() {
    const result = await api(S.enabled ? "/api/disable" : "/api/enable", {});
    toast(result.err_msg || (S.enabled ? "Proxy disabled" : "Proxy enabled"), !!result.err_msg);
    await boot();
}

/* ---------- лог ---------- */
function ansiToHtml(text) {
    const escaped = String(text ?? "").replace(/[&<>"]/g, c =>
        ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
    const fg = {
        30: "#000", 31: "#ff6b6b", 32: "#69db7c", 33: "#ffd43b", 34: "#4dabf7",
        35: "#b197fc", 36: "#3bc9db", 37: "#e9ecef",
        90: "#868e96", 91: "#ff8787", 92: "#8ce99a", 93: "#ffe066",
        94: "#74c0fc", 95: "#d0bfff", 96: "#66d9e8", 97: "#f8f9fa",
    };
    let out = "";
    let last = 0;
    const re = /\x1b\[([0-9;]*)m/g;
    let m;
    while ((m = re.exec(escaped)) !== null) {
        out += escaped.slice(last, m.index);
        for (const code of m[1].split(";")) {
            if (!code) continue;
            const n = parseInt(code, 10);
            if (n === 0 || n === 22 || n === 39) out += "</span>";
            else if (n === 1) out += '<span style="font-weight:700">';
            else if (n === 2) out += '<span style="opacity:.55">';
            else if (fg[n]) out += `<span style="color:${fg[n]}">`;
        }
        last = m.index + m[0].length;
    }
    out += escaped.slice(last);
    return out;
}

let logTimer = null;
async function logs() {
    const panel = el("logPanel");
    panel.classList.toggle("hidden");
    if (panel.classList.contains("hidden")) {
        if (logTimer) { clearInterval(logTimer); logTimer = null; }
        return;
    }
    async function fetchLogs() {
        const data = await api("/api/log");
        if (!data.err_msg) {
            const view = el("logView");
            view.innerHTML = ansiToHtml(data.log);
            view.scrollTop = view.scrollHeight;
        }
    }
    fetchLogs();
    logTimer = setInterval(fetchLogs, 3000);
}

/* ---------- частицы ---------- */
function initParticles() {
    const canvas = el("particles");
    const ctx = canvas.getContext("2d");
    let w, h, pts = [];
    function resize() {
        w = canvas.width = window.innerWidth;
        h = canvas.height = window.innerHeight;
        const n = Math.min(120, Math.max(40, Math.floor(w * h / 16000)));
        pts = Array.from({ length: n }, () => ({
            x: Math.random() * w, y: Math.random() * h,
            vx: (Math.random() - .5) * .5, vy: (Math.random() - .5) * .5,
            r: Math.random() * 1.5 + .4,
        }));
    }
    resize();
    window.addEventListener("resize", resize);
    function frame() {
        ctx.clearRect(0, 0, w, h);
        for (const p of pts) {
            p.x += p.vx; p.y += p.vy;
            if (p.x < 0 || p.x > w) p.vx *= -1;
            if (p.y < 0 || p.y > h) p.vy *= -1;
            ctx.beginPath();
            ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
            ctx.fillStyle = "rgba(0,255,163,.7)";
            ctx.fill();
        }
        requestAnimationFrame(frame);
    }
    frame();
}

/* старт */
boot();
setInterval(() => { if (getAuth()) boot(); }, 15000);
initParticles();
