package bench

import (
	"context"
	"fmt"
	"testing"
)

// runWriteBenchmark выполняет серию INSERT'ов в dictionary и меряет чистую стоимость записи.
func runWriteBenchmark(b *testing.B, ctx context.Context) {
	if _, err := dbPool.Exec(ctx, `TRUNCATE TABLE dictionary`); err != nil {
		b.Fatalf("truncate dictionary: %v", err)
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := dbPool.Exec(
			ctx,
			`INSERT INTO dictionary(key, value) VALUES ($1, $2)`,
			fmt.Sprintf("write-%d", i),
			fmt.Sprintf("value-%d", i),
		); err != nil {
			b.Fatalf("insert: %v", err)
		}
	}
}

// BenchmarkWritesWithTriggers измеряет стоимость записи при включённом триггере LISTEN/NOTIFY.
func BenchmarkWritesWithTriggers(b *testing.B) {
	ctx := context.Background()

	if _, err := dbPool.Exec(ctx, `ALTER TABLE dictionary ENABLE TRIGGER dictionary_notify_trg`); err != nil {
		b.Fatalf("enable trigger: %v", err)
	}

	runWriteBenchmark(b, ctx)
}

// BenchmarkWritesWithoutTriggers измеряет стоимость записи при выключенном триггере.
func BenchmarkWritesWithoutTriggers(b *testing.B) {
	ctx := context.Background()

	if _, err := dbPool.Exec(ctx, `ALTER TABLE dictionary DISABLE TRIGGER dictionary_notify_trg`); err != nil {
		b.Fatalf("disable trigger: %v", err)
	}
	// В конце вернём триггер в исходное состояние, чтобы не ломать другие тесты/бенчи.
	defer func() {
		_, _ = dbPool.Exec(ctx, `ALTER TABLE dictionary ENABLE TRIGGER dictionary_notify_trg`)
	}()

	runWriteBenchmark(b, ctx)
}

