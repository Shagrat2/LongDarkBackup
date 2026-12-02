# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Описание проекта

LongDarkBackup — кроссплатформенное Go-приложение для автоматического резервного копирования сохранений игры "The Long Dark". Работает как фоновый процесс (Windows Service / systray), каждые 5 секунд проверяет изменения в файлах сохранений, создаёт бэкапы и предоставляет веб-интерфейс (EN/RU) для просмотра, редактирования и восстановления.

## Сборка и релиз

```bash
# Текущая платформа
go build -o LongDarkBackup ./app/

# Релиз всех платформ (Windows zip, macOS dmg, Linux zip)
./release.sh v1.0.0

# Релиз + публикация на GitHub
./release.sh v1.0.0 --publish
```

Linux собирается через Docker (`Dockerfile.linux`) — требуется для GTK/systray.
macOS собирается как .app бандл внутри .dmg с ad-hoc подписью.
Тесты: `go test ./app/` (конфиг, сканирование, редактор сохранений, инвентарь, страницы). VS Code tasks в `.vscode/tasks.json`: build, release, release + publish.

## Архитектура

Весь код в пакете `main` в директории `app/`. Платформо-зависимая логика разделена через build-теги в именах файлов (`_win`, `_nix`). Статические ресурсы в `app/web/`.

WASM-сборка не поддерживается — приложение работает только в SSR-режиме через go-app/v10.

### Основной цикл

`app/main.go` → `kardianos/service` (Windows Service) + `mainthread` → запуск systray + HTTP-сервер на `localhost:45192` + фоновое сканирование.

### Ключевые модули

| Файл | Назначение |
|------|-----------|
| `app/main.go` | Точка входа, сервис, systray, пути; при старте — форсированный скан и загрузка состояния |
| `app/config.go` | Файл конфигурации (JSON), потокобезопасный доступ к папке бэкапов |
| `app/settings.go` | Страница `/settings` — изменение папки бэкапов через веб-интерфейс |
| `app/scan.go` | Скан изменений: при старте и каждые 5 сек; ожидание записи, дедуп по sha256, бэкап только изменившихся файлов |
| `app/scanstate.go` | `state.json` — сохранение списка файлов и хешей для сравнения при старте |
| `app/fileList.go` | Отслеживание файлов (путь, mtime, hash) |
| `app/cache.go` | Парсинг сохранений: LZF → JSON → метаданные, скриншот, аффекты, инвентарь; кэш `info.json` с версией |
| `app/edit.go` | Редактор сохранения: condition/голод/жажда/усталость/замерзание, аффекты, день/время; безопасная запись |
| `app/inventory.go` | Каталог предметов: категории, имена, иконки, единицы измерения |
| `app/inventory_edit.go` | Правка инвентаря: добавление/удаление, вес/объём/калории, оружие, вода |
| `app/itemNames.go` | Данные: русские имена предметов |
| `app/itemIcons.go` | Данные: иконки предметов (base64) |
| `app/templates.go` | Общие HTML-шаблоны (`edit-number`, i18n-функции) |
| `app/app.go` | HTTP-сервер, маршруты, middleware (lang, noETag), встроенные ресурсы |
| `app/appList.go` | Главная: группировка по сохранению/дате, удаление (go-app SSR) |
| `app/appDetail.go` | Детальная страница и модальный редактор (html/template) |
| `app/delete.go` | Удаление бэкапов: `POST /delete/`, защита от path traversal и `_internal` |
| `app/version.go` | Версия данных + `/api/backups/version` для авто-обновления списка |
| `app/restore.go` | HTTP-обработчик `/restore/{id}` — восстановление из бэкапа |
| `app/i18n.go` | Мультиязычность: переводы EN/RU, определение языка, функция `T()` |
| `app/lockFile_win.go` | Блокировка файлов: Windows (LockFileEx) |
| `app/lockFile_nix.go` | Блокировка файлов: Unix (flock) |
| `app/systray_other.go` | System tray: darwin + windows (CGO, getlantern/systray) |
| `app/systray_linux.go` | System tray: linux (CGO, getlantern/systray через Docker) |
| `app/statFIle.go` | `//go:embed` — встраивание favicon и CSS в бинарник |

### Старт и сканирование

