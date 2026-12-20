package main

import (
	"app/internal/shops"
	"context"
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	days := flag.Int("days", 30, "Giorni di conservazione (7–3650)")
	resource := flag.String("purge", "", "Elimina solo la copia scaduta indicata. Senza nome elenca le candidate")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	names, err := shops.Retention(ctx, os.Getenv("SHOPS_PROVISION_URL"), os.Getenv("SHOPS_ROOT"), *days, *resource)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Pulizia rifiutata o incompleta. Verifica registro, risorse e soglia prima di riprovare.")
		os.Exit(1)
	}
	for _, name := range names {
		fmt.Println(name)
	}
}
