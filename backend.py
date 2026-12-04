#!/opt/bin/python3 -u
# -*- coding: utf-8 -*-
"""
XK Provider — backend.

Назначение
----------
HTTP-сервис без внешних зависимостей (только stdlib Python). Умеет:
  * принимать URL подписки или одиночную vless:// / trojan:// ссылку;
  * разбирать JSON-конфиги панели, base64-списки ссылок и plain-ссылки;
  * строить outbound'ы Xray, пинговать узлы по TCP;
  * при старте и по Refresh делать полный прогрев (микроподключения по всем
    узлам), а в AUTO — только проверку активного узла, и полный прогрев
    лишь если активный умер;
  * определять реально применённый узел по 04_outbounds.json, а не по
    сохранённому полю active;
  * применять выбранный узел в <config_dir>/04_outbounds.json и делать `xkeen -restart`;
  * включать/выключать прокси;
  * адаптировать конфиг под установленную версию Xray.

Слои
----
domain    — Settings, Node, ApiError.
adapters  — JsonConfigStore, HttpFetcher, SubscriptionParser, TcpPinger,
            ExitIpProbe, XkeenEngine, StaticFile, VersionDetector, OutboundCompat.
service   — ProviderService (сценарии использования).
transport — ApiRequestHandler + build_handler (HTTP/JSON).

Почему так: домен не знает про HTTP, сервис не знает про сокеты,
адаптеры можно заменить в тестах. Совместимость с версиями Xray
изолирована в OutboundCompat.
"""
from __future__ import annotations

import base64
import hashlib
import hmac
import ipaddress
import json
import logging
import os
import re
import secrets
import shutil
import socket
import ssl
import subprocess
import threading
import time
from collections.abc import Callable, Iterator, Mapping, Sequence
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, field
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any, Final, Protocol
from urllib.parse import parse_qs, unquote, urlsplit
from urllib.request import Request, urlopen

# Псевдоним «сырого» JSON-объекта — сокращает аннотации.
Json = dict[str, Any]
# Кортеж версии вида (1, 8, 24).
VersionTuple = tuple[int, int, int]

# Логгер приложения; настраивается в main().
LOG = logging.getLogger("xkprovider")

# ================================================================ КОНСТАНТЫ
PORT: Final[int] = 8090                     # порт веб-интерфейса
PROXY_TAG: Final[str] = "vless-reality"     # тег обязан совпадать с 05_routing.json
USER_AGENT: Final[str] = "v2rayNG/1.8.0"    # UA для получения подписки
DEFAULT_INTERVAL: Final[int] = 300          # период авто-подбора, сек
MIN_INTERVAL: Final[int] = 30               # нижняя граница периода
PING_ATTEMPTS: Final[int] = 3               # попыток TCP-пинга
PING_TIMEOUT: Final[float] = 2.0            # таймаут одного коннекта, сек
PING_WORKERS: Final[int] = 16               # параллельных пингов
HTTP_TIMEOUT: Final[float] = 30.0           # таймаут загрузки подписки
XKEEN_TIMEOUT: Final[int] = 90              # таймаут вызова xkeen
EXITIP_TIMEOUT: Final[float] = 10.0         # таймаут проверки выходного IP
AUTH_DELAY: Final[float] = 0.3              # задержка при неудачной авторизации
VERSION_TTL: Final[float] = 60.0            # кэш определения версии Xray, сек
LOG_TAIL_LINES: Final[int] = 15             # строк лога в диагностике
LOG_TAIL_BYTES: Final[int] = 6000           # сколько байт читать с конца лога

# --- пороги совместимости Xray -------------------------------------------
# Если upstream снова поменяет политику — правится одна константа здесь.
REALITY_SINCE: Final[VersionTuple] = (1, 8, 0)            # поддержка Reality
VISION_SINCE: Final[VersionTuple] = (1, 7, 0)             # xtls-rprx-vision
XHTTP_SINCE: Final[VersionTuple] = (25, 0, 0)             # splithttp -> xhttp
ALLOW_INSECURE_REMOVED: Final[VersionTuple] = (26, 0, 0)  # allowInsecure удалён
CERT_PINNING_SINCE: Final[VersionTuple] = (26, 0, 0)      # pcs / vcn появились

# --- пути ----------------------------------------------------------------
BASE_DIR: Final[Path] = Path(__file__).resolve().parent
CONFIG_PATH: Final[Path] = BASE_DIR / "config.json"
FRONTEND_PATH: Final[Path] = BASE_DIR / "frontend.html"
XRAY_LOG: Final[Path] = Path("/opt/var/log/xray/error.log")
SELF_LOG: Final[Path] = Path("/opt/var/log/xkprovider.log")

# Окружение дочерних процессов: без PATH Entware xkeen не найдёт утилиты.
PROCESS_ENV: Final[dict[str, str]] = {
    **os.environ,
    "PATH": "/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin",
}

# Служебные outbound'ы, на которые ссылается routing.
DIRECT_OUTBOUND: Final[Json] = {"tag": "direct", "protocol": "freedom"}
BLOCK_OUTBOUND: Final[Json] = {
    "tag": "block",
    "protocol": "blackhole",
    "settings": {"response": {"type": "http"}},
}

# Регулярки для разбора emoji-флагов и очистки имён узлов.
FLAG_PREFIX: Final[re.Pattern[str]] = re.compile(r"^\s*([\U0001F1E6-\U0001F1FF]{2})")
EMOJI_CHARS: Final[re.Pattern[str]] = re.compile(
    "[\U0001F1E6-\U0001F1FF\U0001F300-\U0001FAFF\u2600-\u27BF\uFE0F\u200d]"
)
# Строка вида "Xray 26.6.27 (Xray, Penetrates Everything.) ..."
VERSION_RE: Final[re.Pattern[str]] = re.compile(r"Xray\s+(\d+)\.(\d+)\.(\d+)")


# ================================================================== DOMAIN
class ApiError(Exception):
    """
    Ошибку, которую можно безопасно показать клиенту.

    transport ловит её и отдаёт {"error": message} со статусом status.
    """

    def __init__(self, message: str, status: int = 400) -> None:
        super().__init__(message)
        self.message = message
        self.status = status


