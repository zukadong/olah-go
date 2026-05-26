//go:build wireinject
// +build wireinject

package main

import (
	"github.com/google/wire"

	"github.com/zukadong/olah-go/internal/cache"
	"github.com/zukadong/olah-go/internal/handler"
	"github.com/zukadong/olah-go/internal/router"
	"github.com/zukadong/olah-go/internal/server"
	"github.com/zukadong/olah-go/internal/service"
	"github.com/zukadong/olah-go/internal/upstream"
	"github.com/zukadong/olah-go/pkg/app"
	"github.com/zukadong/olah-go/pkg/config"
)

func wireApp(*config.Config) (*app.App, func(), error) {
	panic(wire.Build(
		server.ServerProvider,
		router.RouterProvider,
		handler.HandlerProvider,
		service.ServiceProvider,
		wire.Bind(new(cache.Cache), new(*cache.FileSystemCache)),
		cache.NewFileSystemCache,
		upstream.NewClient,
		newApp,
	))
}
