SHELL := /bin/bash

DB_URL ?= postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable

.PHONY: deps docker-up docker-down migrate-up migrate-down test bench bench-latency bench-concurrent profile test-load profile-load bench-report clean

deps:
	go mod tidy

docker-up:
	docker compose up -d

docker-down:
	docker compose down -v

migrate-up:
	migrate -path "$(CURDIR)/migrations" -database "$(DB_URL)" up

migrate-down:
	migrate -path "$(CURDIR)/migrations" -database "$(DB_URL)" down

test:
	go test ./...

bench:
	go test -bench=. -benchmem ./bench

bench-latency:
	go test -bench=BenchmarkListenerLatency -benchmem ./bench

bench-concurrent:
	go test -bench=BenchmarkConcurrentWritesWithAndWithoutTrigger -benchmem ./bench

profile:
	go test -run=^$$ -bench=BenchmarkListenerLatency -cpuprofile=cpu.out ./bench && go tool pprof cpu.out

test-load:
	go test ./bench -run TestCPUImpact -count=1

profile-load:
	go test ./bench -run TestCPUProfileUnderLoad -count=1

bench-report:
	mkdir -p reports
	go test -bench=BenchmarkConcurrentWritesWithAndWithoutTrigger -benchmem ./bench > reports/bench_output.txt
	go run ./cmd/benchreport -in reports/bench_output.txt

clean:
	rm -f cpu.out