@dataclass(slots=True)
class Node:
    """
    Один прокси-узел.

    name     — имя для UI (уже без emoji-флага).
    country  — ISO-код страны, извлечённый из флага (FI, DE, RU...).
    host/port— входной адрес для пинга и outbound'а.
    ip       — фактический адрес из getpeername() после TCP-подключения.
    exit_ip  — выходной IP, полученный микроподключением через узел.
    exit_ms  — пинг через туннель (время запроса при проверке exit_ip).
    checked  — микроподключение уже выполнялось.
    outbound — канонический (современный) outbound; адаптируется при применении.
    problem  — непустая строка, если узел несовместим с установленным ядром.
    ping     — последний TCP-пинг в мс или None (справочно).
    """

    name: str
    host: str
    port: int
    outbound: Json
    ip: str = ""
    exit_ip: str = ""
    exit_ms: int | None = None
    checked: bool = False
    country: str = ""
    problem: str = ""
    ping: int | None = None

    @property
    def key(self) -> str:
        """Уникальный ключ узла: используется для active и дедупликации."""
        return f"{self.host}:{self.port}"

    @property
    def is_reality(self) -> bool:
        """Reality-узлы приоритетнее при дедупликации."""
        stream = self.outbound.get("streamSettings")
        return isinstance(stream, Mapping) and stream.get("security") == "reality"

    def to_public(self) -> Json:
        """Представление для API — без тяжёлого outbound'а."""
        return {"name": self.name, "host": self.host, "port": self.port,
                "ip": self.ip, "exit_ip": self.exit_ip, "exit_ms": self.exit_ms,
                "checked": self.checked,
                "country": self.country, "problem": self.problem,
                "key": self.key, "ping": self.ping}

    def to_json(self) -> Json:
        """Представление для config.json — с outbound'ом, чтобы не парсить заново."""
        return {**self.to_public(), "outbound": self.outbound}

    @classmethod
    def from_json(cls, raw: Mapping[str, Any]) -> Node:
        """Устойчивое восстановление узла из config.json."""
        outbound = raw.get("outbound")
        ping = raw.get("ping")
        exit_ms = raw.get("exit_ms")
        return cls(
            name=str(raw.get("name") or ""),
            host=str(raw.get("host") or ""),
            port=_as_int(raw.get("port"), 443),
            outbound=dict(outbound) if isinstance(outbound, Mapping) else {},
            ip=str(raw.get("ip") or ""),
            exit_ip=str(raw.get("exit_ip") or ""),
            exit_ms=exit_ms if isinstance(exit_ms, int) else None,
            checked=bool(raw.get("checked")),
            country=str(raw.get("country") or ""),
            problem=str(raw.get("problem") or ""),
            ping=ping if isinstance(ping, int) else None,
        )


@dataclass(slots=True)
class Settings:
    """
    Модель config.json.

    config_dir    — каталог конфигов Xray (спрашивается один раз).
    source        — URL подписки или vless-ссылка.
    nodes         — разобранные узлы.
    active        — key активного узла (кэш; истина — 04_outbounds.json).
    auto/interval — авто-режим и его период.
    enabled       — включён ли прокси.
    username/...  — учётные данные панели (пароль хранится хешем).
    """

    config_dir: str = ""
    source: str = ""
    nodes: list[Node] = field(default_factory=list)
    active: str = ""
    auto: bool = False
    interval: int = DEFAULT_INTERVAL
    enabled: bool = True
    username: str = ""
    password_salt: str = ""
    password_hash: str = ""

    @classmethod
    def from_json(cls, raw: Mapping[str, Any]) -> Settings:
        """Чтение с починкой типов и игнорированием неизвестных ключей."""
        nodes_raw = raw.get("nodes")
        nodes = ([Node.from_json(item) for item in nodes_raw if isinstance(item, Mapping)]
                 if isinstance(nodes_raw, list) else [])
        return cls(
            config_dir=str(raw.get("config_dir") or ""),
            source=str(raw.get("source") or ""),
            nodes=nodes,
            active=str(raw.get("active") or ""),
            auto=bool(raw.get("auto")),
            interval=max(MIN_INTERVAL, _as_int(raw.get("interval"), DEFAULT_INTERVAL)),
            enabled=bool(raw.get("enabled", True)),
            username=str(raw.get("username") or ""),
            password_salt=str(raw.get("password_salt") or ""),
            password_hash=str(raw.get("password_hash") or ""),
        )

    def to_json(self) -> Json:
        """Сериализация для записи на диск."""
        return {
            "config_dir": self.config_dir,
            "source": self.source,
            "nodes": [node.to_json() for node in self.nodes],
            "active": self.active,
            "auto": self.auto,
            "interval": self.interval,
            "enabled": self.enabled,
            "username": self.username,
            "password_salt": self.password_salt,
            "password_hash": self.password_hash,
        }


# ====================================================== СОВМЕСТИМОСТЬ XRAY
@dataclass(frozen=True, slots=True)
class XrayFeatures:
    """Матрица возможностей установленного ядра Xray."""

    version: VersionTuple
    raw: str              # исходная строка версии для логов/UI
    reality: bool         # умеет Reality
    vision: bool          # умеет xtls-rprx-vision
    xhttp: bool           # знает транспорт xhttp (иначе splithttp)
    allow_insecure: bool  # схема ещё принимает allowInsecure
    cert_pinning: bool    # знает pinnedPeerCertSha256 / verifyPeerCertByName

    @classmethod
    def from_version(cls, version: VersionTuple, raw: str) -> XrayFeatures:
        """Выводит флаги из номера версии по порогам сверху."""
        return cls(
            version=version,
            raw=raw,
            reality=version >= REALITY_SINCE,
            vision=version >= VISION_SINCE,
            xhttp=version >= XHTTP_SINCE,
            allow_insecure=version < ALLOW_INSECURE_REMOVED,
            cert_pinning=version >= CERT_PINNING_SINCE,
        )


class VersionDetector:
    """
    Определяет версию Xray командой `xray -version`.

    Результат кэшируется на VERSION_TTL секунд: после `xkeen -ux`
    сервис сам подхватит новую версию без перезапуска.
    """

    def __init__(self, binary: str | Path | None = None, ttl: float = VERSION_TTL) -> None:
        # Бинарь ищем в PATH, иначе берём стандартный путь Entware.
        self._binary = str(binary or shutil.which("xray") or "/opt/sbin/xray")
        self._ttl = ttl
        self._lock = threading.Lock()
        self._features: XrayFeatures | None = None
        self._cached_at = 0.0

    def features(self) -> XrayFeatures:
        """Возвращает кэш или переопределяет версию при истечении TTL."""
        with self._lock:
            now = time.monotonic()
            if self._features is None or now - self._cached_at > self._ttl:
                self._features = self._detect()
                self._cached_at = now
            return self._features

    def _detect(self) -> XrayFeatures:
        """Пробует оба варианта аргумента и парсит первую строку вывода."""
        for flag in ("-version", "version"):
            try:
                result = subprocess.run([self._binary, flag], capture_output=True,
                                        timeout=10, env=PROCESS_ENV)
            except (OSError, subprocess.SubprocessError):
                continue
            text = (result.stdout + result.stderr).decode("utf-8", "ignore")
            match = VERSION_RE.search(text)
            if match:
                version = tuple(int(part) for part in match.groups())  # type: ignore[assignment]
                raw = ".".join(match.groups())
                LOG.info("обнаружен Xray %s (%s)", raw, self._binary)
                return XrayFeatures.from_version(version, raw)
        # Если определить не удалось — считаем ядро современным.
        LOG.warning("версия Xray не определена — предполагаю современное ядро")
        return XrayFeatures.from_version((99, 0, 0), "unknown")


def _iter_vless_users(outbound: Json) -> Iterator[Json]:
    """Итерирует users[] у VLESS-узла, безопасно к отсутствующим полям."""
    settings = outbound.get("settings")
    if not isinstance(settings, dict):
        return
    vnext = settings.get("vnext")
    if not isinstance(vnext, list):
        return
    for entry in vnext:
        if not isinstance(entry, dict):
            continue
        users = entry.get("users")
        if not isinstance(users, list):
            continue
        for user in users:
            if isinstance(user, dict):
                yield user


