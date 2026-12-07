/* ================================================================
   XK PROVIDER — точка входа фронтенда.
   ================================================================ */
(function () {
    "use strict";

    App.initParticles();
    App.initAuth(App.boot);
    App.initUI();
    App.initLogs();

    // Версия приложения показывается в шапке всегда, независимо от авторизации.
    async function showVersion() {
        const res = await App.api.version();
        if (!res.body.err_msg && res.body.version) {
            document.getElementById("verBadge").textContent = "v" + res.body.version;
        }
    }
    showVersion();

    App.boot();

    // Периодическое обновление состояния (только когда вошли).
    setInterval(() => { if (App.hasTokens()) App.boot(); }, 15000);
})();
