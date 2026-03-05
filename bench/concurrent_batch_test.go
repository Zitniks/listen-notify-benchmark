package bench

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// runConcurrentWrites выполняет фиксированное количество операций записи в несколько горутин
// и возвращает общую длительность. Используется и с включённым, и с выключенным триггером.
func runConcurrentWrites(b *testing.B, ctx context.Context, writers int, totalOps int) time.Duration {
	if _, err := dbPool.Exec(ctx, `TRUNCATE TABLE dictionary`); err != nil {
		b.Fatalf("truncate dictionary: %v", err)
	}

	opsPerWriter := totalOps / writers

	start := time.Now()
	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		errCount int
	)

	wg.Add(writers)
	for w := 0; w < writers; w++ {
		go func(wid int) {
			defer wg.Done()
			for i := 0; i < opsPerWriter; i++ {
				if _, err := dbPool.Exec(
					ctx,
					`INSERT INTO dictionary(key, value) VALUES ($1, $2)`,
					fmt.Sprintf("conc-%d-%d", wid, i),
					fmt.Sprintf("value-%d-%d", wid, i),
				); err != nil {
					errMu.Lock()
					errCount++
					errMu.Unlock()
				}
			}
		}(w)
	}

	wg.Wait()
	duration := time.Since(start)
	throughput := float64(totalOps) / duration.Seconds()

	b.ReportMetric(throughput, "ops/sec")
	b.Logf("writers=%d, totalOps=%d, duration=%s, throughput=%.0f ops/sec, errors=%d",
		writers, totalOps, duration, throughput, errCount)

	return duration
}

// BenchmarkConcurrentWritesWithAndWithoutTrigger сравнивает конкурентные записи
// с включённым триггером и без него в одном выводе.
//
// Это отвечает на вопрос: насколько LISTEN/NOTIFY-триггер замедляет записи под нагрузкой.
func BenchmarkConcurrentWritesWithAndWithoutTrigger(b *testing.B) {
	cases := []int{1, 5, 10, 20, 50}
	const totalOps = 50_000

	for _, writers := range cases {
		writers := writers

		b.Run(fmt.Sprintf("writers=%d/with_trigger", writers), func(b *testing.B) {
			ctx := context.Background()

			// Включаем триггер (по идее он и так включён, но делаем явно).
			if _, err := dbPool.Exec(ctx, `ALTER TABLE dictionary ENABLE TRIGGER dictionary_notify_trg`); err != nil {
				b.Fatalf("enable trigger: %v", err)
			}

			for i := 0; i < b.N; i++ {
				_ = runConcurrentWrites(b, ctx, writers, totalOps)
			}
		})

		b.Run(fmt.Sprintf("writers=%d/without_trigger", writers), func(b *testing.B) {
			ctx := context.Background()

			if _, err := dbPool.Exec(ctx, `ALTER TABLE dictionary DISABLE TRIGGER dictionary_notify_trg`); err != nil {
				b.Fatalf("disable trigger: %v", err)
			}
			defer func() {
				_, _ = dbPool.Exec(ctx, `ALTER TABLE dictionary ENABLE TRIGGER dictionary_notify_trg`)
			}()

			for i := 0; i < b.N; i++ {
				_ = runConcurrentWrites(b, ctx, writers, totalOps)
			}
		})
	}
}

