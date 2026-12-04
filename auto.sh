#!/bin/sh
# =============================================================================
# XK Provider — установка и управление сервисом.
#
# Команды:
#   sh auto.sh            # запустить, если не запущен
#   sh auto.sh restart    # перезапустить
#   sh auto.sh stop       # остановить
#   sh auto.sh status     # состояние
#
# Идемпотентность:
#   * python и модули проверяются импортом — opkg вызывается только при нехватке;
#   * старые файлы удаляются только если реально найдены;
#   * уже запущенный backend повторно не стартует.
# =============================================================================

BASE=/opt/etc/xkeen-provider      # каталог приложения
LOG=/opt/var/log/xkprovider.log   # лог backend
PID=/opt/var/run/xkprovider.pid   # PID-файл
PORT=8090                         # совпадает с PORT в backend.py

mkdir -p /opt/var/log /opt/var/run

# --- поиск python3: сначала стандартный путь Entware, затем PATH ------------
PYTHON=""
if [ -x /opt/bin/python3 ]; then
    PYTHON=/opt/bin/python3
else
    PYTHON=$(command -v python3 2>/dev/null)
fi

# --- проверка зависимостей: найден python и импортируются модули -------------
deps_ok() {
    [ -n "$PYTHON" ] && [ -x "$PYTHON" ] || return 1
    "$PYTHON" -c "import ssl, urllib.request, http.server" >/dev/null 2>&1
}

# --- установка зависимостей только при необходимости ------------------------
ensure_deps() {
    if deps_ok; then
        VERSION=$("$PYTHON" -c "import sys;print(sys.version.split()[0])" 2>/dev/null)
        echo "Python ${VERSION} + ssl/urllib/http.server already present — skip install"
        return 0
    fi
    echo "Python modules missing — installing"
    opkg update >/dev/null 2>&1
    opkg install python3 python3-openssl python3-urllib >/dev/null 2>&1

    # после установки путь мог измениться — перепроверяем
    if [ -x /opt/bin/python3 ]; then
        PYTHON=/opt/bin/python3
    else
        PYTHON=$(command -v python3 2>/dev/null)
    fi

    deps_ok || {
        echo "ERROR: Python modules still unavailable"
        echo "Try: opkg install python3 python3-openssl python3-urllib"
        exit 1
    }
    echo "Dependencies installed"
}

# --- жив ли сервис ------------------------------------------------------------
is_running() { [ -f "$PID" ] && kill -0 "$(cat "$PID")" 2>/dev/null; }

# --- печать адреса панели ------------------------------------------------------
print_url() {
    IP=$(ip -4 addr 2>/dev/null | sed -n 's/.*inet \([0-9.]*\)\/.*/\1/p' \
         | grep -v '^127\.' | head -1)
    echo " XK Provider: http://${IP:-<router-ip>}:$PORT"
}

# --- остались ли следы старых версий ------------------------------------------
legacy_exists() {
    [ -e /opt/sbin/xkeen_web ] || [ -e /opt/etc/init.d/S99xkeenweb ] || \
    [ -e /opt/etc/xkeen/xkeen_web.py ] || [ -e /opt/etc/xkeen/ui.html ] || \
    [ -e /opt/etc/xkeen/autonode.py ] || [ -d /opt/etc/xkeen/nodes ]
}

# --- удаление старых версий (только если найдено) -----------------------------
clean_legacy() {
    legacy_exists || return 0
    echo "Legacy files found — removing"
    for p in $(ps | awk '/[x]keen_web|[b]ackend\.py|[a]utonode\.py/ {print $1}'); do
        kill "$p" 2>/dev/null
    done
    rm -f /opt/sbin/xkeen_web /opt/etc/init.d/S99xkeenweb
    rm -f /opt/etc/xkeen/xkeen_web.py /opt/etc/xkeen/ui.html /opt/etc/xkeen/autonode.py \
          /opt/etc/xkeen/make_nodes.sh /opt/etc/xkeen/nodes.tar.gz \
          /opt/etc/xkeen/web.json /opt/etc/xkeen/sub_url.txt
    rm -rf /opt/etc/xkeen/nodes
    [ -f /opt/etc/crontab ] && sed -i '/autonode\.py/d' /opt/etc/crontab
}

# --- запуск --------------------------------------------------------------------
start_service() {
    if is_running; then
        echo "Backend already running (PID $(cat "$PID"))"
        print_url
        return 0
    fi

    [ -f "$BASE/backend.py" ] || { echo "ERROR: missing $BASE/backend.py"; exit 1; }
    [ -f "$BASE/frontend.html" ] || echo "WARNING: missing $BASE/frontend.html"

    rm -f "$PID"
    chmod +x "$BASE/backend.py"
    # -u: без буферизации, лог пишется сразу
    nohup "$PYTHON" -u "$BASE/backend.py" >>"$LOG" 2>&1 &
    echo $! > "$PID"

    # ждём до 10 секунд ответа API
    i=0
    while [ $i -lt 10 ]; do
        sleep 1
        if curl -fs "http://127.0.0.1:$PORT/api/auth/status" >/dev/null 2>&1; then
            echo "Started in ${i}s"
            tail -n 3 "$LOG" 2>/dev/null
            print_url
            return 0
        fi
        i=$((i + 1))
    done
    echo "ERROR: service did not respond in 10s"
    tail -n 20 "$LOG" 2>/dev/null
    exit 1
}

# --- остановка ------------------------------------------------------------------
stop_service() {
    if is_running; then
        kill "$(cat "$PID")" 2>/dev/null
        echo "Stopped"
    else
        echo "Not running"
    fi
    rm -f "$PID"
}

# --- init-скрипт автозапуска (создаём, только если нет) -------------------------
ensure_init() {
    [ -f /opt/etc/init.d/S99xkprovider ] && return 0
    cat > /opt/etc/init.d/S99xkprovider <<'INIT'
#!/bin/sh
PID=/opt/var/run/xkprovider.pid
case "$1" in
  start)
    nohup /opt/bin/python3 -u /opt/etc/xkeen-provider/backend.py >>/opt/var/log/xkprovider.log 2>&1 &
    echo $! > "$PID"
    ;;
  stop)
    [ -f "$PID" ] && kill "$(cat "$PID")" 2>/dev/null
    rm -f "$PID"
    ;;
  restart)
    "$0" stop
    sleep 1
    "$0" start
    ;;
  *)
    echo "usage: $0 {start|stop|restart}"
    ;;
esac
INIT
    chmod +x /opt/etc/init.d/S99xkprovider
}

# --- диспетчер ------------------------------------------------------------------
case "${1:-start}" in
    start)   ensure_deps; clean_legacy; ensure_init; start_service ;;
    restart) ensure_deps; stop_service; start_service ;;
    stop)    stop_service ;;
    status)  if is_running; then echo "Running, PID $(cat "$PID")"; print_url; else echo "Stopped"; fi ;;
    *)       echo "usage: $0 {start|stop|restart|status}"; exit 1 ;;
esac
