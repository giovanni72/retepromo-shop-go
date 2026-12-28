//go:build ignore

// Read only the domains served by the local preview. Never log the connection URL.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func main() {
	if len(os.Args) != 2 {
		fail("Specificare il percorso di store.env")
	}
	path := os.Args[1]
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		fail("Configurazione della preview assente o non privata")
	}
	values, err := godotenv.Read(path)
	if err != nil || values["APP_URL"] != "http://localhost:8000" {
		fail("Configurazione inattesa per la preview 8000")
	}
	dsn := values["DB_WRITE_URL"]
	if dsn == "" {
		dsn = values["DATABASE_URL"]
	}
	if dsn == "" {
		fail("Database centrale non configurato")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		fail("Database centrale non raggiungibile")
	}
	defer conn.Close(ctx)
	rows, err := conn.Query(ctx, "SELECT domain FROM public.managed_shops WHERE removal='' ORDER BY domain")
	if err != nil {
		fail("Registro negozi non leggibile")
	}
	domains, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		fail("Lettura del registro negozi incompleta")
	}
	if domains == nil {
		domains = []string{}
	}
	if err = json.NewEncoder(os.Stdout).Encode(domains); err != nil {
		fail("Errore di scrittura dei domini")
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
