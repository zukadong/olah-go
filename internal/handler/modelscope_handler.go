package handler

import (
	"io"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"

	"github.com/zukadong/olah-go/internal/model"
	"github.com/zukadong/olah-go/internal/service"
)

// ModelscopeHandler handles ModelScope API proxy requests.
type ModelscopeHandler struct {
	msService *service.ModelscopeService
}

// NewModelscopeHandler creates a new ModelscopeHandler.
func NewModelscopeHandler(msService *service.ModelscopeService) *ModelscopeHandler {
	return &ModelscopeHandler{msService: msService}
}

// ModelInfo handles GET /api/v1/:repoType/:org/:repo
func (h *ModelscopeHandler) ModelInfo(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")

	resp, err := h.msService.ForwardModelInfo(ctx.Context(), org, repo, repoType, getQueryString(ctx), convertFiberHeaders(ctx))
	if err != nil {
		zap.S().Errorf("ModelInfo error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}
	return h.streamResponse(ctx, resp)
}

// Revisions handles GET /api/v1/:repoType/:org/:repo/revisions
func (h *ModelscopeHandler) Revisions(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")

	resp, err := h.msService.ForwardRevisions(ctx.Context(), org, repo, repoType, getQueryString(ctx), convertFiberHeaders(ctx))
	if err != nil {
		zap.S().Errorf("Revisions error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}
	return h.streamResponse(ctx, resp)
}

// FileList handles GET /api/v1/:repoType/:org/:repo/repo/files
func (h *ModelscopeHandler) FileList(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")

	resp, err := h.msService.ForwardFileList(ctx.Context(), org, repo, repoType, getQueryString(ctx), convertFiberHeaders(ctx))
	if err != nil {
		zap.S().Errorf("FileList error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}
	return h.streamResponse(ctx, resp)
}

// FileDownload handles GET /api/v1/:repoType/:org/:repo/repo (file download with caching)
func (h *ModelscopeHandler) FileDownload(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")
	rangeHeader := ctx.Get("Range")
	clientUA := ctx.Get("User-Agent")

	result, err := h.msService.HandleFileDownload(
		ctx.Context(), org, repo, repoType,
		getQueryString(ctx),
		convertFiberHeaders(ctx),
		rangeHeader, clientUA,
	)
	if err != nil {
		zap.S().Errorf("FileDownload error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, err.Error()))
	}

	for k, v := range result.Headers {
		ctx.Set(k, v)
	}

	if result.Body != nil {
		ctx.Status(result.StatusCode)
		return ctx.SendStream(result.Body)
	}

	return ctx.SendStatus(result.StatusCode)
}

// FileTree handles GET /api/v1/:repoType/:org/:repo/repo/tree
func (h *ModelscopeHandler) FileTree(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")

	resp, err := h.msService.ForwardRepoTree(ctx.Context(), org, repo, repoType, getQueryString(ctx), convertFiberHeaders(ctx))
	if err != nil {
		zap.S().Errorf("FileTree error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}
	return h.streamResponse(ctx, resp)
}

// DatasetFileTree handles GET /api/v1/datasets/:datasetId/repo/tree
func (h *ModelscopeHandler) DatasetFileTree(ctx fiber.Ctx) error {
	datasetId := ctx.Params("datasetId")

	resp, err := h.msService.ForwardRepoTreeByDatasetId(ctx.Context(), datasetId, getQueryString(ctx), convertFiberHeaders(ctx))
	if err != nil {
		zap.S().Errorf("DatasetFileTree error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}
	return h.streamResponse(ctx, resp)
}

func (h *ModelscopeHandler) streamResponse(ctx fiber.Ctx, resp *http.Response) error {
	if resp == nil {
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "no response"))
	}
	defer func() {
		if resp.Body != nil {
			_ = resp.Body.Close()
		}
	}()

	// Copy response headers
	for k, vals := range resp.Header {
		for _, v := range vals {
			ctx.Set(k, v)
		}
	}

	ctx.Status(resp.StatusCode)

	if resp.Body != nil {
		_, err := io.Copy(ctx, resp.Body)
		return err
	}

	return nil
}

// convertFiberHeaders converts Fiber request headers to standard http.Header.
func convertFiberHeaders(ctx fiber.Ctx) map[string][]string {
	headers := make(map[string][]string)
	ctx.Request().Header.VisitAll(func(key, value []byte) {
		k := string(key)
		headers[k] = append(headers[k], string(value))
	})
	return headers
}

// getQueryString extracts the raw query string from the Fiber context.
func getQueryString(ctx fiber.Ctx) string {
	return string(ctx.Request().URI().QueryString())
}
