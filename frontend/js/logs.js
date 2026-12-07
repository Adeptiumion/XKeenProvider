/* ================================================================
   Лог приложения и журналы (проверок, прогревов).
   ================================================================ */
(function () {
    "use strict";

    let logTimer = null;
    let checksTimer = null;
    let warmupsTimer = null;

    /* ---------- ANSI → HTML ---------- */
    function ansiToHtml(text) {
        const escaped = App.esc(text);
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
        return out + escaped.slice(last);
    }

    /* ---------- лог ---------- */
    async function fetchLogs() {
        const res = await App.api.log();
        if (!res.body.err_msg) {
            const view = App.el("logView");
            view.innerHTML = ansiToHtml(res.body.log);
            view.scrollTop = view.scrollHeight;
        }
    }

    function toggleLogs() {
        const panel = App.el("logPanel");
        panel.classList.toggle("hidden");
        if (panel.classList.contains("hidden")) {
            if (logTimer) { clearInterval(logTimer); logTimer = null; }
            return;
        }
        fetchLogs();
        logTimer = setInterval(fetchLogs, 3000);
    }

    /* ---------- журнал проверок ---------- */
    function renderChecks(checks) {
        if (!checks || !checks.length) return '<div class="empty">NO CHECKS YET</div>';
        return checks.map(c => {
            const badge = c.kind === "switch"
                ? '<span class="jbadge s">SWITCH</span>'
                : `<span class="jbadge ${c.alive ? "ok" : "bad"}">${c.alive ? "ALIVE" : "DEAD"}</span>`;
            const ping = c.ping != null ? c.ping + "ms" : "—";
            let body = "";
            if (c.kind === "switch" && c.candidates && c.candidates.length) {
                body = `<div class="jcands">${c.candidates.map(cn =>
                    `<div class="jcand"><span>${App.esc(cn.name)}</span>
                     <span class="mut">${App.esc(cn.host)}${cn.ip ? " → " + App.esc(cn.ip) : ""}</span>
                     <span>ping ${cn.ping ?? "—"}ms</span></div>`).join("")}</div>`;
                body += `<div class="jchosen">chosen → <b>${App.esc(c.chosen || "—")}</b></div>`;
            }
            if (c.error) body += `<div class="jerr">${App.esc(c.error)}</div>`;
            return `<div class="jentry">
                <div class="jhead"><span class="jtime">${App.fmtTime(c.time)}</span>${badge}
                    <span class="jnode">${App.esc(c.node || "")}</span>
                    <span class="mut">${App.esc(c.host || "")}</span>
                    <span class="jping">${ping}</span></div>
                ${body}
            </div>`;
        }).join("");
    }

    async function fetchChecks() {
        const res = await App.api.checks();
        if (!res.body.err_msg) App.el("checksView").innerHTML = renderChecks(res.body.checks);
    }

    function toggleChecks() {
        const panel = App.el("checksPanel");
        panel.classList.toggle("hidden");
        if (panel.classList.contains("hidden")) {
            if (checksTimer) { clearInterval(checksTimer); checksTimer = null; }
            return;
        }
        fetchChecks();
        checksTimer = setInterval(fetchChecks, 5000);
    }

    /* ---------- журнал прогревов ---------- */
    function renderWarmups(warmups) {
        if (!warmups || !warmups.length) return '<div class="empty">NO WARM-UPS YET</div>';
        return warmups.map(w => {
            const rows = (w.results || []).map(r =>
                `<div class="jrow"><span class="jbadge ${r.ok ? "ok" : "bad"}">${r.ok ? "OK" : "FAIL"}</span>
                 <span class="jnode">${App.esc(r.node)}</span>
                 <span class="jping">${r.ping != null ? r.ping + "ms" : "—"}</span>
                 ${r.error ? `<span class="jerr">${App.esc(r.error)}</span>` : ""}</div>`).join("");
            return `<div class="jentry">
                <div class="jhead"><span class="jtime">${App.fmtTime(w.time)}</span>
                    <span class="jbadge s">WARM-UP</span>
                    <span class="jnode">${w.alive}/${w.total} alive</span></div>
                ${rows}
            </div>`;
        }).join("");
    }

    async function fetchWarmups() {
        const res = await App.api.warmups();
        if (!res.body.err_msg) App.el("warmupsView").innerHTML = renderWarmups(res.body.warmups);
    }

    function toggleWarmups() {
        const panel = App.el("warmupsPanel");
        panel.classList.toggle("hidden");
        if (panel.classList.contains("hidden")) {
            if (warmupsTimer) { clearInterval(warmupsTimer); warmupsTimer = null; }
            return;
        }
        fetchWarmups();
        warmupsTimer = setInterval(fetchWarmups, 5000);
    }

    /* ---------- инициализация ---------- */
    function initLogs() {
        document.getElementById("logsBtn").addEventListener("click", toggleLogs);
        document.getElementById("checksBtn").addEventListener("click", toggleChecks);
        document.getElementById("warmupsBtn").addEventListener("click", toggleWarmups);
    }

    window.App = window.App || {};
    Object.assign(window.App, { initLogs });
})();
