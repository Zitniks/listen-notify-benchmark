package bench

import (
	"context"
	"log"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v4"
	"github.com/jackc/pgx/v4/pgxpool"
)

var (
	dbURL        string
	dbPool       *pgxpool.Pool
	listenerConn *pgx.Conn
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbURL = os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable"
	}

	var err error

	dbPool, err = pgxpool.Connect(ctx, dbURL)
	if err != nil {
		log.Fatalf("connect pool: %v", err)
	}
	defer dbPool.Close()

	listenerConn, err = pgx.Connect(ctx, dbURL)
	if err != nil {
		log.Fatalf("connect listener: %v", err)
	}
	defer listenerConn.Close(ctx)

	os.Exit(m.Run())
}