class OutboundCompat:
    """
    Адаптация канонического (современного) outbound'а под установленное ядро.

    Возвращает (outbound, problem). Пустой problem = узел совместим.
    В config.json всегда хранится канонический вид, поэтому смена ядра
    не требует повторной загрузки подписки.
    """

    def __init__(self, detector: VersionDetector) -> None:
        self._detector = detector

    @property
    def features(self) -> XrayFeatures:
        """Проброс возможностей ядра для service/UI."""
        return self._detector.features()

    def adapt(self, outbound: Json) -> tuple[Json, str]:
        features = self._detector.features()
        # Глубокая копия: исходный узел не мутируем.
        result = json.loads(json.dumps(outbound))
        stream = result.get("streamSettings")
        if not isinstance(stream, dict):
            return result, ""

        # 1) Reality требует Xray >= 1.8.0.
        if stream.get("security") == "reality" and not features.reality:
            return result, (f"Reality требует Xray >= {'.'.join(map(str, REALITY_SINCE))} "
                            f"(установлено {features.raw})")

        # 2) Переименование транспорта: splithttp <-> xhttp.
        network = stream.get("network")
        if network in ("xhttp", "splithttp"):
            wanted = "xhttp" if features.xhttp else "splithttp"
            stream["network"] = wanted
            settings: Json = {}
            # Переносим настройки из старого ключа в актуальный.
            for key in ("xhttpSettings", "splithttpSettings"):
                candidate = stream.pop(key, None)
                if isinstance(candidate, dict):
                    settings = candidate
                    break
            stream[f"{wanted}Settings"] = settings

        # 3) TLS: allowInsecure против пиннинга сертификата.
        if stream.get("security") == "tls":
            tls = stream.setdefault("tlsSettings", {})
            if not isinstance(tls, dict):
                tls = {}
                stream["tlsSettings"] = tls
            # Новое ядро не знает allowInsecure — заменяем проверкой по имени.
            if tls.get("allowInsecure") and not features.allow_insecure:
                tls.pop("allowInsecure", None)
                if features.cert_pinning and tls.get("serverName"):
                    tls["verifyPeerCertByName"] = tls["serverName"]
            # Старое ядро не знает полей пиннинга — убираем.
            if not features.cert_pinning:
                tls.pop("pinnedPeerCertSha256", None)
                tls.pop("verifyPeerCertByName", None)

        # 4) Vision-флоу старые ядра не понимают — очищаем flow.
        if not features.vision:
            for user in _iter_vless_users(result):
                if str(user.get("flow", "")).startswith("xtls-"):
                    user["flow"] = ""

        return result, ""


# ================================================================= HELPERS
def _as_int(value: Any, default: int) -> int:
    """int() без исключений — для данных из JSON/HTTP."""
    try:
        return int(value)
    except (TypeError, ValueError):
        return default


def _atomic_write(path: Path, payload: str) -> None:
    """
    Атомарная запись: сначала .tmp, затем os.replace.

    Xray/xkeen никогда не прочитают полузаписанный JSON.
    """
    tmp = path.with_name(path.name + ".tmp")
    tmp.write_text(payload, encoding="utf-8")
    os.replace(tmp, path)


def _is_http_url(value: str) -> bool:
    """Определяет, URL это или ссылка-конфиг."""
    return value.startswith(("http://", "https://"))


def _is_ip(value: str) -> bool:
    """True, если строка — IPv4/IPv6-литерал."""
    try:
        ipaddress.ip_address(value)
        return True
    except ValueError:
        return False


def _server_name(outbound: Mapping[str, Any]) -> str:
    """Достаёт домен из TLS/Reality serverName, если это не IP."""
    stream = outbound.get("streamSettings")
    if not isinstance(stream, Mapping):
        return ""
    for key in ("realitySettings", "tlsSettings"):
        section = stream.get(key)
        if not isinstance(section, Mapping):
            continue
        name = section.get("serverName") or section.get("host")
        if isinstance(name, str) and name and not _is_ip(name):
            return name
    return ""


def _dial_host(node: Node) -> str:
    """
    Чем реально подключаться для TCP-пинга.

    Если в host сохранён IP (JSON-профиль панели), а serverName — домен,
    который сейчас резолвится в этот же IP, подключаемся по домену:
    так проба и адрес отражают текущее состояние DNS/сервера,
    а не старый снимок.
    """
    if not _is_ip(node.host):
        return node.host
    name = _server_name(node.outbound)
    if not name:
        return node.host
    try:
        resolved = {info[4][0] for info in socket.getaddrinfo(name, None)}
    except OSError:
        return node.host
    return name if node.host in resolved else node.host


def _find_xray() -> str:
    """Ищет бинарь Xray в PATH и стандартных путях Entware."""
    for candidate in (shutil.which("xray"), "/opt/sbin/xray", "/opt/bin/xray"):
        if candidate and Path(candidate).exists():
            return str(candidate)
    return "/opt/sbin/xray"


def _tail(path: Path, lines: int = LOG_TAIL_LINES) -> str:
    """Последние строки файла без чтения целиком (для диагностики)."""
    try:
        with path.open("rb") as handle:
            handle.seek(0, os.SEEK_END)
            size = handle.tell()
            handle.seek(max(0, size - LOG_TAIL_BYTES))
            content = handle.read().decode("utf-8", "ignore")
    except OSError:
        return ""
    return "\n".join(content.splitlines()[-lines:])


def split_flag(text: str) -> tuple[str, str]:
    """
    Извлекает ISO-код страны из emoji-флага в начале имени
    и очищает имя от эмодзи.

    Пример: "🇫🇮 Финляндия #3" -> ("FI", "Финляндия #3").
    """
    text = text or ""
    code = ""
    match = FLAG_PREFIX.match(text)
    if match:
        # Региональные индикаторы: U+1F1E6..U+1F1FF -> A..Z
        code = "".join(chr(ord(ch) - 0x1F1E6 + 65) for ch in match.group(1))
        text = text[match.end():]
    cleaned = re.sub(r"\s{2,}", " ", EMOJI_CHARS.sub("", text)).strip()
    return code.upper(), cleaned or text.strip()


def hash_password(password: str, salt: str) -> str:
    """Быстрый salted SHA-256: на mips PBKDF2 слишком дорог на каждый запрос."""
    return hashlib.sha256((salt + password).encode("utf-8")).hexdigest()


def verify_password(password: str, salt: str, expected: str) -> bool:
    """Сравнение без утечки по времени."""
    return hmac.compare_digest(hash_password(password, salt), expected)


# ================================================================ ADAPTERS
class ConfigStore(Protocol):
    """Интерфейс хранилища настроек (для тестов/подмены)."""

    def load(self) -> Settings: ...
    def save(self, settings: Settings) -> None: ...


class JsonConfigStore:
    """Файловое хранилище config.json с блокировкой и правами 600."""

    def __init__(self, path: Path = CONFIG_PATH) -> None:
        self._path = path
        self._lock = threading.RLock()

    def load(self) -> Settings:
        """Чтение; отсутствие или порча файла не валят сервис."""
        with self._lock:
            try:
                raw = json.loads(self._path.read_text(encoding="utf-8"))
            except FileNotFoundError:
                return Settings()
            except (OSError, ValueError) as exc:
                LOG.warning("config.json не прочитан: %s", exc)
                return Settings()
        return Settings.from_json(raw) if isinstance(raw, Mapping) else Settings()

    def save(self, settings: Settings) -> None:
        """Атомарная запись + ограничение прав: внутри хеш пароля."""
        with self._lock:
            _atomic_write(self._path, json.dumps(settings.to_json(), indent=2, ensure_ascii=False))
            try:
                os.chmod(self._path, 0o600)
            except OSError:
                pass


class TextFetcher(Protocol):
    """Интерфейс загрузчика текста подписки."""

    def fetch(self, url: str) -> str: ...


