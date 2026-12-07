/* ================================================================
   XK PROVIDER — точка входа фронтенда.
   ================================================================ */

import { api, hasTokens } from "./api.js";
import { initParticles } from "./particles.js";
import { initAuth } from "./auth.js";
import { initUI, boot } from "./ui.js";
import { initLogs } from "./logs.js";

initParticles();
initAuth(boot);
initUI();
initLogs();

// Версия приложения показывается в шапке всегда, независимо от авторизации.
async function showVersion() {
    const res = await api.version();
    if (!res.body.err_msg && res.body.version) {
        document.getElementById("verBadge").textContent = "v" + res.body.version;
    }
}
showVersion();

boot();

// Периодическое обновление состояния (только когда вошли).
setInterval(() => { if (hasTokens()) boot(); }, 15000);
