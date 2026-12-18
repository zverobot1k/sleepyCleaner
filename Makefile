SHELL := /bin/bash
.DEFAULT_GOAL := help

APP_NAME := SleepyCleaner
CORE_DIR := core
APP_DIR := app
CORE_BIN := $(CORE_DIR)/bin/sleepycore
XCODE_PROJECT := $(APP_DIR)/$(APP_NAME).xcodeproj
DERIVED_DATA := $(APP_DIR)/.build
APP_BUNDLE := $(DERIVED_DATA)/Build/Products/Debug/$(APP_NAME).app
RELEASE_APP := $(DERIVED_DATA)/Build/Products/Release/$(APP_NAME).app
INSTALL_DIR ?= /Applications
STATICCHECK_VERSION ?= v0.8.2

XCODEBUILD := xcodebuild -project $(XCODE_PROJECT) -scheme $(APP_NAME) \
	-destination 'platform=macOS' -derivedDataPath $(DERIVED_DATA)

.PHONY: help hooks protect core test-core lint-core bench xcodegen app-build run \
	install test-app lint-swift lint test ci-core ci-app clean

help: ## Показать список целей
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

hooks: ## Подключить локальные git-хуки из .githooks
	git config core.hooksPath .githooks

protect: ## Включить защиту main на GitHub (ruleset protect-main)
	./scripts/setup-branch-protection.sh

core: ## Собрать Go-ядро в core/bin/sleepycore
	cd $(CORE_DIR) && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
		-o bin/sleepycore ./cmd/sleepycore

test-core: ## Тесты Go-ядра с детектором гонок
	cd $(CORE_DIR) && go test -race ./...

lint-core: ## gofmt, go vet, staticcheck для Go-ядра
	@unformatted="$$(cd $(CORE_DIR) && gofmt -l .)"; \
		if [ -n "$$unformatted" ]; then \
			echo "gofmt needed:"; echo "$$unformatted"; exit 1; \
		fi
	cd $(CORE_DIR) && go vet ./...
	cd $(CORE_DIR) && go run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) ./...

bench: ## Бенчмарки ядра (обход дерева и сканер)
	cd $(CORE_DIR) && go test -run '^$$' -bench . -benchmem ./...

xcodegen: ## Сгенерировать Xcode-проект из app/project.yml
	xcodegen generate --spec $(APP_DIR)/project.yml --project $(APP_DIR)

app-build: core xcodegen ## Собрать приложение (с Go-ядром внутри)
	$(XCODEBUILD) -configuration Debug -quiet build

run: app-build ## Собрать и запустить приложение
	open "$(APP_BUNDLE)"

install: core xcodegen ## Собрать Release и установить в /Applications (INSTALL_DIR)
	$(XCODEBUILD) -configuration Release -quiet build
	@if [ -d "$(INSTALL_DIR)/$(APP_NAME).app" ]; then \
		pkill -x $(APP_NAME) 2>/dev/null || true; \
		rm -rf "$(INSTALL_DIR)/$(APP_NAME).app"; \
	fi
	ditto "$(RELEASE_APP)" "$(INSTALL_DIR)/$(APP_NAME).app"
	@echo "Установлено: $(INSTALL_DIR)/$(APP_NAME).app — запуск: open \"$(INSTALL_DIR)/$(APP_NAME).app\""

test-app: core xcodegen ## Юнит-тесты Swift
	$(XCODEBUILD) -configuration Debug -quiet test

lint-swift: ## swift format и SwiftLint
	swift format lint --recursive --strict --configuration .swift-format \
		$(APP_DIR)/Sources $(APP_DIR)/Tests
	swiftlint lint --strict --config .swiftlint.yml

lint: lint-core lint-swift ## Все линтеры

test: test-core test-app ## Все тесты

ci-core: lint-core test-core ## Проверки Go-ядра (как в CI)

ci-app: lint-swift app-build ## Сборка и тесты приложения (как в CI)
	$(XCODEBUILD) -configuration Debug -quiet test

clean: ## Удалить артефакты сборки
	rm -rf $(CORE_DIR)/bin $(DERIVED_DATA) $(XCODE_PROJECT)