class HttpFetcher:
    """
    Загрузка подписки по HTTP(S).

    Проверка сертификата отключена осознанно: сервис живёт в доверенной LAN,
    а на роутере часто нет актуального CA-бандла.
    """

    def __init__(self, timeout: float = HTTP_TIMEOUT) -> None:
        self._timeout = timeout
        self._context = self._build_context()

    @staticmethod
    def _build_context() -> ssl.SSLContext:
        context = ssl.create_default_context()
        context.check_hostname = False
        context.verify_mode = ssl.CERT_NONE
        return context

    def fetch(self, url: str) -> str:
        request = Request(url, headers={"User-Agent": USER_AGENT})
        try:
            with urlopen(request, timeout=self._timeout, context=self._context) as response:
                return response.read().decode("utf-8", "ignore")
        except OSError as exc:
            raise ApiError(f"Не удалось скачать подписку: {exc}", 502) from exc


def decode_base64(text: str) -> str:
    """
    Декодирует base64 в двух вариантах (обычный и url-safe).

    Пробелы и переносы удаляются: панели часто отдают base64 с переносами.
    """
    compact = re.sub(r"\s+", "", text)
    if not compact:
        return ""
    padding = "=" * (-len(compact) % 4)
    for decoder in (base64.b64decode, base64.urlsafe_b64decode):
        try:
            return decoder(compact + padding).decode("utf-8", "ignore")
        except (ValueError, TypeError):
            continue
    return ""


class LinkParser:
    """Парсер одиночной vless:// или trojan:// ссылки в Node."""

    _SCHEMES: Final[frozenset[str]] = frozenset({"vless", "trojan"})

    def __init__(self, tag: str = PROXY_TAG) -> None:
        self._tag = tag

    def parse(self, link: str) -> Node | None:
        """Возвращает None для битой/неподдерживаемой ссылки."""
        try:
            parts = urlsplit(link)
            port = parts.port or 443
        except ValueError:
            return None
        if parts.scheme not in self._SCHEMES or not parts.hostname:
            return None
        # query -> {ключ: значение}, берём первое значение.
        params = {key: values[0] for key, values in parse_qs(parts.query).items()}
        stream = self._stream_settings(parts.scheme, params, parts.hostname)
        outbound = self._outbound(parts, params, stream, port)
        return Node(
            name=unquote(parts.fragment) or parts.hostname,
            host=parts.hostname,
            port=port,
            outbound=outbound,
        )

    def _stream_settings(self, scheme: str, params: Mapping[str, str], host: str) -> Json:
        """
        Собирает streamSettings из query-параметров.

        Канонический транспорт — xhttp; для старых ядер его переименует
        OutboundCompat.
        """
        network = params.get("type") or "tcp"
        security = params.get("security") or ("tls" if scheme == "trojan" else "none")
        server_name = params.get("sni") or host
        stream: Json = {"network": network, "security": security}

        if security == "reality":
            # Reality: сертификат не проверяется, важны pbk/sid/sni/spx.
            stream["realitySettings"] = {
                "serverName": server_name,
                "fingerprint": params.get("fp", "chrome"),
                "publicKey": params.get("pbk", ""),
                "shortId": params.get("sid", ""),
                "spiderX": params.get("spx", "/"),
            }
        elif security == "tls":
            tls: Json = {"serverName": server_name, "fingerprint": params.get("fp", "chrome")}
            if params.get("alpn"):
                tls["alpn"] = [item for item in params["alpn"].split(",") if item]
            # Учитываем insecure-флаги ссылки; совместимость решит адаптер.
            if params.get("allowinsecure") in ("1", "true") or params.get("insecure") in ("1", "true"):
                tls["allowInsecure"] = True
            stream["tlsSettings"] = tls

        # Транспорт поверх TLS/Reality.
        if network == "ws":
            stream["wsSettings"] = {"path": params.get("path", "/"),
                                    "headers": {"Host": params.get("host") or server_name}}
        elif network == "grpc":
            stream["grpcSettings"] = {"serviceName": params.get("serviceName", "")}
        elif network in ("xhttp", "splithttp"):
            stream["network"] = "xhttp"  # канонический вид
            xhttp: Json = {
                "path": params.get("path", "/"),
                "host": params.get("host") or server_name,
                "mode": params.get("mode", "auto"),
            }
            if params.get("extra"):
                try:
                    xhttp["extra"] = json.loads(params["extra"])
                except ValueError:
                    LOG.warning("некорректный параметр extra в ссылке")
            stream["xhttpSettings"] = xhttp
        return stream

    def _outbound(self, parts: Any, params: Mapping[str, str], stream: Json, port: int) -> Json:
        """Собирает outbound под протокол ссылки."""
        if parts.scheme == "vless":
            return {
                "tag": self._tag,
                "protocol": "vless",
                "settings": {"vnext": [{
                    "address": parts.hostname,
                    "port": port,
                    "users": [{"id": unquote(parts.username or ""),
                               "encryption": "none",
                               "flow": params.get("flow", "")}],
                }]},
                "streamSettings": stream,
            }
        return {
            "tag": self._tag,
            "protocol": "trojan",
            "settings": {"servers": [{
                "address": parts.hostname,
                "port": port,
                "password": unquote(parts.username or ""),
            }]},
            "streamSettings": stream,
        }


class OutboundParser:
    """Парсер готового outbound'а из JSON-конфига панели."""

    _SUPPORTED: Final[frozenset[str]] = frozenset({"vless", "vmess", "trojan", "shadowsocks"})

    def __init__(self, tag: str = PROXY_TAG) -> None:
        self._tag = tag

    def parse(self, raw: Mapping[str, Any], name: str = "") -> Node | None:
        if raw.get("protocol") not in self._SUPPORTED:
            return None
        endpoint = self._endpoint(raw.get("settings") or {})
        if endpoint is None:
            return None
        host, port = endpoint
        # Глубокая копия: не мутируем объект подписки.
        outbound = json.loads(json.dumps(dict(raw)))
        outbound["tag"] = self._tag
        return Node(name=name or str(raw.get("tag") or host), host=host, port=port, outbound=outbound)

    @staticmethod
    def _endpoint(settings: Mapping[str, Any]) -> tuple[str, int] | None:
        """Достаёт address:port из vnext (vless/vmess) или servers (trojan/ss)."""
        for container in ("vnext", "servers"):
            items = settings.get(container)
            if not isinstance(items, list) or not items or not isinstance(items[0], Mapping):
                continue
            address = items[0].get("address")
            if not address:
                continue
            return str(address), _as_int(items[0].get("port"), 443)
        return None


class SubscriptionParser:
    """
    Единая точка разбора источника.

    Поддерживает JSON-массив конфигов, base64-список ссылок и plain-ссылки.
    """

    def __init__(self, link_parser: LinkParser, outbound_parser: OutboundParser) -> None:
        self._links = link_parser
        self._outbounds = outbound_parser

    def parse(self, payload: str) -> list[Node]:
        text = payload.strip()
        nodes = self._from_json(text) or self._from_links(text)
        return self._dedupe(nodes)

    def _from_json(self, text: str) -> list[Node]:
        """Разбор JSON-массива полных Xray-конфигов."""
        if text[:1] not in ("[", "{"):
            return []
        try:
            data = json.loads(text)
        except ValueError:
            return []
        items = data if isinstance(data, list) else [data]
        nodes: list[Node] = []
        for item in items:
            if not isinstance(item, Mapping):
                continue
            outbounds = item.get("outbounds")
            candidates = outbounds if isinstance(outbounds, list) else [item]
            name = item.get("remarks") or item.get("remark") or item.get("name") or item.get("tag") or ""
            for outbound in candidates:
                if not isinstance(outbound, Mapping):
                    continue
                node = self._outbounds.parse(outbound, str(name))
                if node is not None:
                    nodes.append(node)
                    break  # в одном конфиге берём первый прокси-outbound
        return nodes

    def _from_links(self, text: str) -> list[Node]:
        """Разбор base64/plain списка ссылок."""
        if "://" not in text:
            text = decode_base64(text)
        nodes: list[Node] = []
        for line in text.replace("\r", "").splitlines():
            line = line.strip()
            if line.startswith(("vless://", "trojan://")):
                node = self._links.parse(line)
                if node is not None:
                    nodes.append(node)
        return nodes

    @staticmethod
    def _dedupe(nodes: Sequence[Node]) -> list[Node]:
        """Убирает дубли host:port, Reality имеет приоритет."""
        seen: set[str] = set()
        result: list[Node] = []
        for node in sorted(nodes, key=lambda item: 0 if item.is_reality else 1):
            if node.key in seen:
                continue
            seen.add(node.key)
            result.append(node)
        return result


