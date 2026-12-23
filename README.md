# 🎓 Group Manager Bot

<div align="center">

<img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&logo=go&logoColor=white" alt="Go Version" />
<img src="https://img.shields.io/github/v/tag/ILYICH-140/group-bot?label=release&color=blue" alt="Release" />
<img src="https://img.shields.io/github/license/ILYICH-140/group-bot?color=green" alt="License" />
<img src="https://img.shields.io/badge/Docker-ready-2496ED?style=flat&logo=docker&logoColor=white" alt="Docker" />

</div>

Telegram-бот на **Go** для управления учебными группами, электронными очередями на сдачу работ и учётом посещаемости.

> 🚧 **В разработке (v2.0.0):** После перехода на новую архитектуру **рейтинг активности на семинарах** временно снят на доработку и вернётся в ближайших версиях.

## 🚀 Что умеет бот

* **👥 Мультигрупповость и инвайты:**
  * Создание и удаление учебных групп через панель владельца (`/newgroup`, `/groups`, `/delgroup`).
  * Приглашение старост (`/admin_invite`) и добавление студентов по общим или личным кодам (`/invite`, `/invite 1`, `/join`) без ручной правки JSON-списков.
* **📋 Очереди в топиках (`/settopic`):**
  * Привязка очередей к выбранным топикам, публикация анонсов и автоматический старт записи по расписанию.
  * Запись, выход из очереди и обмен местами с защитой от случайных кликов.
  * **Связь с посещаемостью:** пометка отсутствующих студентов прямо в списке очереди.
* **📅 Учёт посещаемости и уведомления:**
  * Отметка на сегодня или другую дату: весь день, выбранные пары, отсутствие или больничный.
  * Роль «Надёжного студента» с автоподтверждением, переключатель напоминаний в профиле и быстрая сводка для старосты (`/panel`).

## 🛠 Архитектура и технологии

* **Язык и Telegram API:** Go 1.27+, библиотека `telego`.
* **Структура:** Clean Architecture (`domain`, `application`, `delivery`, `infra`, `bootstrap`) и YAML-конфигурация (`configs/config.yml`) с подстановкой переменных среды.
* **Хранилище и миграции:** облачная БД **Turso (libSQL)** с локальным резервом на SQLite (`modernc.org/sqlite`), миграции через `goose`.
* **Фоновые процессы:** планировщик открытия очередей (`scheduler`), регулярная очистка старых записей (`cleanup`) и корректная остановка (`graceful shutdown`).
* **Деплой и проверки:** multi-stage **Docker**, автосборка на **Render**, встроенный HTTP healthcheck (`/` и `/health`) и тесты `go test ./...`.

## 🔑 Переменные окружения

* `BOT_TOKEN` *(обязательно)* — токен вашего бота в Telegram.
* `OWNER_TG_ID` *(обязательно)* — ваш Telegram ID для доступа к управлению группами.
* `TURSO_URL` и `TURSO_TOKEN` *(опционально, задаются парой)* — доступ к облачной базе Turso; если не указаны, используется локальный SQLite.
* `DB_PATH` *(опционально)* — имя файла локальной базы SQLite (например, `bot.db` или `bot_test.db`).
* `PORT` *(опционально)* — порт для HTTP healthcheck (по умолчанию `8080`, на Render подставляется автоматически).
* `PROXY_URL` *(опционально)* — адрес локального прокси для Telegram API; на сервере Render оставлять пустым.

## 💻 Локальный запуск

1. **Склонируйте проект и перейдите в папку:**
   ```bash
   git clone https://github.com/ILYICH-140/group-bot.git
   cd group-bot
   ```
2. **Подготовьте конфигурацию:**
   ```bash
   cp .env.example .env
   ```
3. **Заполните `.env`:** укажите `BOT_TOKEN`, `OWNER_TG_ID` и `DB_PATH=bot.db`. Поля `TURSO_URL` и `TURSO_TOKEN` оставьте закомментированными — бот сам создаст локальную базу и выполнит миграции.
4. **Запустите приложение и проверьте healthcheck (`http://localhost:8080/`):**
   ```bash
   go run ./cmd/bot/main.go
   ```
5. **Полезные проверки перед коммитом:**
   ```bash
   go test ./...
   go vet ./...
   ```

## ☁️ Деплой на Render + мониторинг 24/7

1. Подключите репозиторий к Render как **Web Service** с окружением **Docker** (push в ветку `main` запускает сборку автоматически).

2. В разделе **Environment Variables** укажите `BOT_TOKEN`, `OWNER_TG_ID`, `TURSO_URL` и `TURSO_TOKEN`. Переменную `PROXY_URL` добавлять не нужно, а `PORT` платформа задаст сама (`10000`).

3. **UptimeRobot** — пингует `https://group-bot-lt9h.onrender.com/` каждые 5 минут (таймаут 60 сек), не даёт Render уснуть.

4. **GitHub Actions** — `.github/workflows/keep-alive.yml`, резервный пинг каждые 10 минут.

5. После запуска убедитесь по логам Render, что миграции `goose` применились успешно и нет ошибок `409 Conflict`.

## 📝 Актуальная версия

* **[v2.1.0] (2026-12-23):** новая архитектура (domain/application/delivery/infrastructure, telego, миграции, воркеры, graceful shutdown), одно редактируемое сообщение-панель на пользователя, `/panel` для владельца и старосты, управление группами и инвайтами кнопками, изменение ФИО студента, панель «График», утренняя рассылка без trusted.

* Полная история всех релизов доступна в файле **[CHANGELOG.md](./CHANGELOG.md)**.

## 🙏 Благодарности

Спасибо автору [danzori-dev/queue-manager](https://github.com/danzori-dev/queue-manager) за архитектурные идеи, организацию слоёв и подход к конфигурации, которые легли в основу обновления `v2.0.0`.