/* ================================================================
   Общее состояние и мелкие утилиты UI.
   ================================================================ */

export const S = {
    config_dir: "", source: "", nodes: [], active: "", auto: false,
    interval: 300, enabled: true, running: false, warming: false,
    version: "", xray: "", xray_warn: ""
};

export const el = id => document.getElementById(id);

export function esc(s) {
    return String(s ?? "").replace(/[&<>"]/g, c =>
        ({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;"}[c]));
}

export function toast(text, isError) {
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

// ISO-код страны -> флаг (локально, без внешних CDN).
export function flagHtml(code) {
    if (!code) return '<span class="cc">??</span>';
    return `<img class="fl" src="../img/flags/${code.toLowerCase()}.svg" alt="${code}"
      onerror="this.style.display='none';this.nextElementSibling.style.display='inline-block'">
      <span class="cc" style="display:none">${code}</span>`;
}

export const pingClass = p => p == null ? "" : p < 90 ? "g" : p < 220 ? "y" : "r";
export const msOf = n => n.exit_ms != null ? n.exit_ms : (n.checked ? null : n.ping);

export function fmtTime(iso) {
    if (!iso) return "—";
    const d = new Date(iso);
    return d.toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}
