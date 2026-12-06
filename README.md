# cogbench

установка Linux/macOS

```
curl -fsSL https://raw.githubusercontent.com/srshkn/cogbench/main/scripts/install.sh | sh
```

установка windows

```
irm https://raw.githubusercontent.com/srshkn/cogbench/main/scripts/install.ps1 | iex
```

Установщики используют последний стабильный GitHub Release. Релиз с тегом
`v<версия>` должен содержать `checksums.txt` с SHA-256 и архивы
`cog_<версия>_<linux|darwin>_<amd64|arm64>.tar.gz` с файлом `cog` в корне
или `cog_<версия>_windows_<amd64|arm64>.zip` с `cog.exe` в корне.
Файл устанавливается в `~/.local/bin`. После установки откройте новый терминал
и выполните `cog --help`.

Удаление из локальной копии репозитория:

```sh
sh scripts/uninstall.sh
# Также удалить данные приложения, включая базу результатов:
sh scripts/uninstall.sh --purge
```

```powershell
.\scripts\uninstall.ps1
# Также удалить данные приложения, включая базу результатов:
.\scripts\uninstall.ps1 -Purge
```

При удалении общий каталог `~/.local/bin` остаётся в `PATH`, поскольку
его могут использовать другие программы.

### Мониторинг запросов эксперимента

`cog eval` записывает события запросов к модели в JSON Lines (одно событие на строку):

- macOS: `~/Library/Logs/CogBench/cogbench.jsonl`
- Linux: `$XDG_STATE_HOME/cogbench/cogbench.jsonl`, по умолчанию `~/.local/state/cogbench/cogbench.jsonl`
- Windows: `%LOCALAPPDATA%/CogBench/Logs/cogbench.jsonl`

События `inference.started`, `inference.completed` и `inference.failed` содержат время, идентификаторы эксперимента и задания, номер попытки и модель. Начальное событие содержит параметры генерации без системной инструкции; итоговое — длительность в миллисекундах, HTTP-статус и, если Ollama их вернула, число токенов и внутренние длительности в наносекундах. Событие ошибки содержит её категорию. Тексты prompt, системной инструкции и ответа в журнал не записываются. Ошибка записи журнала останавливает эксперимент.

Файл можно передать внешнему сборщику JSONL, например Grafana Alloy. Ротация и срок хранения настраиваются средствами этого сборщика или операционной системы. Команда `run` в этот журнал не пишет.
