package bench

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sync"
	"testing"
	"time"
)

// profileWorkload запускает конкурентную нагрузку на dictionary и слушатель LISTEN/NOTIFY
// на заданное время. Используется как для простого замера ресурсов, так и для pprof.
func profileWorkload(t *testing.T, duration time.Duration, writers int) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()

	// Запускаем слушателя уведомлений, чтобы была реальная нагрузка на LISTEN/NOTIFY.
	go func() {
		if _, err := listenerConn.Exec(ctx, "LISTEN dictionary_updates"); err != nil {
			t.Logf("listen error: %v", err)
			return
		}
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			if _, err := listenerConn.WaitForNotification(ctx); err != nil {
				return
			}
		}
	}()

	// Очищаем таблицу перед запуском.
	if _, err := dbPool.Exec(ctx, `TRUNCATE TABLE dictionary`); err != nil {
		t.Fatalf("truncate dictionary: %v", err)
	}

	const opsPerWriter = 10_000

	var wg sync.WaitGroup
	wg.Add(writers)
	for w := 0; w < writers; w++ {
		go func(wid int) {
			defer wg.Done()
			for i := 0; i < opsPerWriter; i++ {
				select {
				case <-ctx.Done():
					return
				default:
				}
				if _, err := dbPool.Exec(
					ctx,
					`INSERT INTO dictionary(key, value) VALUES ($1, $2)`,
					wid*opsPerWriter+i,
					time.Now().UnixNano(),
				); err != nil {
					// Для нагрузочного теста логируем, но не падаем.
					t.Logf("insert error: %v", err)
					return
				}
			}
		}(w)
	}

	wg.Wait()
}

// TestCPUImpact — сравнивает использование ресурсов до и после реальной нагрузки (слушатель + писатели).
func TestCPUImpact(t *testing.T) {
	var mStart, mEnd runtime.MemStats

	runtime.ReadMemStats(&mStart)
	gStart := runtime.NumGoroutine()

	// Профиль "умеренной" нагрузки: 10 писателей, 10 секунд.
	profileWorkload(t, 10*time.Second, 10)

	runtime.ReadMemStats(&mEnd)
	gEnd := runtime.NumGoroutine()

	t.Logf("Memory before: %d KB, after: %d KB (delta: %d KB)",
		mStart.Alloc/1024, mEnd.Alloc/1024, int64(mEnd.Alloc-mStart.Alloc)/1024)
	t.Logf("Goroutines before: %d, after: %d (delta: %d)", gStart, gEnd, gEnd-gStart)
}

// TestCPUProfileUnderLoad — запускает pprof-профилирование CPU и памяти под нагрузкой
// и сохраняет отчёты в каталоге reports/.
func TestCPUProfileUnderLoad(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping pprof test in short mode")
	}

	if err := os.MkdirAll("reports", 0o755); err != nil {
		t.Fatalf("mkdir reports: %v", err)
	}

	ts := time.Now().Format("20060102_150405")

	cpuPath := filepath.Join("reports", "cpu_profile_"+ts+".pprof")
	heapPath := filepath.Join("reports", "heap_profile_"+ts+".pprof")

	cpuFile, err := os.Create(cpuPath)
	if err != nil {
		t.Fatalf("create cpu profile: %v", err)
	}
	defer cpuFile.Close()

	if err := pprof.StartCPUProfile(cpuFile); err != nil {
		t.Fatalf("start cpu profile: %v", err)
	}

	// Нагрузка: 20 писателей, 15 секунд.
	profileWorkload(t, 15*time.Second, 20)

	pprof.StopCPUProfile()

	heapFile, err := os.Create(heapPath)
	if err != nil {
		t.Fatalf("create heap profile: %v", err)
	}
	defer heapFile.Close()

	if err := pprof.WriteHeapProfile(heapFile); err != nil {
		t.Fatalf("write heap profile: %v", err)
	}

	t.Logf("CPU profile saved to %s", cpuPath)
	t.Logf("Heap profile saved to %s", heapPath)
}

