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
