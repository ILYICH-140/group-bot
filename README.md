# 🎓 Group Manager Bot

<div align="center">

<img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&logo=go&logoColor=white" alt="Go Version" />
<img src="https://img.shields.io/github/v/tag/ILYICH-140/group-bot?label=release&color=blue" alt="Release" />
<img src="https://img.shields.io/github/license/ILYICH-140/group-bot?color=green" alt="License" />
<img src="https://img.shields.io/badge/Docker-ready-2496ED?style=flat&logo=docker&logoColor=white" alt="Docker" />

</div>

Telegram-бот для автоматизации повседневных процессов учебной группы (30+ студентов), разработанный на **Go**. Объединяет электронные очереди на сдачу работ, трекинг посещаемости и рейтинг активности на семинарах.

## 🚀 Ключевые возможности

* **📋 Умные очереди в топиках (`/settopic`):**
  * Публикация анонсов и автоматическое открытие записи по расписанию (фоновый воркер).
  * Запись, выход и обмен местами (`Пропустить место`) с защитой от случайных нажатий (подтверждение за 5 сек).
  * **Синхронизация с посещаемостью:** индикация `[Нет на паре]` у отсутствующих студентов (один `LEFT JOIN`, без N+1).
* **📅 Гибкий учёт посещаемости:**
  * Отметка на текущий день или на неделю вперёд (весь день, конкретные пары, больничный, отсутствие).
  * Механизм «Надёжных студентов» с автоподтверждением присутствия и мгновенная сводка для старосты.
* **📊 Рейтинг ответов (Физика / История):**
  * Автоматическая сортировка по числу ответов, цветовая индикация (`🟢/🟡/🔴`), пометка «(ты)» для текущего студента.
* **🔐 Ролевая модель и Feature Flags:**
  * Интерфейс студента и панель старосты (`ADMIN_ID`, `DEPUTY_ID`), гостевой доступ (`ALLOW_GUESTS`).

## 🛠 Архитектура и стек

* **Язык и фреймворк:** Go 1.27+, `gopkg.in/telebot.v3`.
* **База данных:** облачный **Turso (libSQL)** с локальным fallback на SQLite (`modernc.org/sqlite`).
  * Драйвер выбирается по конфигу: `libsql` при заданных `TURSO_URL` + `TURSO_TOKEN`, иначе `sqlite`.
  * Пул: `MaxOpenConns(1)` для локального SQLite, `MaxOpenConns(8)` + `ConnMaxLifetime(3m)` для Turso.
  * Схема и миграции проверяются одним запросом к `sqlite_master`; `CREATE/ALTER` — только для отсутствующих таблиц/колонок.
  * Сидинг студентов — одним batch-`INSERT` (1 round-trip вместо 31).
* **Инфраструктура (24/7):** multi-stage **Docker** (`Europe/Moscow`, non-root пользователь `appbot`), автодеплой из GitHub на **Render**.
* **Healthcheck и пробуждение:** HTTP-сервер (`/` и `/health`, порт из `PORT`) поднимается в первых строках `main()` — **до** подключения к Turso и Telegram. Render сразу видит открытый порт, внешний cron с таймаутом 30 сек успевает разбудить сервис.
* **Тесты:** `go test ./...` — юнит-тесты чистых функций и SQLite-интеграционный тест очередей.

## 🔑 Переменные окружения

| Переменная | Обязательна | Описание |
|---|---|---|
| `BOT_TOKEN` | да | Токен Telegram-бота |
| `ADMIN_ID` | да | Telegram ID старосты |
| `DEPUTY_ID` | нет | Telegram ID заместителя (роль admin) |
| `ALLOW_GUESTS` | нет | `true` — авторегистрация при клике в групповом чате |
| `TURSO_URL` + `TURSO_TOKEN` | нет (парой) | Облачная БД Turso; если не заданы — локальный `DB_PATH` |
| `DB_PATH` | нет | Локальный SQLite, по умолчанию `bot.db` |
| `PORT` | нет | Порт HTTP healthcheck; на Render задаётся автоматически (`10000`) |
| `STUDENTS_JSON` | нет | JSON-массив `[{"name":"...","id":123}]`; иначе читается `students.json` |
| `PROXY_URL` | нет | Прокси для Telegram API (локально); на Render оставлять пустым |

## 💻 Локальный запуск

### 1. Клонировать репозиторий

```bash
git clone https://github.com/ILYICH-140/group-bot.git
cd group-bot
```

### 2. Создать файлы конфигурации из шаблонов

```bash
cp .env.example .env
cp students.example.json students.json
```

### 3. Заполнить `.env`

Укажите как минимум `BOT_TOKEN` и `ADMIN_ID`. Для локального запуска без Turso оставьте `TURSO_URL` и `TURSO_TOKEN` пустыми — бот создаст `bot.db`.

### 4. Запустить бота

```bash
go run ./cmd/bot/main.go
```

### 5. Проверить healthcheck

Откройте в браузере `http://localhost:8080/` — должно отобразиться `Bot is alive!`.  
Если задавали другой `PORT`, используйте его.

### Полезные команды

```bash
go test ./...
go vet ./...
```

## ☁️ Деплой на Render (бесплатный Web Service)

1. Подключите GitHub-репозиторий к Render как **Web Service** (Docker). Push в `main` запускает автодеплой.
2. В **Environment Variables** задайте:
   * `BOT_TOKEN`
   * `ADMIN_ID`
   * `TURSO_URL`
   * `TURSO_TOKEN`
   * опционально: `DEPUTY_ID`, `STUDENTS_JSON`, `ALLOW_GUESTS`

   `PROXY_URL` **не задавать**. `PORT` Render подставляет сам (`10000`).
3. Render Free засыпает через ~15 минут без **входящих** HTTP-запросов. Telegram long polling — исходящий и не считается.
4. Внешний планировщик (cron-job.org) каждые 5 минут делает `GET https://<service>.onrender.com/` (или `/health`) — сервис отвечает `200 Bot is alive!` и не засыпает.
5. В Turso список группы уже сохранён; `SeedStudents` при старте идемпотентно добивает отсутствующих одним batch-запросом.

### Что проверить после деплоя

В логах Render должны быть строки:

```text
HTTP-сервер для healthcheck запущен на порту 10000
База данных SQLite и список группы успешно подключены!
Бот запущен и ждёт сообщений...
```

Не должно быть `409 Conflict`, `terminated by other getUpdates request`, `[ERROR]` и ошибок Turso.

## 📝 Актуальная версия

* **[v1.3.3] (2026-12-16):** оптимизация под Turso и устойчивый деплой на Render — healthcheck до БД/Telegram, исправлен выбор драйвера БД, пул соединений Turso, один запрос схемы вместо 13, batch-сидинг студентов, устранены N+1 в очередях и панели старосты, ручное/пресетное время открытия очереди привязано к выбранной дате, логирование ошибок хендлеров, обновлённые тесты.

Полная история всех релизов доступна в файле **[CHANGELOG.md](./CHANGELOG.md)**.