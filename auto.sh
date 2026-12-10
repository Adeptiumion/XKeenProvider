#!/bin/sh
# =============================================================================
# XK Provider (Go) — установка и управление сервисом.
#
# Команды:
#   sh auto.sh            # запустить, если не запущен
#   sh auto.sh restart    # перезапустить
#   sh auto.sh stop       # остановить
#   sh auto.sh status     # состояние
#
# Каталог приложения: /opt/etc/xkeen-provider (xkprovider + frontend/).
# config.json и subscription.json создаются автоматически при первом запуске.
# =============================================================================

BASE=/opt/etc/xkeen-provider      # каталог приложения
LOG=/opt/var/log/xkprovider.log   # лог backend
PID=/opt/var/run/xkprovider.pid   # PID-файл
PORT=8090                         # порт веб-интерфейса

# Бинарник с версией в имени (xkprovider-<версия>).
BIN=$(ls -1t "$BASE"/xkprovider-* 2>/dev/null | head -1)

mkdir -p /opt/var/log /opt/var/run

# --- жив ли сервис ------------------------------------------------------------
is_running() { [ -f "$PID" ] && kill -0 "$(cat "$PID")" 2>/dev/null; }

# --- печать адреса панели ------------------------------------------------------
# Приоритет: $XKPROVIDER_IP -> LAN-мост (br0/br-lan/eth0) -> любой приватный IPv4.
# Первый не-loopback брать нельзя: туннели/veth/остатки статики дают мусорный адрес.
print_url() {
    IP=${XKPROVIDER_IP:-}
    if [ -z "$IP" ]; then
        for IF in br0 br-lan eth0; do
            IP=$(ip -4 addr show dev "$IF" 2>/dev/null \
                 | sed -n 's/.*inet \([0-9.]*\)\/.*/\1/p' | head -1)
            [ -n "$IP" ] && break
        done
    fi
    if [ -z "$IP" ]; then
        IP=$(ip -4 addr 2>/dev/null | sed -n 's/.*inet \([0-9.]*\)\/.*/\1/p' \
             | grep -E '^(10\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.)' | head -1)
    fi
    echo " XK Provider: http://${IP:-<router-ip>}:$PORT"
}

# --- запуск --------------------------------------------------------------------
start_service() {
    if is_running; then
        echo "Backend already running (PID $(cat "$PID"))"
        print_url
        return 0
    fi

    [ -n "$BIN" ] || { echo "ERROR: missing $BASE/xkprovider-* (binary)"; exit 1; }
    [ -d "$BASE/frontend" ] || echo "WARNING: missing $BASE/frontend"

    rm -f "$PID"
    chmod +x "$BIN"
    nohup env XKPROVIDER_HOME="$BASE" XKPROVIDER_LOG="$LOG" "$BIN" >/dev/null 2>&1 &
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

# --- init-скрипт автозапуска ----------------------------------------------------
ensure_init() {
    [ -f /opt/etc/init.d/S99xkprovider ] && return 0
    cat > /opt/etc/init.d/S99xkprovider <<'INIT'
#!/bin/sh
PID=/opt/var/run/xkprovider.pid
BIN=$(ls -1t /opt/etc/xkeen-provider/xkprovider-* 2>/dev/null | head -1)
case "$1" in
  start)
    [ -n "$BIN" ] && nohup env XKPROVIDER_HOME=/opt/etc/xkeen-provider XKPROVIDER_LOG=/opt/var/log/xkprovider.log "$BIN" >/dev/null 2>&1 &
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
    start)   ensure_init; start_service ;;
    restart) stop_service; start_service ;;
    stop)    stop_service ;;
    status)  if is_running; then echo "Running, PID $(cat "$PID")"; print_url; else echo "Stopped"; fi ;;
    *)       echo "usage: $0 {start|stop|restart|status}"; exit 1 ;;
esac