class Pinger(Protocol):
    """Интерфейс пингера."""

    def probe(self, node: Node) -> tuple[str, int | None]: ...
    def probe_many(self, nodes: Sequence[Node]) -> list[tuple[str, int | None]]: ...


class TcpPinger:
    """TCP-проба: замер TCP-handshake и фактический адрес из getpeername()."""

    def __init__(self, attempts: int = PING_ATTEMPTS, timeout: float = PING_TIMEOUT,
                 workers: int = PING_WORKERS) -> None:
        self._attempts = attempts
        self._timeout = timeout
        self._workers = workers

    def probe(self, node: Node) -> tuple[str, int | None]:
        """Пробует TCP-соединение: (фактический IP, лучший RTT в мс)."""
        best: float | None = None
        actual = ""
        target = _dial_host(node)
        for _ in range(self._attempts):
            started = time.perf_counter()
            try:
                # Соединение сразу закрываем: нужен только RTT.
                with socket.create_connection((target, node.port), timeout=self._timeout) as sock:
                    # Адрес, на который реально установилось соединение:
                    # DNS уже разрешён, round-robin/CDN учтены.
                    actual = str(sock.getpeername()[0])
            except OSError:
                continue
            elapsed = (time.perf_counter() - started) * 1000
            best = elapsed if best is None else min(best, elapsed)
        return actual, (None if best is None else int(round(best)))

    def probe_many(self, nodes: Sequence[Node]) -> list[tuple[str, int | None]]:
        """Параллельный пинг с ограничением числа потоков."""
        if not nodes:
            return []
        with ThreadPoolExecutor(max_workers=min(self._workers, len(nodes))) as pool:
            return list(pool.map(self.probe, nodes))


class ExitIpProbe:
    """
    Проверка узла реальным микроподключением.

    Поднимает временный Xray с SOCKS-инбаундом, делает один HTTPS-запрос
    к api.ipify.org через SOCKS5 и убивает процесс. Основной xkeen
    и 04_outbounds.json не трогаются, активный узел не переключается.
    Возвращает (exit_ip, время запроса в мс) — время и есть пинг через туннель.
    Если ("", None) — узел трафик не пропускает.
    """

    _TARGET: Final[str] = "api.ipify.org"

    def __init__(self, binary: str | None = None, timeout: float = EXITIP_TIMEOUT) -> None:
        self._binary = str(binary or _find_xray())
        self._timeout = timeout
        self._lock = threading.Lock()   # на роутере пробы гоняем по одной

    def check(self, outbound: Json) -> tuple[str, int | None]:
        """Возвращает (exit_ip, время запроса в мс) или ("", None)."""
        with self._lock:
            port = self._free_port()
            config_path = Path(f"/tmp/xkprovider-exitip-{os.getpid()}-{port}.json")
            payload = {
                "log": {"loglevel": "error"},
                "inbounds": [{
                    "tag": "socks-in",
                    "listen": "127.0.0.1",
                    "port": port,
                    "protocol": "socks",
                    "settings": {"auth": "noauth", "udp": False},
                }],
                "outbounds": [outbound],
            }
            process: subprocess.Popen[bytes] | None = None
            try:
                config_path.write_text(json.dumps(payload, ensure_ascii=False), encoding="utf-8")
                process = subprocess.Popen(
                    [self._binary, "run", "-c", str(config_path)],
                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=PROCESS_ENV)
                if not self._wait_port(port):
                    return "", None
                started = time.perf_counter()
                ip = self._fetch_exit_ip(port)
                elapsed = (time.perf_counter() - started) * 1000
                return ip, (int(round(elapsed)) if ip else None)
            except (OSError, ValueError, subprocess.SubprocessError) as exc:
                LOG.warning("exit ip: %s", exc)
                return "", None
            finally:
                if process is not None:
                    process.terminate()
                    try:
                        process.wait(timeout=3)
                    except subprocess.TimeoutExpired:
                        process.kill()
                try:
                    config_path.unlink()
                except OSError:
                    pass

    @staticmethod
    def _free_port() -> int:
        """Свободный локальный порт для временного SOCKS-инбаунда."""
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
            sock.bind(("127.0.0.1", 0))
            return int(sock.getsockname()[1])

    def _wait_port(self, port: int) -> bool:
        """Ждёт, пока временный Xray начнёт слушать SOCKS-порт."""
        deadline = time.monotonic() + 3.0
        while time.monotonic() < deadline:
            try:
                with socket.create_connection(("127.0.0.1", port), timeout=0.3):
                    return True
            except OSError:
                time.sleep(0.1)
        return False

    def _fetch_exit_ip(self, port: int) -> str:
        """SOCKS5 CONNECT + TLS + GET / к api.ipify.org."""
        host = self._TARGET
        with socket.create_connection(("127.0.0.1", port), timeout=self._timeout) as raw:
            raw.settimeout(self._timeout)
            # Приветствие SOCKS5 без авторизации.
            raw.sendall(b"\x05\x01\x00")
            if raw.recv(2) != b"\x05\x00":
                return ""
            # CONNECT по доменному имени (ATYP=3).
            request = (b"\x05\x01\x00\x03" + bytes([len(host)]) +
                       host.encode("ascii") + (443).to_bytes(2, "big"))
            raw.sendall(request)
            head = raw.recv(4)
            if len(head) < 4 or head[1] != 0:
                return ""
            atyp = head[3]
            if atyp == 1:
                raw.recv(4)
            elif atyp == 3:
                raw.recv(raw.recv(1)[0])
            elif atyp == 4:
                raw.recv(16)
            raw.recv(2)   # BND.PORT
            # TLS поверх готового туннеля; CA на роутере может отсутствовать.
            context = ssl.create_default_context()
            context.check_hostname = False
            context.verify_mode = ssl.CERT_NONE
            with context.wrap_socket(raw, server_hostname=host) as tls:
                tls.sendall(b"GET / HTTP/1.1\r\nHost: " + host.encode("ascii") +
                            b"\r\nConnection: close\r\n\r\n")
                chunks: list[bytes] = []
                while True:
                    chunk = tls.recv(4096)
                    if not chunk:
                        break
                    chunks.append(chunk)
        text = b"".join(chunks).decode("utf-8", "ignore")
        body = text.split("\r\n\r\n", 1)[-1].strip()
        match = re.search(r"\b(\d{1,3}(?:\.\d{1,3}){3})\b", body)
        return match.group(1) if match else ""


class ProxyEngine(Protocol):
    """Интерфейс управления прокси-ядром."""

    def apply(self, config_dir: Path, outbound: Json) -> None: ...
    def start(self) -> None: ...
    def stop(self) -> None: ...
    def is_running(self) -> bool: ...


