# XK Provider 1.26.6.27

Веб-панель для Keenetic + XKeen. Принимает URL подписки или одиночную
`vless://` ссылку, собирает outbound'ы Xray, пингует узлы простым ICMP-пингом
(как `ping` в консоли) с роутера до реального адреса сервера, применяет
выбранный узел и перезапускает `xkeen`.

Поддерживается **только** Xray `26.6.27` и **только** протокол VLESS.
Версия приложения `1.26.6.27` задаётся в `config.json` (поле `version`),
первая цифра — версия приложения, остальное — версия Xray.

## Структура

```
backend/    Go-модуль (точка входа cmd/main.go → internal/app)
  internal/
    app/         сборка зависимостей и запуск сервера (App, StartServer)
    configs/     структуры JSON-конфигов приложения (Config, Subscription)
    models/      доменные структуры (Node, Outbound, State, журналы, ...)
    models/helpers/    вспомогательные функции моделей (deep-copy)
    components/  структуры компонентов (HttpFetcher, конвертеры)
    components/parser/ разбор vless-ссылок/подписок и флагов
    services/    структуры сервисов (конвертер, XKeen, NetStats, Auth, детектор)
    services/helpers/  вспомогательные функции сервисов (exec, поиск бинарей)
    services/probe/    функции микроподключения (SOCKS5, exit-ip)
    services/authmixer/ шифрование учётных данных и хеширование пароля
    handlers/    структуры обработчиков
    handlers/helpers/  вспомогательные функции обработчиков (чтение тела)
    handlers/static/   раздача статики фронтенда
    middlewares/ CorsMiddleware, AuthMiddleware
  pkg/
    interfaces/   контракты (DI для тестирования)
    utils/        логгер (zap), http-хелперы, путь приложения
frontend/   статика (html/css/js, модули ES по слоям)
build.sh    сборка дистрибутива в dist/
auto.sh     установка/запуск на роутере
```

Конвенция имён: **CamelCase-файл = структура**, **snake_case-файл = функции**;
вспомогательные функции (не структуры) лежат в отдельных подпапках по смыслу.

## Аутентификация

JWT-токены (библиотека `github.com/golang-jwt/jwt/v5`): `access` и `refresh`.
Время жизни токенов настраивается в `auth.json` (секунды): `access_ttl` (по умолчанию
900 = 15 мин) и `refresh_ttl` (по умолчанию 2592000 = 30 дней). Пользователь
хранится в `users.json` в зашифрованном виде (готовой библиотекой
`golang.org/x/crypto/nacl/secretbox`, ключ в `secret.key`), пароль — соль + SHA-256.
Токены лежат в `localStorage` — повторно логиниться не нужно.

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

В `dist/` окажется: `xkprovider-1.26.6.27` (бинарник), `frontend/` (веб), `auto.sh`.
Содержимое `dist/` целиком копируется на роутер в `/opt/etc/xkeen-provider/`.

Бинарник принимает флаг версии (читает `config.json`):

```sh
xkprovider-1.26.6.27 -version    # XK Provider 1.26.6.27
```

## Запуск на роутере

```sh
sh /opt/etc/xkeen-provider/auto.sh          # запуск (ставит автозапуск)
sh /opt/etc/xkeen-provider/auto.sh restart  # перезапуск
sh /opt/etc/xkeen-provider/auto.sh status   # состояние
```

Порт `8090`. `config.json`, `subscription.json`, `auth.json`, `users.json` и
`secret.key` создаются автоматически при первом запуске.

## Тесты

```sh
cd backend
go test ./...
```
