.PHONY: run clean reset-run

run: ## Запустить бота с текущей тестовой БД
	go run ./cmd/bot/main.go

clean: ## Удалить тестовую БД
	rm -f bot.db bot.db-shm bot.db-wal

reset-run: clean run ## Сбросить тестовую БД и запустить бота с нуля
