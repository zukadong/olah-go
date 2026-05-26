package main

import (
	"flag"
	"fmt"
	"net/http"
	_ "net/http/pprof"
	"runtime"

	"go.uber.org/zap"

	"github.com/zukadong/olah-go/internal/server"
	"github.com/zukadong/olah-go/pkg/app"
	"github.com/zukadong/olah-go/pkg/config"
	"github.com/zukadong/olah-go/pkg/logger"
)

var (
	configPath string
	Version    = "0.1.0"
)

func init() {
	flag.StringVar(&configPath, "config", "./config/config.yaml", "config file path")
	flag.Parse()
}

func newApp(httpServer *server.HTTPServer) *app.App {
	return app.New(app.WithServers(httpServer))
}

func main() {
	cfg, err := config.Load(configPath)
	if err != nil {
		panic(fmt.Sprintf("load config: %v", err))
	}

	logger.Init(&cfg.Log)
	defer logger.Sync()

	zap.S().Infof("olah-go %s starting (go: %s, os: %s/%s)", Version, runtime.Version(), runtime.GOOS, runtime.GOARCH)

	// PProf
	if cfg.Server.PProf {
		go func() {
			addr := fmt.Sprintf(":%d", cfg.Server.PProfPort)
			zap.S().Infof("[PProf] listening on %s", addr)
			if err := http.ListenAndServe(addr, nil); err != nil {
				zap.S().Errorf("pprof server error: %v", err)
			}
		}()
	}

	application, cleanup, err := wireApp(cfg)
	if err != nil {
		panic(fmt.Sprintf("wire app: %v", err))
	}
	defer cleanup()

	if err = application.Run(); err != nil {
		panic(fmt.Sprintf("run app: %v", err))
	}
}
