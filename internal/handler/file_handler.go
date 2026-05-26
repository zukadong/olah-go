package handler

import (
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"

	"github.com/zukadong/olah-go/internal/model"
	"github.com/zukadong/olah-go/internal/service"
)

// FileHandler handles file download requests.
type FileHandler struct {
	fileService *service.FileService
}

// NewFileHandler creates a new FileHandler.
func NewFileHandler(fileService *service.FileService) *FileHandler {
	return &FileHandler{fileService: fileService}
}

// ResolveFile1 handles /:repoType/:org/:repo/resolve/:commit/*filePath
func (h *FileHandler) ResolveFile1(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")
	commit := ctx.Params("commit")
	filePath := ctx.Params("*1")

	if !model.RepoTypesMapping[repoType] {
		return ctx.Status(fiber.StatusNotFound).JSON(model.ErrorResponse(404, "invalid repo type"))
	}

	orgRepo := joinOrgRepo(org, repo)
	return h.resolveFile(ctx, repoType, orgRepo, commit, filePath)
}

// ResolveFile2 handles /:orgOrRepoType/:repo/resolve/:commit/*filePath
func (h *FileHandler) ResolveFile2(ctx fiber.Ctx) error {
	orgOrRepoType := ctx.Params("orgOrRepoType")
	repo := ctx.Params("repo")
	commit := ctx.Params("commit")
	filePath := ctx.Params("*1")

	var repoType, orgRepo string
	if model.RepoTypesMapping[orgOrRepoType] {
		repoType = orgOrRepoType
		orgRepo = repo
	} else {
		repoType = model.RepoTypeModels
		orgRepo = joinOrgRepo(orgOrRepoType, repo)
	}

	return h.resolveFile(ctx, repoType, orgRepo, commit, filePath)
}

// ResolveFile3 handles /:orgRepo/resolve/:commit/*filePath
func (h *FileHandler) ResolveFile3(ctx fiber.Ctx) error {
	orgRepo := ctx.Params("orgRepo")
	commit := ctx.Params("commit")
	filePath := ctx.Params("*1")

	return h.resolveFile(ctx, model.RepoTypeModels, orgRepo, commit, filePath)
}

// Manifests handles GET/HEAD /v2/:org/:repo/manifests/:tag
func (h *FileHandler) Manifests(ctx fiber.Ctx) error {
	org := ctx.Params("org")
	repo := ctx.Params("repo")
	tag := ctx.Params("tag")
	method := ctx.Method()
	authorization := ctx.Get(model.HeaderAuthorization)

	repoId := joinOrgRepo(org, repo)

	result, err := h.fileService.Manifests(ctx.Context(), method, repoId, tag, authorization)
	if err != nil {
		zap.S().Errorf("Manifests error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}

	for k, v := range result.Headers {
		ctx.Set(k, v)
	}

	if strings.ToUpper(method) == "HEAD" {
		return ctx.SendStatus(result.StatusCode)
	}

	return ctx.Status(result.StatusCode).Send(result.OriginContent)
}

// Blobs handles GET/HEAD /v2/:org/:repo/blobs/:digest
func (h *FileHandler) Blobs(ctx fiber.Ctx) error {
	org := ctx.Params("org")
	repo := ctx.Params("repo")
	digest := ctx.Params("digest")
	method := ctx.Method()
	authorization := ctx.Get(model.HeaderAuthorization)

	repoId := joinOrgRepo(org, repo)

	result, err := h.fileService.Blobs(ctx.Context(), method, repoId, digest, authorization)
	if err != nil {
		zap.S().Errorf("Blobs error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}

	for k, v := range result.Headers {
		ctx.Set(k, v)
	}

	if strings.ToUpper(method) == "HEAD" {
		return ctx.SendStatus(result.StatusCode)
	}

	if result.Body != nil {
		ctx.Status(result.StatusCode)
		return ctx.SendStream(result.Body)
	}

	return ctx.Status(result.StatusCode).Send(result.Content)
}

func (h *FileHandler) resolveFile(ctx fiber.Ctx, repoType, orgRepo, commit, filePath string) error {
	// URL decode the file path
	decodedPath, err := url.QueryUnescape(filePath)
	if err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(model.ErrorResponse(400, "invalid file path"))
	}

	method := strings.ToUpper(ctx.Method())
	authorization := ctx.Get(model.HeaderAuthorization)
	rangeHeader := ctx.Get(model.HeaderRange)

	zap.S().Infof("file %s: %s/%s/%s/%s from %s", method, repoType, orgRepo, commit, decodedPath, ctx.IP())

	result, err := h.fileService.ResolveFile(ctx.Context(), repoType, orgRepo, commit, decodedPath, method, authorization, rangeHeader)
	if err != nil {
		zap.S().Errorf("ResolveFile error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "proxy error"))
	}

	if result.StatusCode == fiber.StatusNotFound {
		return ctx.Status(fiber.StatusNotFound).JSON(model.ErrorResponse(404, "file not found"))
	}

	// Set response headers
	for k, v := range result.Headers {
		ctx.Set(k, v)
	}

	// HEAD request
	if method == "HEAD" {
		return ctx.SendStatus(result.StatusCode)
	}

	// Stream response body
	if result.Body != nil {
		ctx.Status(result.StatusCode)
		return ctx.SendStream(result.Body)
	}

	// Send content bytes
	if result.Content != nil {
		return ctx.Status(result.StatusCode).Send(result.Content)
	}

	return ctx.SendStatus(result.StatusCode)
}
