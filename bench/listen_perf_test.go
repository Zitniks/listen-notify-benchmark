package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/yourusername/listen-notify-benchmark/internal/cache"
	"github.com/yourusername/listen-notify-benchmark/internal/listener"
	"github.com/yourusername/listen-notify-benchmark/internal/models"
)

// BenchmarkListenerLatency измеряет задержку от записи до получения уведомления.
func BenchmarkListenerLatency(b *testing.B) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c := cache.New()
	_ = listener.New(listenerConn, "dictionary_updates", c)

	// Подписываемся на канал уведомлений.
	if _, err := listenerConn.Exec(ctx, "LISTEN dictionary_updates"); err != nil {
		b.Fatalf("listen dictionary_updates: %v", err)
	}

	var (
		latenciesMu sync.Mutex
		latencies   []time.Duration
	)

	// карта отправленных времен по id
	var sendTimes sync.Map

	// локальный слушатель, который, помимо обновления кэша, пишет latency в массив
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			notification, err := listenerConn.WaitForNotification(ctx)
			if err != nil {
				return
			}

			var entry models.DictionaryEntry
			if err := json.Unmarshal([]byte(notification.Payload), &entry); err != nil {
				continue
			}

			c.Set(entry)

			if v, ok := sendTimes.Load(entry.ID); ok {
				start := v.(time.Time)
				latency := time.Since(start)
				latenciesMu.Lock()
				latencies = append(latencies, latency)
				latenciesMu.Unlock()
				sendTimes.Delete(entry.ID)
			}
		}
	}()

	// Чистим таблицу, чтобы не ловить уникальные конфликты по key.
	if _, err := dbPool.Exec(ctx, `TRUNCATE TABLE dictionary`); err != nil {
		b.Fatalf("truncate dictionary: %v", err)
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		var id int64
		now := time.Now()
		if err := dbPool.QueryRow(ctx, `INSERT INTO dictionary(key, value) VALUES ($1, $2) RETURNING id`,
			fmt.Sprintf("key-%d", i),
			fmt.Sprintf("value-%d", i),
		).Scan(&id); err != nil {
			b.Fatalf("insert: %v", err)
		}
		sendTimes.Store(id, now)
	}

	cancel()

	latenciesMu.Lock()
	defer latenciesMu.Unlock()

	if len(latencies) == 0 {
		b.Log("no latencies recorded")
		return
	}

	var sum, min, max time.Duration
	min = latencies[0]
	max = latencies[0]
	for _, l := range latencies {
		sum += l
		if l < min {
			min = l
		}
		if l > max {
			max = l
		}
	}
	avg := sum / time.Duration(len(latencies))

	b.Logf("Avg latency: %s", avg)
	b.Logf("Min latency: %s", min)
	b.Logf("Max latency: %s", max)
	b.Logf("Received: %d/%d (%.2f%% delivery)", len(latencies), b.N, float64(len(latencies))/float64(b.N)*100)
}

