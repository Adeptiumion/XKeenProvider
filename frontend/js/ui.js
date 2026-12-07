/* ================================================================
   Главный экран: состояние, список узлов, действия.
   ================================================================ */
(function () {
    "use strict";

    function render() {
        const query = (App.el("q").value || "").toLowerCase();
        const sortMode = App.el("sort").value;

        const listp = App.el("listPanel");
        const overlay = App.el("warmingOverlay");
        if (App.S.warming) {
            listp.classList.add("busy");
            overlay.classList.remove("hidden");
            return;
        }
        listp.classList.remove("busy");
        overlay.classList.add("hidden");

        let items = (App.S.nodes || []).map((node, index) => ({ node, index }));
        if (App.S.collapsed) items = items.filter(x => x.node.key === App.S.active);
        if (query) items = items.filter(x =>
            x.node.name.toLowerCase().includes(query) ||
            x.node.host.includes(query) ||
            (x.node.exit_ip || "").includes(query) ||
            (x.node.country || "").toLowerCase().includes(query));
        items.sort((a, b) => sortMode === "name"
            ? a.node.name.localeCompare(b.node.name)
            : ((App.msOf(a.node) ?? 1e9) - (App.msOf(b.node) ?? 1e9)));

        App.el("stCount").textContent = (App.S.nodes || []).length;
        App.el("stDir").textContent = App.S.config_dir || "not set";
        const alive = (App.S.nodes || []).filter(n => App.msOf(n) != null).sort((a, b) => App.msOf(a) - App.msOf(b));
        App.el("stBest").textContent = alive.length ? App.msOf(alive[0]) + " ms" : "—";

        const box = App.el("rows");
        if (!items.length) {
            box.innerHTML = '<div class="empty">' + (App.S.nodes.length ? "NOTHING FOUND" : "NO NODES — LOAD A SOURCE") + "</div>";
            return;
        }

        box.innerHTML = items.map(({ node, index }) => {
            const ms = App.msOf(node);
            const dead = node.checked && node.ping == null;
            const color = dead ? "r" : App.pingClass(ms);
            const signal = (dead || ms == null) ? 0 : ms < 80 ? 4 : ms < 160 ? 3 : ms < 300 ? 2 : 1;
            const addr = node.exit_ip
                ? `→ <b>${App.esc(node.exit_ip)}</b><span class="via">${App.esc(node.host)}:${node.port}</span>`
                : `${App.esc(node.host)}:${node.port}`;
            return `<div class="nrow ${node.key === App.S.active ? "act" : ""}">
            <span class="rank ${index < 3 ? "b" : ""}">${String(index + 1).padStart(2, "0")}</span>
            <span class="nm">${App.flagHtml(node.country)}<span>${App.esc(node.name)}</span></span>
            <span class="addr" title="${App.esc(node.host)}:${node.port}">${addr}</span>
            <span class="ping ${color}">${dead ? "✗" : (ms == null ? "—" : ms + "ms")}
              <span class="sig">${[1, 2, 3, 4].map(k => `<i class="${k <= signal ? "on" : ""}"></i>`).join("")}</span>
            </span>
            <button class="${node.key === App.S.active ? "" : "pri"}" data-action="apply" data-index="${index}">${node.key === App.S.active ? "ACTIVE" : "ON"}</button>
          </div>`;
        }).join("");
    }

    /* ---------- загрузка состояния ---------- */
    async function boot() {
        const status = await App.api.authStatus();
        if (status.body && status.body.configured === false) {
            App.showAuth("setup");
            return;
        }
        if (!App.hasTokens()) {
            App.showAuth("login");
            return;
        }

        const res = await App.api.state();
        if (res.status === 401) {
            App.showAuth("login");
            return;
        }
        if (res.body.err_msg) {
            App.toast(res.body.err_msg, true);
            return;
        }

        Object.assign(App.S, res.body);
        App.el("source").value = App.S.source || "";
        App.el("auto").checked = !!App.S.auto;
        App.el("interval").value = App.S.interval || 300;
        App.el("dot").className = "dot" + (App.S.running ? " on" : "");
        App.el("statusText").textContent = App.S.running ? "ONLINE" : "OFFLINE";
        App.el("powerBtn").textContent = App.S.enabled ? "⏻ Disconnect" : "▶ Connect";
        App.el("powerBtn").className = App.S.enabled ? "danger" : "pri";
        App.el("verBadge").textContent = "v" + (App.S.version || "");

        const warnEl = App.el("xrayWarn");
        if (App.S.xray_warn) {
            warnEl.textContent = "⚠ " + App.S.xray_warn;
            warnEl.classList.remove("hidden");
        } else {
            warnEl.classList.add("hidden");
        }

        if (!App.S.config_dir) {
            App.el("cfgPath").value = "/opt/etc/xray/configs";
            App.el("pathOverlay").classList.remove("hidden");
        }
        render();
    }

    /* ---------- прогресс ---------- */
    function showProgress() {
        document.getElementById("progressWrap").classList.remove("hidden");
        setProgressUI(0, "");
    }
    function hideProgress() {
        document.getElementById("progressWrap").classList.add("hidden");
    }
    function setProgressUI(p, stage) {
        document.getElementById("progressFill").style.width = p + "%";
        document.getElementById("progressPct").textContent = p + "%";
        document.getElementById("progressStage").textContent = stage || "";
    }
    async function runWithProgress(action) {
        showProgress();
        const poller = setInterval(async () => {
            const pr = await App.api.progress();
            if (!pr.body.err_msg) setProgressUI(pr.body.progress || 0, pr.body.stage || "");
        }, 250);
        try {
            return await action();
        } finally {
            clearInterval(poller);
            const pr = await App.api.progress();
            if (!pr.body.err_msg) setProgressUI(pr.body.progress || 0, pr.body.stage || "");
            setTimeout(hideProgress, 500);
        }
    }

    /* ---------- действия ---------- */
    async function applyNode(index) {
        const node = App.S.nodes[index];
        if (!node) return;
        App.toast("Applying: " + node.name);
        const res = await App.api.apply(index);
        App.toast(res.body.err_msg || "Applied", !!res.body.err_msg);
        await boot();
    }

    async function setSource() {
        const value = App.el("source").value.trim();
        if (!value) return App.toast("Paste a link", true);
        const btn = document.getElementById("loadBtn");
        btn.classList.add("loading");
        btn.disabled = true;
        try {
            const res = await runWithProgress(() => App.api.source(value));
            App.toast(res.body.err_msg || "Done", !!res.body.err_msg);
            await boot();
        } finally {
            btn.classList.remove("loading");
            btn.disabled = false;
        }
    }

    async function refresh() {
        const res = await runWithProgress(() => App.api.refreshNodes());
        App.toast(res.body.err_msg || "Done", !!res.body.err_msg);
        await boot();
    }

    async function best() {
        const fastest = (App.S.nodes || []).filter(n => App.msOf(n) != null).sort((a, b) => App.msOf(a) - App.msOf(b))[0];
        if (!fastest) return App.toast("Run ping first", true);
        applyNode(App.S.nodes.indexOf(fastest));
    }

    async function setAuto() {
        const res = await App.api.auto(App.el("auto").checked, +App.el("interval").value || 300);
        if (res.body.err_msg) App.toast(res.body.err_msg, true);
    }

    async function togglePower() {
        const res = await (App.S.enabled ? App.api.disable() : App.api.enable());
        App.toast(res.body.err_msg || (App.S.enabled ? "Proxy disabled" : "Proxy enabled"), !!res.body.err_msg);
        await boot();
    }

    async function savePath() {
        const path = App.el("cfgPath").value.trim();
        const res = await App.api.config(path);
        if (res.body.err_msg) return App.toast(res.body.err_msg, true);
        App.el("pathOverlay").classList.add("hidden");
        App.toast("Path saved");
        await boot();
    }

    function openSetup() {
        App.el("cfgPath").value = App.S.config_dir || "/opt/etc/xray/configs";
        App.el("pathOverlay").classList.remove("hidden");
    }

    /* ---------- инициализация ---------- */
    function initUI() {
        App.el("q").addEventListener("input", render);
        App.el("sort").addEventListener("change", render);

        document.getElementById("loadBtn").addEventListener("click", setSource);
        document.getElementById("refreshBtn").addEventListener("click", refresh);
        document.getElementById("bestBtn").addEventListener("click", best);
        document.getElementById("auto").addEventListener("change", setAuto);
        document.getElementById("interval").addEventListener("change", setAuto);
        document.getElementById("powerBtn").addEventListener("click", togglePower);
        document.getElementById("pathBtn").addEventListener("click", openSetup);
        document.getElementById("savePathBtn").addEventListener("click", savePath);
        document.getElementById("sourceEye").addEventListener("click", () => {
            const input = App.el("source");
            const btn = document.getElementById("sourceEye");
            const blurred = input.classList.toggle("blur");
            btn.textContent = blurred ? "👁" : "🙈";
        });
        document.getElementById("collapseBtn").addEventListener("click", () => {
            App.S.collapsed = !App.S.collapsed;
            document.getElementById("collapseBtn").textContent = App.S.collapsed ? "Expand" : "Collapse";
            render();
        });

        // Делегирование кликов по строкам узлов.
        App.el("rows").addEventListener("click", e => {
            const btn = e.target.closest("button[data-action]");
            if (btn && btn.dataset.action === "apply") applyNode(+btn.dataset.index);
        });
    }

    window.App = window.App || {};
    Object.assign(window.App, { boot, initUI });
})();
