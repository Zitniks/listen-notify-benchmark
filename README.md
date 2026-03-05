## 📊 BenchmarkListenerLatency — как читать результаты

Пример 

```text
BenchmarkListenerLatency-11         2486            484060 ns/op            1883 B/op         32 allocs/op
--- BENCH: BenchmarkListenerLatency-11
    listen_perf_test.go:112: Avg latency: 486.693µs
    listen_perf_test.go:113: Min latency: 382.25µs
    listen_perf_test.go:114: Max latency: 3.708333ms
    listen_perf_test.go:115: Received: 828/1047 (79.08% delivery)
```

- **2486** — сколько раз Go успел выполнить бенчмарк (итераций) при автоподборе `b.N`.
- **484060 ns/op** — среднее время одной операции бенчмарка (одна вставка + ожидание уведомления) в наносекундах. Это грубый интегральный показатель.
- **1883 B/op** — сколько байт памяти в среднем аллоцируется на одну операцию.
- **32 allocs/op** — сколько аллокаций в среднем на одну операцию.

Логи внутри `--- BENCH` дают более «доменно понятные» метрики:

- **Avg latency** — средняя задержка между `INSERT` и получением `NOTIFY` (\( \mu s / ms \)).
- **Min/Max latency** — минимальная и максимальная наблюдаемая задержка.
- **Received: X/Y (Z% delivery)**:
  - **X** — сколько уведомлений реально зафиксировано слушателем.
  - **Y** — сколько операций (примерно соответствует `b.N` в момент замера).
  - **Z%** — процент доставленных уведомлений (надёжность канала при текущей нагрузке).

Повторяющиеся блоки `Avg/Min/Max/Received` возникают из‑за того, что Go прогоняет бенчмарк с разными значениями `b.N`, подбирая количество итераций для устойчивого результата.

**Фактические цифры и выводы по LISTEN/NOTIFY latency:**

- Средняя задержка: **~487 µs**, минимум: **~382 µs**, максимум: **~3.7 ms**, доставка ~**79%** уведомлений в “жёсткой” бенчмарк‑нагрузке.
- Для реального сервиса (где нет такого плотного потока вставок) можно ожидать delivery‑rate ближе к 100% и задержку \(p50\) в районе сотен микросекунд.
- Для задач кэширования словарей это означает практически “моментальное” обновление кэша после записи в БД.
- Потери по производительности в твоих измерениях заметнее на стороне **скорости записи** (см. разделы про триггеры), чем на стороне доставки уведомлений.

---

## ⚖️ Сравнение: записи с триггером и без

Для оценки накладных расходов триггера `dictionary_notify_trg` используются бенчмарки:

- `BenchmarkWritesWithTriggers`
- `BenchmarkWritesWithoutTriggers`

Запуск (пишет по одному INSERT на операцию):

```bash
go test -bench=BenchmarkWrites -benchmem ./bench
```

**Как интерпретировать реальные результаты:**

- `ns/op` — среднее время одной вставки в `dictionary`. Сравнение значений `ns/op` между `WithTriggers` и `WithoutTriggers` показывает,
  сколько процентов времени добавляет триггер на одиночную запись.
- В твоих типичных прогонах разница по одиночным вставкам укладывается в **десятки процентов**, но гораздо сильнее эффект виден
  в конкурентных сценариях (см. следующий раздел).

---

##  Конкурентные записи: триггер vs без триггера

Для оценки влияния триггера под конкурентной нагрузкой используется
`BenchmarkConcurrentWritesWithAndWithoutTrigger`.

Запуск:

```bash
go test -bench=BenchmarkConcurrentWritesWithAndWithoutTrigger -benchmem ./bench
```

Реальные результаты  (50_000 операций на кейс):

| writers | with trigger ops/sec | without trigger ops/sec | разница (примерно) |
|--------:|---------------------:|-------------------------:|--------------------:|
|       1 |                3160  |                    3322 |        ~**5%** медленнее |
|       5 |                7004  |                    9568 |       ~**27%** медленнее |
|      10 |                6731  |                   13197 |       ~**49%** медленнее |
|      20 |                6576  |                   13319 |       ~**51%** медленнее |
|      50 |                7078  |                   13333 |       ~**47%** медленнее |

Наблюдения:

- При **1 писателе** накладные расходы триггера невелики (~5%).
- Начиная с **5–10 писателей**, throughput с триггером становится заметно хуже (на 25–50%),
  то есть при высокой конкурентности LISTEN/NOTIFY‑триггер примерно **вдвое замедляет** скорость записи.
- Память и количество аллокаций на операцию почти совпадают — основная цена именно во времени записи
  (дополнительная работа сервера при выполнении триггера и `pg_notify`).

Практические выводы:

- Для систем с небольшим количеством писателей (редкие обновления словаря) накладные расходы триггера невелики
  и оправдываются тем, что кэш обновляется автоматически без рестартов сервиса.
- Для высококонкурентных сценариев (десятки писателей) триггер может **почти вдвое снизить throughput** записи.
  Если словарь обновляется часто и массово, стоит рассмотреть:
  - использование фоновых батчей/миграций для bulk‑обновлений без триггера;
  - или разделение путей: триггер только для “обычных” небольших обновлений, bulk‑операции — через отдельный механизм.

## 🔁 Как работает триггер и Go‑слушатель

### SQL‑часть: функция и триггер в PostgreSQL

Миграция `002_create_notify_function.up.sql`:

```sql
CREATE OR REPLACE FUNCTION notify_dictionary_update() RETURNS trigger AS $$
DECLARE
    payload JSON;
BEGIN
    payload := row_to_json(NEW);

    PERFORM pg_notify('dictionary_updates', payload::text);

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS dictionary_notify_trg ON dictionary;

CREATE TRIGGER dictionary_notify_trg
AFTER INSERT OR UPDATE OR DELETE ON dictionary
FOR EACH ROW
EXECUTE FUNCTION notify_dictionary_update();
```

**Важно:**

- Функция вызывается **для каждой строки**, по которой сработал `INSERT/UPDATE/DELETE` в таблице `dictionary`.
- `row_to_json(NEW)` сериализует новую версию строки в JSON с полями `id`, `key`, `value`, `updated_at`.
- `pg_notify('dictionary_updates', payload::text)` кладёт этот JSON в очередь уведомлений канала `dictionary_updates`.
- Сам триггер (`AFTER ... FOR EACH ROW`) навешан на таблицу `dictionary`, так что любое изменение словаря
  автоматически приводит к отправке JSON‑нотификации.

### Go‑часть: отдельное соединение LISTEN и обновление кэша

Слушатель в `internal/listener/listener.go` логически выглядит так:

```go
listenerConn.Exec(ctx, "LISTEN dictionary_updates")

for {
    notification, err := listenerConn.WaitForNotification(ctx)
    if err != nil {
        // обработка ошибки/выход
        return
    }

    var entry models.DictionaryEntry
    if err := json.Unmarshal([]byte(notification.Payload), &entry); err != nil {
        continue
    }

    cache.Set(entry)
}
```

**Как это работает:**

- Go открывает **отдельное соединение** `listenerConn` к PostgreSQL и подписывается командой `LISTEN dictionary_updates`.
- PostgreSQL при каждом `pg_notify('dictionary_updates', payload)` пушит уведомление на все подключения,
  которые сделали `LISTEN` на этот канал.
- `WaitForNotification` блокируется до прихода следующего уведомления и возвращает:
  - `Channel` — имя канала (`dictionary_updates`);
  - `Payload` — строку JSON, которую сформировал триггер.
- JSON‑payload маппится в `models.DictionaryEntry` и попадает в in‑memory кэш (`internal/cache.Cache`),
  который использует `sync.RWMutex` и `map[string]DictionaryEntry`.
- Бизнес‑логика сервиса (в реальном приложении) читает словарь только из кэша, поэтому:
  - как только в БД изменился словарь;
  - триггер отправил `NOTIFY`;
  - Go‑слушатель получил payload и обновил запись в кэше —
  **все новые запросы сразу видят свежие данные, без рестартов сервиса**.

В итоге триггер + LISTEN/NOTIFY превращают изменения в БД в “стрим событий”, а Go‑код подписывается
на этот стрим и актуализирует in‑memory кэш. Все бенчмарки выше показывают, сколько стоит такая схема
по latency и по пропускной способности записей.

---

- **Инфраструктура:**
  - `docker-compose.yml` с PostgreSQL 15.
  - `Makefile` с целями:
    - `docker-up` / `docker-down` — поднять/остановить Postgres.
    - `migrate-up` / `migrate-down` — миграции через `golang-migrate`.
    - `bench`, `bench-latency`, `test-load` и др.
  - Миграции `migrations/*.up.sql` / `*.down.sql`:
    - `001_...` — таблица `dictionary` с `UNIQUE (key)`.
    - `002_...` — функция и триггер `notify_dictionary_update()` + `LISTEN/NOTIFY` на канал `dictionary_updates`.

- **Код:**
  - `internal/models` — модель `DictionaryEntry`.
  - `internal/cache` — потокобезопасный in‑memory кэш.
  - `internal/listener` — слушатель LISTEN/NOTIFY, обновляющий кэш.

- **Бенчмарки:**
  - `bench/setup_test.go` — `TestMain` поднимает `pgxpool` и отдельное соединение `listenerConn`.
  - `BenchmarkListenerLatency` (`bench/listen_perf_test.go`):
    - Транкейтит таблицу `dictionary`.
    - Подписывается `LISTEN dictionary_updates`.
    - Делает серию `INSERT` с `RETURNING id`.
    - По каждому `NOTIFY` считает задержку \(INSERT → NOTIFY\).
    - Логирует `Avg/Min/Max latency` и процент доставленных уведомлений.
  - `BenchmarkWritesWithTriggers` / `BenchmarkWritesWithoutTriggers` (`bench/write_bench_test.go`) — сравнение чистой стоимости записи с включённым/выключенным триггером.
  - `BenchmarkConcurrentWritesWithAndWithoutTrigger` (`bench/concurrent_batch_test.go`) — сравнение конкурентных записей с триггером и без него при разных уровнях конкурентности.
  - `TestCPUImpact` (`bench/load_test.go`) — простая оценка изменения памяти и числа горутин.
  - `TestCPUProfileUnderLoad` (`bench/load_test.go`) — pprof‑профили CPU/heap под реальной нагрузкой (слушатель + писатели), результаты сохраняются в `reports/*.pprof`.
  - `cmd/benchreport` — утилита, которая из вывода `go test -bench` собирает Markdown‑отчёт в `reports/bench_report_*.md` с табличным сравнением “с триггером vs без”.
  - `monitor_test.go` — заглушка для будущих тестов мониторинга.
