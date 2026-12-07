/* ================================================================
   Фоновые частицы (canvas).
   ================================================================ */
(function () {
    "use strict";

    function initParticles() {
        const canvas = document.getElementById("particles");
        if (!canvas) return;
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

    window.App = window.App || {};
    Object.assign(window.App, { initParticles });
})();
