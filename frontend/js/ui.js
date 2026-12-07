/* ================================================================
   Главный экран: состояние, список узлов, действия.
   ================================================================ */

import { api, hasTokens } from "./api.js";
import { S, el, esc, toast, flagHtml, pingClass, msOf } from "./state.js";
import { showAuth } from "./auth.js";

/* ---------- рендер списка узлов ---------- */
function render() {
    const query = (el("q").value || "").toLowerCase();
    const sortMode = el("sort").value;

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
        const addr = node.exit_ip
            ? `→ <b>${esc(node.exit_ip)}</b><span class="via">${esc(node.host)}:${node.port}</span>`
            : `${esc(node.ip || node.host)}:${node.port}`;
        return `<div class="nrow ${node.key === S.active ? "act" : ""}">
        <span class="rank ${index < 3 ? "b" : ""}">${String(index + 1).padStart(2, "0")}</span>
        <span class="nm">${flagHtml(node.country)}<span>${esc(node.name)}</span></span>
        <span class="addr" title="${esc(node.host)}:${node.port}">${addr}</span>
        <span class="ping ${color}">${dead ? "✗" : (ms == null ? "—" : ms + "ms")}
          <span class="sig">${[1, 2, 3, 4].map(k => `<i class="${k <= signal ? "on" : ""}"></i>`).join("")}</span>
        </span>
        <button class="${node.key === S.active ? "" : "pri"}" data-action="apply" data-index="${index}">${node.key === S.active ? "ACTIVE" : "ON"}</button>
      </div>`;
    }).join("");
}

/* ---------- загрузка состояния ---------- */
export async function boot() {
    const status = await api.authStatus();
    if (status.body && status.body.configured === false) {
        showAuth("setup");
        return;
    }
    if (!hasTokens()) {
        showAuth("login");
        return;
    }

    const res = await api.state();
    if (res.status === 401) {
        showAuth("login");
        return;
    }
    if (res.body.err_msg) {
        toast(res.body.err_msg, true);
        return;
    }

    Object.assign(S, res.body);
    el("source").value = S.source || "";
    el("auto").checked = !!S.auto;
    el("interval").value = S.interval || 300;
    el("dot").className = "dot" + (S.running ? " on" : "");
    el("statusText").textContent = S.running ? "ONLINE" : "OFFLINE";
    el("powerBtn").textContent = S.enabled ? "⏻ Disconnect" : "▶ Connect";
    el("powerBtn").className = S.enabled ? "danger" : "pri";
    el("verBadge").textContent = "v" + (S.version || "");

    const warnEl = el("xrayWarn");
    if (S.xray_warn) {
        warnEl.textContent = "⚠ " + S.xray_warn;
        warnEl.classList.remove("hidden");
    } else {
        warnEl.classList.add("hidden");
    }

    if (!S.config_dir) {
        el("cfgPath").value = "/opt/etc/xray/configs";
        el("pathOverlay").classList.remove("hidden");
    }
    render();
}

/* ---------- действия ---------- */
async function applyNode(index) {
    const node = S.nodes[index];
    if (!node) return;
    toast("Applying: " + node.name);
    const res = await api.apply(index);
    toast(res.body.err_msg || "Applied", !!res.body.err_msg);
    await boot();
}

async function setSource() {
    const value = el("source").value.trim();
    if (!value) return toast("Paste a link", true);
    toast("Loading…");
    const res = await api.source(value);
    toast(res.body.err_msg || "Done", !!res.body.err_msg);
    await boot();
}

async function refresh() {
    const value = el("source").value.trim();
    if (value && value !== S.source) {
        const r = await api.source(value);
        if (r.body.err_msg) { toast(r.body.err_msg, true); return; }
    }
    toast("Refreshing subscription…");
    const r = await api.refreshNodes();
    toast(r.body.err_msg || "Done", !!r.body.err_msg);
    await boot();
}

async function best() {
    const fastest = (S.nodes || []).filter(n => msOf(n) != null).sort((a, b) => msOf(a) - msOf(b))[0];
    if (!fastest) return toast("Run ping first", true);
    applyNode(S.nodes.indexOf(fastest));
}

async function setAuto() {
    const res = await api.auto(el("auto").checked, +el("interval").value || 300);
    if (res.body.err_msg) toast(res.body.err_msg, true);
}

async function togglePower() {
    const res = await (S.enabled ? api.disable() : api.enable());
    toast(res.body.err_msg || (S.enabled ? "Proxy disabled" : "Proxy enabled"), !!res.body.err_msg);
    await boot();
}

async function savePath() {
    const path = el("cfgPath").value.trim();
    const res = await api.config(path);
    if (res.body.err_msg) return toast(res.body.err_msg, true);
    el("pathOverlay").classList.add("hidden");
    toast("Path saved");
    await boot();
}

function openSetup() {
    el("cfgPath").value = S.config_dir || "/opt/etc/xray/configs";
    el("pathOverlay").classList.remove("hidden");
}

/* ---------- инициализация ---------- */
export function initUI() {
    el("q").addEventListener("input", render);
    el("sort").addEventListener("change", render);

    document.getElementById("loadBtn").addEventListener("click", setSource);
    document.getElementById("refreshBtn").addEventListener("click", refresh);
    document.getElementById("bestBtn").addEventListener("click", best);
    document.getElementById("auto").addEventListener("change", setAuto);
    document.getElementById("interval").addEventListener("change", setAuto);
    document.getElementById("powerBtn").addEventListener("click", togglePower);
    document.getElementById("pathBtn").addEventListener("click", openSetup);
    document.getElementById("savePathBtn").addEventListener("click", savePath);

    // Делегирование кликов по строкам узлов.
    el("rows").addEventListener("click", e => {
        const btn = e.target.closest("button[data-action]");
        if (btn && btn.dataset.action === "apply") applyNode(+btn.dataset.index);
    });
}
