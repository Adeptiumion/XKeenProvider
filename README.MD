# XK Provider

Веб-панель для Keenetic + XKeen, переписанная на Go. Принимает URL подписки
или одиночную `vless://` / `trojan://` ссылку, собирает outbound'ы Xray,
пингует узлы по TCP и микроподключениями, применяет выбранный узел и
перезапускает `xkeen`. Автоматически подстраивает конфиг под версию Xray.

## Структура

```
backend/    Go-модуль (точка входа cmd/main.go)
  internal/
    models/       сущности (Node, Config, Subscription, Outbound, ...)
    components/   конвертеры ссылок/подписок, HttpFetcher
    services/     детектор версии, конвертер, XKeen, NetStats
    middlewares/  CorsMiddleware
    handlers/     NetStatHandler, XKeenHandler
  pkg/
    interfaces/   контракты (DI для тестирования)
    utils/        логгер (zap), http-хелперы, путь приложения
frontend/   статика (html/css/js + локальные шрифты)
build.sh    сборка дистрибутива в dist/
auto.sh     установка/запуск на роутере
```

Конвенция имён: **CamelCase-файл = структура**, **snake_case-файл = функции**.

## Сборка (дистрибутив dist/)

```sh
sh build.sh            # архитектура определится сама (uname -m)
sh build.sh mipsle     # явно: mipsle | mips | arm | arm64
```

Архитектуры: `mipsle`, `mips`, `arm`, `arm64`. Если собираете не на роутере,
а на другой машине — укажите целевую архитектуру явно (на роутере её даёт
`uname -m` или `opkg print-architecture`).

В `dist/` окажется: `xkprovider` (бинарник), `frontend/` (веб), `auto.sh`.
Содержимое `dist/` целиком копируется на роутер в `/opt/etc/xkeen-provider/`.

## Запуск на роутере

```sh
sh /opt/etc/xkeen-provider/auto.sh          # запуск (ставит автозапуск)
sh /opt/etc/xkeen-provider/auto.sh restart  # перезапуск
sh /opt/etc/xkeen-provider/auto.sh status   # состояние
```

Порт `8090`. `config.json` и `subscription.json` создаются автоматически
при первом запуске.

## Тесты

```sh
cd backend
go test ./...
```