class XkeenEngine:
    """Реализация управления через CLI xkeen."""

    def __init__(self, binary: str | None = None) -> None:
        self._binary = binary or shutil.which("xkeen") or "/opt/sbin/xkeen"

    def apply(self, config_dir: Path, outbound: Json) -> None:
        """Пишет 04_outbounds.json и перезапускает ядро."""
        payload = {"outbounds": [outbound, DIRECT_OUTBOUND, BLOCK_OUTBOUND]}
        _atomic_write(config_dir / "04_outbounds.json",
                      json.dumps(payload, indent=2, ensure_ascii=False))
        self._run("-restart")

    def start(self) -> None:
        self._run("-start", check=False)

    def stop(self) -> None:
        self._run("-stop", check=False)

    def is_running(self) -> bool:
        """Грубая, но дешёвая проверка процесса xray."""
        try:
            output = subprocess.run(["ps"], capture_output=True, timeout=5,
                                    env=PROCESS_ENV).stdout
        except (OSError, subprocess.SubprocessError) as exc:
            LOG.warning("не удалось получить список процессов: %s", exc)
            return False
        return any("xray" in line and "xkprovider" not in line
                   for line in output.decode("utf-8", "ignore").splitlines())

    def _run(self, argument: str, check: bool = True) -> None:
        """Вызов xkeen с проверкой кода возврата (по требованию)."""
        try:
            result = subprocess.run([self._binary, argument], capture_output=True,
                                    timeout=XKEEN_TIMEOUT, env=PROCESS_ENV)
        except (OSError, subprocess.SubprocessError) as exc:
            raise ApiError(f"xkeen {argument}: {exc}", 500) from exc
        if check and result.returncode != 0:
            detail = result.stderr.decode("utf-8", "ignore").strip()[-300:]
            raise ApiError(f"xkeen {argument}: код {result.returncode} {detail}", 500)


class StaticFile:
    """Отдача frontend.html с кэшем по mtime (правки видны без перезапуска)."""

    def __init__(self, path: Path, fallback: str = "<h1>frontend.html не найден</h1>") -> None:
        self._path = path
        self._fallback = fallback
        self._lock = threading.Lock()
        self._data: str | None = None
        self._mtime: float | None = None

    def read(self) -> str:
        try:
            mtime = self._path.stat().st_mtime
        except OSError:
            return self._fallback
        with self._lock:
            if self._data is None or self._mtime != mtime:
                self._data = self._path.read_text(encoding="utf-8")
                self._mtime = mtime
            return self._data


