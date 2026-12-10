#!/bin/sh
# =============================================================================
# XK Provider — сборка бинарника под роутер + сборка дистрибутива dist/.
#
#   sh build.sh              # архитектура определяется автоматически (uname -m)
#   sh build.sh mipsle       # явно: mipsle | mips | arm | arm64
#
# Результат (каталог dist/):
#   xkprovider-2.26.6.27   — бинарник бекенда
#   frontend/              — веб-интерфейс
#   auto.sh                — установка/запуск на роутере
# =============================================================================
set -e

ROOT="$(cd "$(dirname "$0")" && pwd)"
DIST="$ROOT/dist"

# Версия приложения (держи в синхроне с configs.DefaultAppVersion).
VERSION="2.26.6.27"
BIN="xkprovider-${VERSION}"

# --- архитектура: явный аргумент > uname -m > mipsle -------------------------
ARCH="${1:-}"
if [ -z "$ARCH" ]; then
    case "$(uname -m)" in
        mips|mipsel)   ARCH=mipsle ;;
        armv7l|armv7)  ARCH=arm ;;
        aarch64|arm64) ARCH=arm64 ;;
        *)             ARCH=mipsle ;;
    esac
fi

GOARCH=""
GOMIPS=""
GOARM=""
case "$ARCH" in
    mipsle|mips) GOARCH="$ARCH"; GOMIPS=softfloat ;;
    arm)         GOARCH=arm; GOARM=7 ;;
    arm64)       GOARCH=arm64 ;;
    *)           echo "unknown arch: $ARCH"; exit 1 ;;
esac

# --- кросс-компиляция ---------------------------------------------------------
echo "> go build (GOOS=linux GOARCH=$GOARCH)"
cd "$ROOT/backend"

ENV="CGO_ENABLED=0 GOOS=linux GOARCH=$GOARCH"
[ -n "$GOMIPS" ] && ENV="$ENV GOMIPS=$GOMIPS"
[ -n "$GOARM" ]  && ENV="$ENV GOARM=$GOARM"
env $ENV go build -trimpath -ldflags "-s -w" -o "$BIN" ./cmd
cd "$ROOT"

# --- сборка дистрибутива ------------------------------------------------------
rm -rf "$DIST"
mkdir -p "$DIST"
cp "$ROOT/backend/$BIN" "$DIST/$BIN"
cp -r "$ROOT/frontend" "$DIST/frontend"
cp "$ROOT/auto.sh" "$DIST/auto.sh"
# busybox ash на роутере не понимает CRLF ("syntax error: unexpected word
# (expecting \"do\")"): чистим переводы строк в дистрибутиве всегда.
sed -i 's/\r$//' "$DIST/auto.sh"

echo ""
echo "Done: $DIST"
ls -1 "$DIST"
