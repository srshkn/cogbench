package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	_ "modernc.org/sqlite"
)

// defaultPath возвращает путь к cogbench.db в каталоге данных текущего пользователя
// с учётом операционной системы. Сам каталог здесь не создаётся.
func defaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home directory: %w", err)
	}

	var dataDir string

	switch runtime.GOOS {
	case "darwin":
		dataDir = filepath.Join(
			home,
			"Library",
			"Application Support",
			"CogBench",
		)

	case "windows":
		// Если LOCALAPPDATA не задан, используем стандартный путь внутри профиля.
		base := os.Getenv("LOCALAPPDATA")

		if base == "" {
			base = filepath.Join(home, "AppData", "Local")
		}

		dataDir = filepath.Join(base, "CogBench")

	case "linux":
		base := os.Getenv("XDG_DATA_HOME")

		// Каталог XDG должен быть абсолютным; иначе используем ~/.local/share.
		if base == "" || !filepath.IsAbs(base) {
			base = filepath.Join(home, ".local", "share")
		}

		dataDir = filepath.Join(base, "cogbench")

	default:
		return "", fmt.Errorf(
			"unsupported operating system: %s",
			runtime.GOOS,
		)
	}

	return filepath.Join(dataDir, "cogbench.db"), nil
}

// open подготавливает каталог и схему базы, затем открывает пул для приложения
// с включённой проверкой внешних ключей. Закрывать возвращённый пул должен вызывающий код.
func open(dbPath string) (*sql.DB, error) {
	// Создаём каталог базы с правами доступа только для владельца.
	dir := filepath.Dir(dbPath)

	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}

	// Обновляем схему до того, как приложение начнёт выполнять запросы.
	if err := applyMigrations(dbPath); err != nil {
		return nil, err
	}

	// Создаём основной пул соединений после успешного применения миграций.
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	// Ограничиваем пул одним соединением, чтобы запросы выполнялись последовательно.
	db.SetMaxOpenConns(1)

	// SQLite требует явно включить проверку внешних ключей для соединения.
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}