# ================================================================= SERVICE
class ProviderService:
    """Сценарии приложения; ничего не знает про HTTP."""

    def __init__(self, store: ConfigStore, fetcher: TextFetcher, parser: SubscriptionParser,
                 pinger: Pinger, engine: ProxyEngine, frontend: StaticFile,
                 compat: OutboundCompat, exit_probe: ExitIpProbe) -> None:
        # Зависимости внедряются снаружи (DI).
        self._store = store
        self._fetcher = fetcher
        self._parser = parser
        self._pinger = pinger
        self._engine = engine
        self._frontend = frontend
        self._compat = compat
        self._exit_probe = exit_probe
        self._warm_lock = threading.Lock()

    # ------------------------- авторизация -------------------------
    def auth_status(self) -> Json:
        """Настроены ли учётные данные (для экрана первого запуска)."""
        return {"configured": bool(self._store.load().password_hash)}

    def configure_auth(self, username: str, password: str) -> Json:
        """Однократное создание логина/пароля."""
        settings = self._store.load()
        if settings.password_hash:
            raise ApiError("Учётные данные уже заданы", 409)
        username = (username or "").strip()
        if len(username) < 3:
            raise ApiError("Логин должен быть не короче 3 символов")
        if len(password or "") < 6:
            raise ApiError("Пароль должен быть не короче 6 символов")
        salt = secrets.token_hex(8)
        settings.username = username
        settings.password_salt = salt
        settings.password_hash = hash_password(password, salt)
        self._store.save(settings)
        return {"ok": True}

    def check_credentials(self, username: str, password: str) -> bool:
        """Проверка Basic-авторизации."""
        settings = self._store.load()
        if not settings.password_hash:
            return True
        return (username == settings.username
                and verify_password(password, settings.password_salt, settings.password_hash))

    # ------------------------- чтение -------------------------
    def _actual_active(self, settings: Settings) -> str:
        """Реально применённый узел — по 04_outbounds.json, а не по config.json."""
        if not settings.config_dir:
            return settings.active
        path = Path(settings.config_dir) / "04_outbounds.json"
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            return settings.active
        outbounds = data.get("outbounds") if isinstance(data, Mapping) else None
        if not isinstance(outbounds, list):
            return settings.active
        proxy = next((item for item in outbounds
                      if isinstance(item, Mapping) and item.get("tag") == PROXY_TAG), None)
        if not isinstance(proxy, Mapping):
            return settings.active
        endpoint = OutboundParser._endpoint(proxy.get("settings") or {})
        if endpoint is None:
            return settings.active
        host, port = endpoint
        for node in settings.nodes:
            if node.host == host and node.port == port:
                return node.key
        # Домен мог быть заменён IP (или наоборот) — сверяем по ip/exit_ip.
        for node in settings.nodes:
            if node.port == port and host in (node.ip, node.exit_ip):
                return node.key
        return settings.active

    def state(self) -> Json:
        """Состояние для UI. Узлы без outbound — меньше трафик."""
        settings = self._store.load()
        features = self._compat.features
        return {
            "config_dir": settings.config_dir,
            "source": settings.source,
            "nodes": [node.to_public() for node in settings.nodes],
            "active": self._actual_active(settings),
            "auto": settings.auto,
            "interval": settings.interval,
            "enabled": settings.enabled,
            "running": self._engine.is_running(),
            "xray_version": features.raw,
            "xray_transport": "xhttp" if features.xhttp else "splithttp",
        }

    def diagnostics(self) -> Json:
        """Статус ядра, версия, матрица возможностей и хвосты логов."""
        settings = self._store.load()
        features = self._compat.features
        return {
            "running": self._engine.is_running(),
            "config_dir": settings.config_dir,
            "count": len(settings.nodes),
            "xray_version": features.raw,
            "features": {
                "reality": features.reality,
                "vision": features.vision,
                "xhttp": features.xhttp,
                "allowInsecure": features.allow_insecure,
                "certPinning": features.cert_pinning,
            },
            "xray_log": _tail(XRAY_LOG),
            "self_log": _tail(SELF_LOG),
        }

    def frontend(self) -> str:
        return self._frontend.read()

    # ------------------------- настройки -------------------------
    def configure(self, path: str) -> Json:
        """Сохранение пути к конфигам Xray (спрашивается один раз)."""
        directory = Path((path or "").strip()).expanduser()
        if not directory.is_dir():
            raise ApiError(f"Каталог не найден: {directory}")
        settings = self._store.load()
        settings.config_dir = str(directory)
        self._store.save(settings)
        return {"ok": True}

    # ------------------------- источник -------------------------
    def load_source(self, value: str) -> Json:
        """Принимает URL подписки или строку с vless/trojan-ссылкой(ами)."""
        source = (value or "").strip()
        if not source:
            raise ApiError("Пустое значение")
        text = self._fetcher.fetch(source) if _is_http_url(source) else source
        nodes = self._prepare(self._parser.parse(text))
        if not nodes:
            raise ApiError("Не удалось разобрать источник")
        settings = self._store.load()
        self._carry_over(settings.nodes, nodes)
        self._assign_pings(nodes)
        settings.source = source
        settings.nodes = nodes
        settings.active = ""
        self._store.save(settings)
        return {"ok": True, "count": len(nodes),
                "incompatible": sum(1 for node in nodes if node.problem)}

    def refresh(self) -> Json:
        """Перечитывает источник и запускает микроподключения в фоне."""
        settings = self._store.load()
        if not settings.source:
            raise ApiError("Источник не задан")
        text = (self._fetcher.fetch(settings.source)
                if _is_http_url(settings.source) else settings.source)
        nodes = self._prepare(self._parser.parse(text))
        if not nodes:
            raise ApiError("Ничего не разобралось")
        self._carry_over(settings.nodes, nodes)
        self._assign_pings(nodes)
        settings.nodes = nodes
        self._store.save(settings)
        # Микроподключения — при старте, по Refresh и при смерти активного в AUTO.
        threading.Thread(target=self.warm_up, daemon=True).start()
        return {"ok": True, "count": len(nodes),
                "incompatible": sum(1 for node in nodes if node.problem)}

    def _prepare(self, nodes: Sequence[Node]) -> list[Node]:
        """Извлекает флаги/чистит имена и помечает несовместимые узлы."""
        for node in nodes:
            node.country, node.name = split_flag(node.name)
            _, node.problem = self._compat.adapt(node.outbound)
        return list(nodes)

    def ping(self) -> Json:
        """TCP-пинг списка. Микроподключений не делает."""
        settings = self._store.load()
        self._assign_pings(settings.nodes)
        self._store.save(settings)
        return {"ok": True}

    def _assign_pings(self, nodes: Sequence[Node]) -> None:
        """Раскладывает результаты TCP-проб: фактический адрес + пинг."""
        for node, (ip, ping) in zip(nodes, self._pinger.probe_many(nodes)):
            node.ip = ip
            node.ping = ping

    def _refresh_exit_ip(self, node: Node) -> bool:
        """Проверка узла реальным микроподключением. True = трафик идёт."""
        outbound, problem = self._compat.adapt(node.outbound)
        node.checked = True
        if problem:
            node.exit_ip = ""
            node.exit_ms = None
            LOG.warning("exit ip %s: несовместим (%s)", node.name, problem)
            return False
        ip, elapsed = self._exit_probe.check(outbound)
        if not ip:
            node.exit_ip = ""
            node.exit_ms = None
            LOG.warning("exit ip %s: не получен — узел не работает", node.name)
            return False
        node.exit_ip = ip
        node.exit_ms = elapsed
        LOG.info("exit ip %s: %s (%sms)", node.name, ip, elapsed)
        return True

    def warm_up(self) -> None:
        """
        Полный прогрев: микроподключение через каждый узел.
        Запускается при старте сервиса, по кнопке Refresh
        и в AUTO только когда активный узел умер.
        """
        if not self._warm_lock.acquire(blocking=False):
            return  # уже идёт
        try:
            settings = self._store.load()
            if not settings.nodes:
                return
            LOG.info("warm-up: %d узлов", len(settings.nodes))
            for node in settings.nodes:
                self._refresh_exit_ip(node)
                self._store.save(settings)   # инкрементально, чтобы UI видел прогресс
        finally:
            self._warm_lock.release()

    def _carry_over(self, old: Sequence[Node], new: Sequence[Node]) -> None:
        """Переносит известные exit IP/пинг/checked на новые узлы."""
        cache = {node.name: (node.exit_ip, node.exit_ms, node.checked)
                 for node in old if node.checked}
        for node in new:
            known = cache.get(node.name)
            if known:
                node.exit_ip, node.exit_ms, node.checked = known

    def check_exit_ip(self, index: int) -> Json:
        """Выходной IP узла: короткое подключение через него (по кнопке)."""
        settings = self._store.load()
        if not 0 <= index < len(settings.nodes):
            raise ApiError("Нет такого узла")
        node = settings.nodes[index]
        outbound, problem = self._compat.adapt(node.outbound)
        if problem:
            raise ApiError(problem, 422)
        node.checked = True
        ip, elapsed = self._exit_probe.check(outbound)
        if not ip:
            node.exit_ip = ""
            node.exit_ms = None
            self._store.save(settings)
            raise ApiError("Узел не отвечает: микроподключение не удалось", 502)
        node.exit_ip = ip
        node.exit_ms = elapsed
        self._store.save(settings)
        return {"ok": True, "ip": ip, "ms": elapsed}

    # ------------------------- применение -------------------------
    def apply(self, index: int) -> Json:
        """Применить узел по индексу (с адаптацией под текущее ядро)."""
        settings = self._store.load()
        if not 0 <= index < len(settings.nodes):
            raise ApiError("Нет такого узла")
        if not settings.config_dir:
            raise ApiError("Сначала укажи путь к конфигам")
        node = settings.nodes[index]
        outbound, problem = self._compat.adapt(node.outbound)
        if problem:
            raise ApiError(problem, 422)
        self._engine.apply(Path(settings.config_dir), outbound)
        settings.active = node.key
        settings.enabled = True
        self._store.save(settings)
        return {"ok": True}

    def set_auto(self, enabled: bool, interval: int) -> Json:
        """Включение/выключение авто-подбора и период."""
        settings = self._store.load()
        settings.auto = bool(enabled)
        settings.interval = max(MIN_INTERVAL, _as_int(interval, DEFAULT_INTERVAL))
        self._store.save(settings)
        return {"ok": True}

    def enable(self) -> Json:
        """Включить прокси: применить активный узел или стартовать xkeen."""
        settings = self._store.load()
        current = self._actual_active(settings)
        active = next((node for node in settings.nodes if node.key == current), None)
        if active is not None and settings.config_dir:
            outbound, problem = self._compat.adapt(active.outbound)
            if problem:
                raise ApiError(problem, 422)
            self._engine.apply(Path(settings.config_dir), outbound)
        else:
            self._engine.start()
        settings.enabled = True
        self._store.save(settings)
        return {"ok": True}

    def disable(self) -> Json:
        """Выключить прокси (xkeen -stop), конфиги не удаляются."""
        self._engine.stop()
        settings = self._store.load()
        settings.enabled = False
        self._store.save(settings)
        return {"ok": True}

    # ------------------------- авто-режим -------------------------
    def _switch_to_best(self, settings: Settings) -> None:
        """Выбирает лучший живой узел и применяет, если он не активный."""
        candidates = [node for node in settings.nodes
                      if node.exit_ms is not None and not node.problem
                      and "Россия" not in node.name] \
                     or [node for node in settings.nodes
                         if node.exit_ms is not None and not node.problem]
        candidates.sort(key=lambda node: node.exit_ms or 0)
        if not candidates:
            LOG.warning("авто: нет живых узлов")
            self._store.save(settings)
            return
        best = candidates[0]
        if best.key == self._actual_active(settings):
            self._store.save(settings)
            return
        outbound, problem = self._compat.adapt(best.outbound)
        if problem:
            LOG.warning("авто-переключение пропущено: %s", problem)
        else:
            try:
                self._engine.apply(Path(settings.config_dir), outbound)
                settings.active = best.key
                LOG.info("авто-переключение: %s (%sms)", best.name, best.exit_ms)
            except (ApiError, OSError) as exc:
                LOG.warning("авто-переключение не удалось: %s", exc)
        self._store.save(settings)

    def auto_tick(self) -> None:
        """
        Один шаг авто-режима:
          1) проверяем микроподключением ТОЛЬКО активный узел;
          2) жив — ничего не делаем (полного прогрева нет);
          3) мёртв — полный warm_up всех узлов и переключение на лучший живой.
        """
        settings = self._store.load()
        if not (settings.auto and settings.enabled and settings.nodes and settings.config_dir):
            return
        current = self._actual_active(settings)
        active = next((node for node in settings.nodes if node.key == current), None)
        if active is None:
            # Активного нет — прогреваем и выбираем лучший.
            self.warm_up()
            self._switch_to_best(self._store.load())
            return
        # Быстрая проверка текущего подключения.
        self._refresh_exit_ip(active)
        self._store.save(settings)
        if active.exit_ms is not None:
            return  # жив — полный прогрев не нужен
        LOG.warning("активный узел %s мёртв — полный прогрев", active.name)
        self.warm_up()
        self._switch_to_best(self._store.load())

    def auto_delay(self) -> int:
        """Пауза до следующего тика."""
        return max(MIN_INTERVAL, self._store.load().interval)


