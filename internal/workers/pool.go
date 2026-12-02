package workers

import (
	"context"
	"fmt"

	"golang.org/x/sync/errgroup"
)

// pool запускает обработчик параллельно в заданном числе горутин.
type pool struct {
	workers int
}

// NewPool создаёт пул с положительным числом воркеров.
// При размере меньше единицы возвращает ошибку.
func NewPool(workers int) (*pool, error) {
	if workers < 1 {
		return nil, fmt.Errorf("invalid pool size: %d", workers)
	}

	return &pool{
		workers: workers,
	}, nil
}

// Run вызывает handler один раз в каждом воркере и ждёт завершения всех вызовов.
// Первая ошибка отменяет общий контекст и возвращается после завершения воркеров.
// Обработчик должен самостоятельно реагировать на отмену контекста.
func (p *pool) Run(
	ctx context.Context,
	handler func(ctx context.Context) error,
) error {
	// Производный контекст отменяется при первой ошибке или отмене исходного ctx.
	group, ctx := errgroup.WithContext(ctx)
	for i := 0; i < p.workers; i++ {
		group.Go(
			func() error {
				return handler(ctx)
			},
		)
	}
	// Wait дожидается всех воркеров, даже если один из них уже вернул ошибку.
	return group.Wait()
}
