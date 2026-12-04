package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/releasecontrol"
	"app/internal/shopmodules"
	"app/support/operations"
)

func deploymentLease() (*os.File, error) {
	root, fd := os.Getenv(releasecontrol.RootEnv), os.Getenv(releasecontrol.LeaseEnv)
	if root == "" {
		if fd != "" {
			return nil, errors.New("manca la directory di controllo dell’attivazione")
		}
		return nil, nil
	}
	env := config.ReadEnv(config.Root())
	if err := env.Err(); err != nil {
		return nil, errors.New("impossibile leggere la configurazione dei servizi")
	}
	digest := releasecontrol.ConfigDigest(func(key string) string { return env.String(key, "") })
	return releasecontrol.Protect(root, fd, os.Args[1:], digest)
}

func checkDeployment(options laravel.Options, mode string) error {
	if mode != "plan" && mode != "ready" {
		return errors.New("fase di verifica dell’attivazione non valida")
	}
	app, err := laravel.New(options)
	if err != nil {
		return err
	}
	defer app.Close()
	ctx, cancel := context.WithTimeout(app.Context(shopmodules.WithOffline(context.Background())), 10*time.Second)
	defer cancel()
	ready := mode == "ready"
	if err := operations.CheckUpgrade(ctx, ready); err != nil {
		return err
	}
	if !ready {
		fmt.Println("Schema compatibile con le migrazioni della release candidata.")
		return nil
	}
	origin, err := url.Parse(app.Config().App.URL)
	if err != nil || origin.Hostname() == "" {
		return errors.New("APP_URL non valido")
	}
	for route, expected := range map[string]string{"/health/live": "alive\n", "/health/ready": "ready\n"} {
		request := httptest.NewRequest(http.MethodGet, route, nil).WithContext(ctx)
		request.Host = origin.Host
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)
		if response.Code != http.StatusOK || response.Body.String() != expected {
			return fmt.Errorf("verifica interna fallita per %s", route)
		}
	}
	fmt.Println("Database, archivio immagini e sonde della release verificati.")
	return nil
}
