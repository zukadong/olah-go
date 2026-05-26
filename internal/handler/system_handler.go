package handler

import (
	"runtime"

	"github.com/gofiber/fiber/v3"

	"github.com/zukadong/olah-go/internal/model"
	"github.com/zukadong/olah-go/pkg/config"
)

// SystemHandler handles system-level API requests.
type SystemHandler struct {
	cfg     *config.Config
	version string
}

// NewSystemHandler creates a new SystemHandler.
func NewSystemHandler(cfg *config.Config) *SystemHandler {
	return &SystemHandler{
		cfg:     cfg,
		version: "0.1.0",
	}
}

// Health handles GET /api/v1/health
func (h *SystemHandler) Health(ctx fiber.Ctx) error {
	return ctx.JSON(model.SuccessResponse(nil))
}

// Version handles GET /api/v1/version
func (h *SystemHandler) Version(ctx fiber.Ctx) error {
	return ctx.JSON(model.SuccessResponse(map[string]any{
		"name":    "olah-go",
		"version": h.version,
		"go":      runtime.Version(),
		"os":      runtime.GOOS,
		"arch":    runtime.GOARCH,
	}))
}

// Info handles GET /info
func (h *SystemHandler) Info(ctx fiber.Ctx) error {
	return ctx.JSON(model.SuccessResponse(map[string]any{
		"name":     "olah-go",
		"version":  h.version,
		"online":   h.cfg.Server.Online,
		"upstream": h.cfg.UpstreamBaseURL(),
	}))
}
