package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/bootstrap"
	"app/internal/buildidentity"
	"app/internal/platform"
	"app/internal/releaseproxy"
	"app/internal/shopmodules"
	"app/services"
	"app/support/errorjournal"
	"app/support/tenancy"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "build-info" {
		identity, err := buildidentity.Current()
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(struct {
			buildidentity.Running
			DisplayVersion  string   `json:"display_version"`
			CompiledModules []string `json:"compiled_modules"`
		}{identity, identity.DisplayVersion(), services.CompiledModules()})
	}
	lock, err := deploymentLease()
	if err != nil {
		return err
	}
	if lock != nil {
		defer lock.Close()
	}
	env := config.ReadEnv(config.Root())
	root := env.String(shopmodules.RootEnv, "")
	catalogCommand := len(os.Args) > 1 && (os.Args[1] == "catalog:process-imports" || os.Args[1] == "catalog:init" || os.Args[1] == "catalog:import-koala")
	if env.String(tenancy.ModeEnv, "single") == "saas" && !catalogCommand {
		root = env.String("PLATFORM_MODULE_ROOT", "")
	}
	if root != "" {
		lease, err := shopmodules.Lock(root, false, false)
		if err != nil {
			return err
		}
		defer lease.Close()
	}
	if env.String(tenancy.ModeEnv, "single") == "saas" {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return platform.Run(ctx, env, os.Args[1:])
	}
	shopOptions := bootstrap.ShopOptions()
	if len(os.Args) == 3 && os.Args[1] == "deployment-check" {
		return checkDeployment(shopOptions, os.Args[2])
	}
	if len(os.Args) > 1 && os.Args[1] != "serve" {
		switch os.Args[1] {
		case "queue:work":
			laravel.Run(bootstrap.QueueWorkerOptions())
		case "route:list":
			laravel.Run(bootstrap.RouteListOptions())
		default:
			laravel.Run(shopOptions)
		}
		return nil
	}

	adminOptions := bootstrap.AdminOptions()
	if env.String(releaseproxy.ConfigEnv, "") != "" {
		bootstrap.TrustReleaseProxy(&shopOptions)
		bootstrap.TrustReleaseProxy(&adminOptions)
	}
	if writer := errorjournal.New(env).Start(); writer != nil {
		defer writer.Close()
		adminOptions.LogHandler = bootstrap.WithErrorJournal(writer)
		shopOptions.LogHandler = adminOptions.LogHandler
	}
	admin, err := laravel.New(adminOptions)
	if err != nil {
		return err
	}
	defer admin.Close()
	bootstrap.MountAdmin(&shopOptions, admin)

	app, err := laravel.New(shopOptions)
	if err != nil {
		return err
	}
	defer app.Close()

	err = app.Run(context.Background())
	deadline, cancel := context.WithTimeout(context.Background(), admin.Config().Server.ShutdownTimeout+time.Second)
	defer cancel()
	if waitErr := admin.WaitBackground(deadline); err == nil {
		err = waitErr
	}
	return err
}
