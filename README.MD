# XK Provider 1.26.6.27

Веб-панель для Keenetic + XKeen. Принимает URL подписки или одиночную
`vless://` ссылку, собирает outbound'ы Xray, пингует узлы по TCP и
микроподключениями, применяет выбранный узел и перезапускает `xkeen`.

Поддерживается **только** Xray `26.6.27` и **только** протокол VLESS.
Версия приложения: `1.26.6.27` (первая цифра — версия приложения, остальное —
версия Xray).

## Структура

```
backend/    Go-модуль (точка входа cmd/main.go)
  internal/
    version/   версия приложения и поддерживаемая версия Xray
    model/     сущности (Node, Outbound, Config, Subscription, State, журналы)
    store/     config.json и subscription.json
    auth/      JWT (access/refresh) + зашифрованное хранение пользователя
    convert/   разбор vless-ссылок и подписок (base64/plain/JSON)
    fetch/     загрузка подписки по HTTP (User-Agent v2rayNG)
    netstat/   TCP-пинг и микроподключения (exit IP)
    xray/      работа с xray/xkeen, определение версии, 04_outbounds.json
    service/   оркестратор + журналы проверок и прогревов
    api/       HTTP-обработчики, JWT-middleware, раздача статики
  pkg/
    logger/    zap-логгер (консоль + файл, ротация)
frontend/   статика (html/css/js, модули ES по слоям: api/state/ui/logs/...)
build.sh    сборка дистрибутива в dist/
auto.sh     установка/запуск на роутере
```

## Аутентификация

JWT-токены: `access` (15 мин) и `refresh` (30 дней). Пользователь хранится в
`users.json` в зашифрованном виде (AES-256-GCM, ключ в `secret.key`), пароль —
соль + SHA-256. После первого входа токены лежат в `localStorage` — повторно
логиниться не нужно.

Публичные эндпоинты: `GET /api/version`, `GET /api/auth/status`,
`POST /api/auth/setup`, `POST /api/auth/login`, `POST /api/auth/refresh`.
Остальные `/api/*` требуют `Authorization: Bearer <access>`.

## Журналы

- `GET /api/journal/checks` — журнал проверок: жив/не жив активного соединения,
  смена хоста при смерти (кандидаты с пингом/IP и выбранный узел).
- `GET /api/journal/warmups` — журнал прогревов (полный прогон по узлам).

## Сборка (дистрибутив dist/)

```sh
sh build.sh            # архитектура определится сама (uname -m)
sh build.sh mipsle     # явно: mipsle | mips | arm | arm64
```

В `dist/` окажется: `xkprovider` (бинарник), `frontend/` (веб), `auto.sh`.
Содержимое `dist/` целиком копируется на роутер в `/opt/etc/xkeen-provider/`.

Бинарник принимает флаг версии:

```sh
xkprovider -version    # XK Provider 1.26.6.27
```

## Запуск на роутере

```sh
sh /opt/etc/xkeen-provider/auto.sh          # запуск (ставит автозапуск)
sh /opt/etc/xkeen-provider/auto.sh restart  # перезапуск
sh /opt/etc/xkeen-provider/auto.sh status   # состояние
```

Порт `8090`. `config.json`, `subscription.json`, `users.json` и `secret.key`
создаются автоматически при первом запуске.

## Тесты

```sh
cd backend
go test ./...
```
