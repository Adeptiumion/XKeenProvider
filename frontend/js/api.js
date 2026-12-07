/* ================================================================
   API-слой: работа с токенами (JWT) и все обращения к бэкенду.
   ================================================================ */
(function () {
    "use strict";

    const STORE_KEY = "xkprovider.tokens";

    let tokens = load();

    function load() {
        try {
            const raw = localStorage.getItem(STORE_KEY);
            return raw ? JSON.parse(raw) : null;
        } catch {
            return null;
        }
    }

    function save(t) {
        tokens = t;
        try {
            if (t) localStorage.setItem(STORE_KEY, JSON.stringify(t));
            else localStorage.removeItem(STORE_KEY);
        } catch { /* приватный режим — храним только в памяти */ }
    }

    function getTokens() { return tokens; }
    function hasTokens() { return !!tokens && !!tokens.access; }
    function setTokens(t) { save(t); }
    function clearTokens() { save(null); }

    function isAuthPath(path) {
        return path.startsWith("/api/auth/") || path === "/api/version";
    }

    // raw — одиночный HTTP-запрос без авто-обновления токена.
    async function raw(path, data) {
        const headers = {};
        if (tokens && tokens.access) headers["Authorization"] = "Bearer " + tokens.access;
        if (data !== undefined) headers["Content-Type"] = "application/json";

        const resp = await fetch(path, {
            method: data === undefined ? "GET" : "POST",
            headers,
            cache: "no-store",
            body: data === undefined ? undefined : JSON.stringify(data),
        });

        const text = await resp.text();
        let body;
        try { body = JSON.parse(text); } catch { body = { err_msg: text.slice(0, 300) }; }
        if (!resp.ok && !body.err_msg) body.err_msg = "HTTP " + resp.status;
        return { status: resp.status, body };
    }

    // call — запрос с автоматическим refresh при 401.
    async function call(path, data) {
        let res = await raw(path, data);
        if (res.status === 401 && tokens && tokens.refresh && !isAuthPath(path)) {
            const rr = await raw("/api/auth/refresh", { refresh: tokens.refresh });
            if (rr.status === 200 && rr.body && rr.body.access) {
                setTokens(rr.body);
                res = await raw(path, data);
            } else {
                clearTokens();
            }
        }
        return res;
    }

    // Типизированные вызовы эндпоинтов.
    const api = {
        version:      () => call("/api/version"),
        authStatus:   () => call("/api/auth/status"),
        setup:        (u, p) => call("/api/auth/setup", { username: u, password: p }),
        login:        (u, p) => call("/api/auth/login", { username: u, password: p }),
        state:        () => call("/api/state"),
        progress:     () => call("/api/progress"),
        ping:         () => call("/api/ping", {}),
        exitip:       (i) => call("/api/exitip", { index: i }),
        config:       (p) => call("/api/config", { path: p }),
        source:       (v) => call("/api/source", { value: v }),
        refreshNodes: () => call("/api/refresh", {}),
        apply:        (i) => call("/api/apply", { index: i }),
        auto:         (e, i) => call("/api/auto", { enabled: e, interval: i }),
        enable:       () => call("/api/enable", {}),
        disable:      () => call("/api/disable", {}),
        restart:      () => call("/api/restart", {}),
        log:          () => call("/api/log"),
        checks:       () => call("/api/journal/checks"),
        warmups:      () => call("/api/journal/warmups"),
    };

    window.App = window.App || {};
    Object.assign(window.App, { getTokens, hasTokens, setTokens, clearTokens, call, api });
})();
