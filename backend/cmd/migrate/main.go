// Command migrate applies database migrations using golang-migrate with the
// pgx/v5 driver. It is run via `go run ./cmd/migrate <cmd>` (see Makefile) so we
// don't depend on a globally installed migrate CLI built with the right driver
// tags.
//
// Usage:
//
//	go run ./cmd/migrate up            # apply all up migrations
//	go run ./cmd/migrate down [n]      # roll back n migrations (default 1)
//	go run ./cmd/migrate force <ver>   # set version, clearing dirty state
//	go run ./cmd/migrate version       # print current version
package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/osdc/type/internal/config"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal("usage: migrate <up|down|force|version> [arg]")
	}

	// Shares the same DSN logic as the server: DATABASE_URL wins, else assembled
	// from the POSTGRES_* vars (kept in sync with the docker DB) read from .env.
	dsn := config.DatabaseDSN()
	dir := os.Getenv("MIGRATIONS_DIR")
	if dir == "" {
		dir = "migrations"
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	driver, err := migratepgx.WithInstance(db, &migratepgx.Config{})
	if err != nil {
		log.Fatalf("migrate driver: %v", err)
	}

	m, err := migrate.NewWithDatabaseInstance("file://"+dir, "pgx5", driver)
	if err != nil {
		log.Fatalf("migrate init: %v", err)
	}

	switch cmd := os.Args[1]; cmd {
	case "up":
		err = m.Up()
	case "down":
		n := 1
		if len(os.Args) > 2 {
			n, err = strconv.Atoi(os.Args[2])
			if err != nil {
				log.Fatalf("invalid down count: %v", err)
			}
		}
		err = m.Steps(-n)
	case "force":
		if len(os.Args) < 3 {
			log.Fatal("force requires a version")
		}
		v, perr := strconv.Atoi(os.Args[2])
		if perr != nil {
			log.Fatalf("invalid version: %v", perr)
		}
		err = m.Force(v)
	case "version":
		v, dirty, verr := m.Version()
		if verr != nil {
			log.Fatalf("version: %v", verr)
		}
		fmt.Printf("version=%d dirty=%t\n", v, dirty)
		return
	default:
		log.Fatalf("unknown command: %s", cmd)
	}

	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatalf("migrate %s: %v", os.Args[1], err)
	}
	log.Printf("migrate %s: ok", os.Args[1])
}
