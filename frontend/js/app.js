/* ================================================================
   XK PROVIDER — точка входа фронтенда.
   ================================================================ */

import { hasTokens } from "./api.js";
import { initParticles } from "./particles.js";
import { initAuth } from "./auth.js";
import { initUI, boot } from "./ui.js";
import { initLogs } from "./logs.js";

initParticles();
initAuth(boot);
initUI();
initLogs();

boot();

// Периодическое обновление состояния (только когда вошли).
setInterval(() => { if (hasTokens()) boot(); }, 15000);
