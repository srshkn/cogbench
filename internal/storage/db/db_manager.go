package db

import (
	"context"

	"database/sql"

	"cogbench/internal/generated/db"

	genDB "cogbench/internal/generated/db"
)

// manager объединяет пул соединений с базой и сгенерированные sqlc-запросы.
type manager struct {
	*sql.DB
	*db.Queries
}

// NewManager открывает базу по стандартному пути приложения и создаёт менеджер запросов.
func NewManager() (*manager, error) {
	dbPath, err := defaultPath()
	if err != nil {
		return nil, err
	}

	pool, err := open(dbPath)
	if err != nil {
		return nil, err
	}

	return &manager{
		DB:      pool,
		Queries: genDB.New(pool),
	}, nil
}

// Transaction выполняет fn в одной транзакции: при успехе фиксирует изменения,
// при ошибке откатывает их. Внутри fn следует использовать переданный q,
// чтобы все запросы выполнялись в этой транзакции.
func (m *manager) Transaction(
	ctx context.Context,
	fn func(q *db.Queries) error,
) error {

	tx, err := m.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	// Откат освобождает ресурсы при ошибке или панике; после Commit он безопасен.
	defer tx.Rollback()

	if err := fn(m.WithTx(tx)); err != nil {
		return err
	}

	return tx.Commit()
}