При запуске приложение форсирует скан: загружает `state.json` (пути + mtime + sha256, `app/scanstate.go`), сравнивает и бэкапит только изменившиеся **по содержимому** файлы. Перезапись с тем же содержимым (игра пишет файлы при запуске/выходе) не создаёт дубль. Далее скан идёт каждые 5 секунд. Новый бэкап увеличивает `dataVersion`, и открытая главная страница сама перезагружается через `/api/backups/version` (`app/version.go`).

### Редактор сохранений

`/save/{id}` (`app/appDetail.go`) содержит модальный редактор (`app/edit.go`, `app/inventory.go`, `app/inventory_edit.go`):
- вкладки «Параметры» (condition, голод/калории, жажда, усталость, замерзание, аффекты), «Время» (день/час), «Инвентарь» (удалить/добавить, количество/«копий», вес/литры, починка объёма, «горячий/остыл» у еды);
- перед правкой создаются снапшоты в скрытой `<backup>/_internal/` (live-файлы и pristine-копия), затем правка применяется к live — игра должна быть закрыта;
- переписываются только затронутые суб-объекты; нетронутые `Infinity/NaN` и форматирование сохраняются;
- ограничения per-save: максимум condition ниже 100 при обморожении/ожогах/паразитах (Misery), максимум калорий 1500 при активном Sour Stomach (иначе 2500).

### Удаление и автообновление

`app/appList.go` рисует «×» у карточки, дня и сохранения (с подтверждением). `app/delete.go` (`POST /delete/`, same-origin) принимает список папок, отклоняет `..`, разделители и `_`-префикс (включая `_internal`). Список обновляется сам по опросу `/api/backups/version`.

### Релизная сборка

| Файл | Назначение |
|------|-----------|
| `release.sh` | Сборка всех платформ + публикация GitHub release |
| `Dockerfile.linux` | Docker-образ для сборки Linux (golang + GTK + ayatana-appindicator) |
| `pkg/macos/Info.plist` | .app бандл: CFBundle, LSUIElement=true (без Dock-иконки) |
| `pkg/macos/icon.icns` | Иконка macOS .app |

### i18n (мультиязычность)

- `app/i18n.go` — все строки перевода, функция `T(key)`, определение языка из cookie/Accept-Language
- Язык хранится в глобальной переменной `currentLang` (безопасно для однопользовательского localhost)
- Переключатель RU/EN на каждой странице, язык сохраняется в cookie (1 год) + localStorage
- `langMiddleware` в `app/app.go` устанавливает язык до рендеринга

### go-app SSR без WASM

go-app/v10 используется только в SSR-режиме. WASM отключён:
- `/web/app.wasm` возвращает 404
- Загрузочный экран go-app скрыт через CSS (`#app-wasm-loader{display:none}`)
- `noETag` middleware убирает `If-None-Match` для корректного переключения языка

### Формат сохранений The Long Dark

Файлы `sandbox*` содержат LZF-сжатый JSON с вложенными JSON-строками в `m_Dict["info"]` (статистика) и `m_Dict["screenshot"]` (base64 JPEG). Глобальные данные (болезни, голод) в `m_Dict["global"]`. Редактор (`app/edit.go`) меняет только конкретные суб-объекты в `m_Dict["global"]`/`info`, не пересобирая остальное; описание полей и правил — в `doc/save-structure.md`.

### Настройки и переменные окружения

Приоритет: файл конфигурации → переменные окружения → платформенные значения по умолчанию (`ResolveFolder` в `app/config.go`).

- `LDB_DATA_DIR` — переопределяет путь к сохранениям игры
- `LDB_BACKUP_DIR` — переопределяет путь к резервным копиям

Файл конфигурации (`app/config.go`): `os.UserConfigDir()/LongDarkBackup/config.json` (Windows `%AppData%`, Linux `~/.config`, macOS `~/Library/Application Support`). Поля: `data_dir`, `backup_dir`. Папка бэкапов настраивается через веб-страницу `/settings` (`app/settings.go`), путь сохраняется в конфиг и применяется без перезапуска (`SetBackupFolder`/`GetBackupFolder` под мьютексом).

Стандартные пути: Windows — `%APPDATA%/Hinterland/TheLongDark/Survival`, Linux/macOS — `~/.local/share/Hinterland/TheLongDark/Survival`. Бэкапы: `~/Documents/LongDarkBackup`.

### Ключевые зависимости

- `go-app/v10` — PWA-фреймворк (SSR-режим, без WASM)
- `kardianos/service` — запуск как Windows Service
- `getlantern/systray` — иконка в системном трее (CGO на Linux/macOS)
- `zhuyie/golzf` — LZF декомпрессия сохранений