def auto_worker(service: ProviderService) -> None:
    """Фон: warm-up при старте, затем цикл авто-подбора."""
    try:
        service.warm_up()
    except Exception:                           # noqa: BLE001
        LOG.exception("ошибка warm-up")
    while True:
        try:
            service.auto_tick()
        except Exception:                       # noqa: BLE001
            LOG.exception("ошибка авто-подбора")
        time.sleep(service.auto_delay())


# =============================================================== TRANSPORT
class ApiRequestHandler(BaseHTTPRequestHandler):
    """Тонкий HTTP-слой: маршрутизация, JSON, авторизация, ошибки."""

    protocol_version = "HTTP/1.1"
    service: ProviderService
    ROUTES_GET: dict[str, Callable[[], Json]] = {}
    ROUTES_POST: dict[str, Callable[[Json], Json]] = {}
    # Публичные маршруты, доступные без пароля.
    PUBLIC_GET: frozenset[str] = frozenset({"auth/status"})
    PUBLIC_POST: frozenset[str] = frozenset({"auth/setup"})

    def log_message(self, fmt: str, *args: Any) -> None:
        LOG.debug("%s - %s", self.address_string(), fmt % args)

    def _write(self, body: bytes, content_type: str, status: int = 200) -> None:
        """Базовый ответ с защитными заголовками."""
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.end_headers()
        self.wfile.write(body)

    def _json(self, payload: Json, status: int = 200) -> None:
        """JSON-ответ."""
        self._write(json.dumps(payload, ensure_ascii=False).encode(),
                    "application/json; charset=utf-8", status)

    def _authorized(self) -> bool:
        """Проверка HTTP Basic против сохранённых логина/хеша."""
        if not self.service.auth_status()["configured"]:
            return True
        header = self.headers.get("Authorization", "")
        if not header.startswith("Basic "):
            return False
        try:
            decoded = base64.b64decode(header.split(" ", 1)[1]).decode("utf-8")
        except (ValueError, TypeError):
            return False
        username, _, password = decoded.partition(":")
        return self.service.check_credentials(username, password)

    def _deny(self) -> None:
        """Отказ 401 с небольшой задержкой против перебора."""
        time.sleep(AUTH_DELAY)
        self._json({"error": "требуется авторизация"}, 401)

    def do_GET(self) -> None:
        """Фронтенд и read-API."""
        path = urlsplit(self.path).path
        try:
            if path == "/":
                return self._write(self.service.frontend().encode(), "text/html; charset=utf-8")
            name = path.removeprefix("/api/") if path.startswith("/api/") else None
            handler = self.ROUTES_GET.get(name) if name else None
            if handler is None:
                raise ApiError("not found", 404)
            if name not in self.PUBLIC_GET and not self._authorized():
                return self._deny()
            self._json(handler())
        except ApiError as exc:
            self._json({"error": exc.message}, exc.status)
        except Exception:                       # noqa: BLE001
            LOG.exception("GET %s", path)
            self._json({"error": "internal error"}, 500)

    def do_POST(self) -> None:
        """Действия (POST-API)."""
        path = urlsplit(self.path).path
        payload = self._read_json()
        try:
            name = path.removeprefix("/api/") if path.startswith("/api/") else None
            handler = self.ROUTES_POST.get(name) if name else None
            if handler is None:
                raise ApiError("not found", 404)
            if name not in self.PUBLIC_POST and not self._authorized():
                return self._deny()
            self._json(handler(payload))
        except ApiError as exc:
            self._json({"error": exc.message}, exc.status)
        except Exception as exc:                # noqa: BLE001
            LOG.exception("POST %s", path)
            self._json({"error": str(exc)}, 500)

    def _read_json(self) -> Json:
        """Чтение тела; битое/пустое тело — пустой dict."""
        try:
            length = int(self.headers.get("Content-Length") or 0)
            raw = self.rfile.read(length) if length else b"{}"
            data = json.loads(raw)
            return data if isinstance(data, dict) else {}
        except (ValueError, TypeError):
            return {}


def build_handler(service: ProviderService) -> type[ApiRequestHandler]:
    """Фабрика обработчика: внедряет сервис и таблицы маршрутов."""
    class Handler(ApiRequestHandler):
        pass

    Handler.service = service
    Handler.ROUTES_GET = {
        "state": service.state,
        "diag": service.diagnostics,
        "auth/status": service.auth_status,
    }
    Handler.ROUTES_POST = {
        "auth/setup": lambda data: service.configure_auth(
            str(data.get("username") or ""), str(data.get("password") or "")),
        "config": lambda data: service.configure(str(data.get("path") or "")),
        "source": lambda data: service.load_source(str(data.get("value") or "")),
        "refresh": lambda _: service.refresh(),
        "ping": lambda _: service.ping(),
        "exitip": lambda data: service.check_exit_ip(_as_index(data.get("index"))),
        "apply": lambda data: service.apply(_as_index(data.get("index"))),
        "auto": lambda data: service.set_auto(bool(data.get("enabled")),
                                              _as_int(data.get("interval"), DEFAULT_INTERVAL)),
        "enable": lambda _: service.enable(),
        "disable": lambda _: service.disable(),
    }
    return Handler


def _as_index(value: Any) -> int:
    """Индекс узла из тела запроса."""
    try:
        return int(value)
    except (TypeError, ValueError):
        raise ApiError("Некорректный индекс узла") from None


def build_service() -> ProviderService:
    """Сборка приложения: адаптеры + совместимость + сервис."""
    link_parser = LinkParser()
    detector = VersionDetector()
    return ProviderService(
        store=JsonConfigStore(CONFIG_PATH),
        fetcher=HttpFetcher(),
        parser=SubscriptionParser(link_parser, OutboundParser()),
        pinger=TcpPinger(),
        engine=XkeenEngine(),
        frontend=StaticFile(FRONTEND_PATH),
        compat=OutboundCompat(detector),
        exit_probe=ExitIpProbe(),
    )


def main() -> int:
    """Точка входа: логи, фоновый warm-up + авто-подбор, HTTP-сервер."""
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)-7s %(name)s: %(message)s",
    )
    service = build_service()
    threading.Thread(target=auto_worker, args=(service,), daemon=True).start()
    server = ThreadingHTTPServer(("0.0.0.0", PORT), build_handler(service))
    print(f"XK Provider: http://0.0.0.0:{PORT}", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        LOG.info("остановлен по Ctrl+C")
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
