package main

import (
	"context"
	"encoding/json"
	"fmt"

	"os"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/bootstrap"
	"app/internal/buildidentity"
	"app/internal/releaseproxy"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/services"
	"app/support/errorjournal"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "shop-runtime" {
		return runShopRuntime()
	}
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
	if root := env.String(shopmodules.RootEnv); root != "" {
		lease, err := shopmodules.Lock(root, false, false)
		if err != nil {
			return err
		}
		defer lease.Close()
	}
	shopOptions := bootstrap.ShopOptions()
	if len(os.Args) == 3 && os.Args[1] == "deployment-check" {
		return checkDeployment(shopOptions, os.Args[2])
	}
	if len(os.Args) > 1 && os.Args[1] != "serve" {
		switch os.Args[1] {
		case "shops:rotate-key", "shops:retire-keys":
			if len(os.Args) != 2 || !env.Bool("SHOPS_ENABLED") {
				return fmt.Errorf("serve la modalità SaaS e nessun argomento")
			}
			if os.Args[1] == "shops:retire-keys" {
				return shops.RetireKeys(context.Background(), env)
			}
			return shops.RotateKey(context.Background(), env, os.Getenv("SHOPS_NEXT_KEY"))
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
	var renderer *shops.Renderer
	if env.Bool("SHOPS_ENABLED") {
		shopOptions.Env, renderer, err = shops.OpenRenderer(env)
		if err != nil {
			return err
		}
		defer renderer.Close()
		adminOptions.Env = shopOptions.Env
		bootstrap.TrustCentralHosts(&shopOptions, &adminOptions)
	}
	if env.String(releaseproxy.ConfigEnv) != "" {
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

	newApp := laravel.New
	if env.Bool("SHOPS_ENABLED") {
		newApp = bootstrap.NewServer
	}
	app, err := newApp(shopOptions)
	if err != nil {
		return err
	}
	defer app.Close()
	bootstrap.BindPreview(admin.Context, app.Context(context.Background()))
	bootstrap.BindKoalaQueue(admin.Context(context.Background()), app.Context(context.Background()))

	if env.Bool("SHOPS_ENABLED") {

		err = serveNetwork(env, app, admin, renderer)
	} else {
		err = app.Run(context.Background())
	}
	deadline, cancel := context.WithTimeout(context.Background(), admin.Config().Server.ShutdownTimeout+time.Second)
	defer cancel()
	if waitErr := admin.WaitBackground(deadline); err == nil {
		err = waitErr
	}
	return err
}
