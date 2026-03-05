package listener

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v4"

	"github.com/yourusername/listen-notify-benchmark/internal/cache"
	"github.com/yourusername/listen-notify-benchmark/internal/models"
)

// Listener оборачивает отдельное соединение LISTEN и обновляет кэш.
type Listener struct {
	conn    *pgx.Conn
	channel string
	cache   *cache.Cache
}

func New(conn *pgx.Conn, channel string, c *cache.Cache) *Listener {
	return &Listener{
		conn:    conn,
		channel: channel,
		cache:   c,
	}
}

// Start запускает бесконечный цикл ожидания уведомлений.
// Вызывать в отдельной горутине.
func (l *Listener) Start(ctx context.Context) error {
	if _, err := l.conn.Exec(ctx, "LISTEN "+l.channel); err != nil {
		return fmt.Errorf("listen %s: %w", l.channel, err)
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		notification, err := l.conn.WaitForNotification(ctx)
		if err != nil {
			return fmt.Errorf("wait for notification: %w", err)
		}

		var entry models.DictionaryEntry
		if err := json.Unmarshal([]byte(notification.Payload), &entry); err != nil {
			// В тестовом бенчмарке можно просто продолжить.
			continue
		}

		// Если UpdatedAt пустой, проставим текущее время, чтобы кэш всегда имел значение.
		if entry.UpdatedAt.IsZero() {
			entry.UpdatedAt = time.Now()
		}

		l.cache.Set(entry)
	}
}

