package db

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	migratesqlite "github.com/golang-migrate/migrate/v4/database/sqlite"
	_ "modernc.org/sqlite"
)

// migrationsFS хранит SQL-файлы миграций внутри исполняемого файла.
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

// applyMigrations применяет все ещё не выполненные миграции к базе по dbPath.
// Отдельный пул соединений используется только на время обновления схемы.
func applyMigrations(dbPath string) error {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	// Предоставляем мигратору доступ к встроенным файлам как к источнику миграций.
	source, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		return err
	}
	defer source.Close()

	// Адаптируем пул SQL-соединений к интерфейсу драйвера мигратора.
	driver, err := migratesqlite.WithInstance(
		db,
		&migratesqlite.Config{},
	)
	if err != nil {
		return err
	}

	// Связываем источник SQL-файлов с базой, которую нужно обновить.
	m, err := migrate.NewWithInstance(
		"iofs",
		source,
		"sqlite",
		driver,
	)
	if err != nil {
		return err
	}
	defer m.Close()

	// Применяем все новые миграции в порядке их версий.
	err = m.Up()

	// ErrNoChange означает, что схема уже актуальна, и не считается ошибкой.
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migration failed: %w", err)
	}

	return nil
}
