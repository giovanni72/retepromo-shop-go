package main

import (
	"context"
	"fmt"
	"os"
	"time"

	laravel "go.laravel.com"

	"app/bootstrap"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	shopOptions := bootstrap.ShopOptions()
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

	admin, err := laravel.New(bootstrap.AdminOptions())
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
