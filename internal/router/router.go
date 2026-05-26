package router

import (
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/google/wire"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/zukadong/olah-go/internal/handler"
	"github.com/zukadong/olah-go/pkg/config"
)

// RouterProvider is the Wire provider set for the router.
var RouterProvider = wire.NewSet(NewRouter)

// Router registers all HTTP routes.
type Router struct {
	cfg               *config.Config
	metaHandler       *handler.MetaHandler
	fileHandler       *handler.FileHandler
	systemHandler     *handler.SystemHandler
	modelscopeHandler *handler.ModelscopeHandler
}

// NewRouter creates a new Router and registers all routes on the fiber app.
func NewRouter(
	app *fiber.App,
	cfg *config.Config,
	metaHandler *handler.MetaHandler,
	fileHandler *handler.FileHandler,
	systemHandler *handler.SystemHandler,
	modelscopeHandler *handler.ModelscopeHandler,
) *Router {
	r := &Router{
		cfg:               cfg,
		metaHandler:       metaHandler,
		fileHandler:       fileHandler,
		systemHandler:     systemHandler,
		modelscopeHandler: modelscopeHandler,
	}
	r.registerRoutes(app)
	return r
}

func (r *Router) registerRoutes(app *fiber.App) {
	// System routes
	app.Get("/info", r.systemHandler.Info)
	app.Get("/api/v1/health", r.systemHandler.Health)
	app.Get("/api/v1/version", r.systemHandler.Version)

	// Metrics
	if r.cfg.Server.Metrics {
		app.Get("/metrics", adaptor.HTTPHandler(promhttp.Handler()))
	}

	// HuggingFace API routes
	r.registerHuggingFaceAPIRoutes(app)

	// File resolve routes
	r.registerFileRoutes(app)

	// OCI/Docker registry routes (for ollama)
	r.registerOCIRoutes(app)

	// ModelScope API routes
	r.registerModelscopeRoutes(app)

	// Catch-all: forward to upstream
	app.Use(r.metaHandler.ForwardToUpstream)
}

func (r *Router) registerHuggingFaceAPIRoutes(app *fiber.App) {
	// WhoAmI
	app.Get("/api/whoami-v2", r.metaHandler.WhoAmIV2)

	// Repo info (without revision - resolves latest)
	app.Head("/api/:repoType/:org/:repo", r.metaHandler.RepoInfo)
	app.Get("/api/:repoType/:org/:repo", r.metaHandler.RepoInfo)

	// Metadata (with revision)
	app.Head("/api/:repoType/:org/:repo/revision/:revision", r.metaHandler.GetMetadata)
	app.Get("/api/:repoType/:org/:repo/revision/:revision", r.metaHandler.GetMetadata)

	// Paths-info
	app.Post("/api/:repoType/:org/:repo/paths-info/:commit", r.metaHandler.PathsInfo)

	// Commits
	app.Head("/api/:repoType/:org/:repo/commits/:commit", r.metaHandler.CommitInfo)
	app.Get("/api/:repoType/:org/:repo/commits/:commit", r.metaHandler.CommitInfo)

	// Tree
	app.Head("/api/:repoType/:org/:repo/tree/:commit/*1", r.metaHandler.TreeInfo)
	app.Get("/api/:repoType/:org/:repo/tree/:commit/*1", r.metaHandler.TreeInfo)
}

func (r *Router) registerFileRoutes(app *fiber.App) {
	// Pattern 1: /:repoType/:org/:repo/resolve/:commit/*filePath
	app.Head("/:repoType/:org/:repo/resolve/:commit/*1", r.fileHandler.ResolveFile1)
	app.Get("/:repoType/:org/:repo/resolve/:commit/*1", r.fileHandler.ResolveFile1)

	// Pattern 2: /:orgOrRepoType/:repo/resolve/:commit/*filePath
	app.Head("/:orgOrRepoType/:repo/resolve/:commit/*1", r.fileHandler.ResolveFile2)
	app.Get("/:orgOrRepoType/:repo/resolve/:commit/*1", r.fileHandler.ResolveFile2)

	// Pattern 3: /:orgRepo/resolve/:commit/*filePath
	app.Head("/:orgRepo/resolve/:commit/*1", r.fileHandler.ResolveFile3)
	app.Get("/:orgRepo/resolve/:commit/*1", r.fileHandler.ResolveFile3)
}

func (r *Router) registerOCIRoutes(app *fiber.App) {
	// OCI Manifests (for ollama)
	app.Head("/v2/:org/:repo/manifests/:tag", r.fileHandler.Manifests)
	app.Get("/v2/:org/:repo/manifests/:tag", r.fileHandler.Manifests)

	// OCI Blobs (for ollama)
	app.Head("/v2/:org/:repo/blobs/:digest", r.fileHandler.Blobs)
	app.Get("/v2/:org/:repo/blobs/:digest", r.fileHandler.Blobs)
}

func (r *Router) registerModelscopeRoutes(app *fiber.App) {
	// ModelScope model/dataset info
	app.Get("/api/v1/:repoType/:org/:repo", r.modelscopeHandler.ModelInfo)

	// ModelScope revisions
	app.Get("/api/v1/:repoType/:org/:repo/revisions", r.modelscopeHandler.Revisions)

	// ModelScope file list
	app.Get("/api/v1/:repoType/:org/:repo/repo/files", r.modelscopeHandler.FileList)

	// ModelScope file download (with caching and resume)
	app.Get("/api/v1/:repoType/:org/:repo/repo", r.modelscopeHandler.FileDownload)

	// ModelScope repo tree
	app.Get("/api/v1/:repoType/:org/:repo/repo/tree", r.modelscopeHandler.FileTree)

	// ModelScope dataset tree by ID
	app.Get("/api/v1/datasets/:datasetId/repo/tree", r.modelscopeHandler.DatasetFileTree)
}
