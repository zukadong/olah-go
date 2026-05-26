package server

import (
	"context"
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/google/wire"
	"go.uber.org/zap"

	"github.com/zukadong/olah-go/internal/router"
	"github.com/zukadong/olah-go/pkg/config"
)

// ServerProvider is the Wire provider set for the server.
var ServerProvider = wire.NewSet(NewHTTPServer, NewFiberApp)

// HTTPServer wraps the Fiber app as a startable/stoppable server.
type HTTPServer struct {
	app    *fiber.App
	cfg    *config.Config
	router *router.Router
}

// NewHTTPServer creates a new HTTPServer.
func NewHTTPServer(app *fiber.App, cfg *config.Config, r *router.Router) *HTTPServer {
	return &HTTPServer{
		app:    app,
		cfg:    cfg,
		router: r,
	}
}

// Start begins listening for HTTP requests.
func (s *HTTPServer) Start(ctx context.Context) error {
	addr := s.cfg.Addr()
	zap.S().Infof("[HTTP] server listening on: %s", addr)
	return s.app.Listen(addr, fiber.ListenConfig{
		DisableStartupMessage: true,
		GracefulContext:       ctx,
	})
}

// Stop gracefully shuts down the HTTP server.
func (s *HTTPServer) Stop(ctx context.Context) error {
	zap.S().Info("[HTTP] server shutting down...")
	return s.app.ShutdownWithContext(ctx)
}

// NewFiberApp creates and configures a new Fiber application.
func NewFiberApp(cfg *config.Config) *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:           fmt.Sprintf("olah-go v0.1.0"),
		StreamRequestBody: true,
		BodyLimit:         -1, // no body limit for large file uploads
	})

	// Global middleware
	app.Use(recover.New())
	app.Use(cors.New())

	if cfg.Server.Mode == "debug" {
		app.Use(logger.New())
	}

	return app
}
