package handler

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"

	"github.com/zukadong/olah-go/internal/model"
	"github.com/zukadong/olah-go/internal/service"
)

// MetaHandler handles metadata API requests.
type MetaHandler struct {
	metaService *service.MetaService
}

// NewMetaHandler creates a new MetaHandler.
func NewMetaHandler(metaService *service.MetaService) *MetaHandler {
	return &MetaHandler{metaService: metaService}
}

// GetMetadata handles GET/HEAD /api/:repoType/:org/:repo/revision/:revision
func (h *MetaHandler) GetMetadata(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")
	revision := ctx.Params("revision")
	method := strings.ToLower(ctx.Method())
	authorization := ctx.Get(model.HeaderAuthorization)

	if !model.RepoTypesMapping[repoType] {
		return ctx.Status(fiber.StatusNotFound).JSON(model.ErrorResponse(404, "invalid repo type"))
	}

	orgRepo := joinOrgRepo(org, repo)
	if orgRepo == "" {
		return ctx.Status(fiber.StatusBadRequest).JSON(model.ErrorResponse(400, "org and repo required"))
	}

	cacheContent, err := h.metaService.GetMetadata(ctx.Context(), repoType, orgRepo, revision, method, authorization)
	if err != nil {
		zap.S().Errorf("GetMetadata error: %v", err)
		if se, ok := err.(*service.StatusError); ok {
			return ctx.Status(se.StatusCode()).JSON(model.ErrorResponse(se.StatusCode(), se.Error()))
		}
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}

	return h.sendCacheContent(ctx, cacheContent, method)
}

// RepoInfo handles GET/HEAD /api/:repoType/:org/:repo (without revision)
func (h *MetaHandler) RepoInfo(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")
	method := strings.ToLower(ctx.Method())
	authorization := ctx.Get(model.HeaderAuthorization)

	if !model.RepoTypesMapping[repoType] {
		return ctx.Status(fiber.StatusNotFound).JSON(model.ErrorResponse(404, "invalid repo type"))
	}

	orgRepo := joinOrgRepo(org, repo)
	if orgRepo == "" {
		return ctx.Status(fiber.StatusBadRequest).JSON(model.ErrorResponse(400, "org and repo required"))
	}

	cacheContent, err := h.metaService.GetRepoInfo(ctx.Context(), repoType, orgRepo, method, authorization)
	if err != nil {
		zap.S().Errorf("RepoInfo error: %v", err)
		if se, ok := err.(*service.StatusError); ok {
			return ctx.Status(se.StatusCode()).JSON(model.ErrorResponse(se.StatusCode(), se.Error()))
		}
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}

	return h.sendCacheContent(ctx, cacheContent, method)
}

// PathsInfo handles POST /api/:repoType/:org/:repo/paths-info/:commit
func (h *MetaHandler) PathsInfo(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")
	commit := ctx.Params("commit")
	authorization := ctx.Get(model.HeaderAuthorization)

	if !model.RepoTypesMapping[repoType] {
		return ctx.Status(fiber.StatusNotFound).JSON(model.ErrorResponse(404, "invalid repo type"))
	}

	orgRepo := joinOrgRepo(org, repo)

	// Parse paths from request body (multipart form or JSON)
	var paths []string
	form, err := ctx.MultipartForm()
	if err == nil && form != nil && len(form.Value["paths"]) > 0 {
		paths = form.Value["paths"]
	} else {
		// Try JSON body
		var body struct {
			Paths []string `json:"paths"`
		}
		if err := ctx.Bind().JSON(&body); err == nil {
			paths = body.Paths
		}
	}

	if len(paths) == 0 {
		return ctx.Status(fiber.StatusBadRequest).JSON(model.ErrorResponse(400, "paths required"))
	}

	result, err := h.metaService.GetPathsInfo(ctx.Context(), repoType, orgRepo, commit, authorization, paths)
	if err != nil {
		zap.S().Errorf("PathsInfo error: %v", err)
		if se, ok := err.(*service.StatusError); ok {
			return ctx.Status(se.StatusCode()).JSON(model.ErrorResponse(se.StatusCode(), se.Error()))
		}
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}

	ctx.Set("content-type", "application/json")
	return ctx.Status(fiber.StatusOK).Send(result)
}

// CommitInfo handles GET/HEAD /api/:repoType/:org/:repo/commits/:commit
func (h *MetaHandler) CommitInfo(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")
	commit := ctx.Params("commit")
	method := strings.ToLower(ctx.Method())
	authorization := ctx.Get(model.HeaderAuthorization)

	if !model.RepoTypesMapping[repoType] {
		return ctx.Status(fiber.StatusNotFound).JSON(model.ErrorResponse(404, "invalid repo type"))
	}

	orgRepo := joinOrgRepo(org, repo)

	cacheContent, err := h.metaService.GetCommitInfo(ctx.Context(), repoType, orgRepo, commit, method, authorization)
	if err != nil {
		zap.S().Errorf("CommitInfo error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}

	return h.sendCacheContent(ctx, cacheContent, method)
}

// TreeInfo handles GET/HEAD /api/:repoType/:org/:repo/tree/:commit/*path
func (h *MetaHandler) TreeInfo(ctx fiber.Ctx) error {
	repoType := ctx.Params("repoType")
	org := ctx.Params("org")
	repo := ctx.Params("repo")
	commit := ctx.Params("commit")
	path := ctx.Params("*1")
	method := strings.ToLower(ctx.Method())
	authorization := ctx.Get(model.HeaderAuthorization)

	if !model.RepoTypesMapping[repoType] {
		return ctx.Status(fiber.StatusNotFound).JSON(model.ErrorResponse(404, "invalid repo type"))
	}

	orgRepo := joinOrgRepo(org, repo)
	recursive := ctx.Query("recursive") == "true"
	expand := ctx.Query("expand") == "true"

	cacheContent, err := h.metaService.GetTreeInfo(ctx.Context(), repoType, orgRepo, commit, path, method, authorization, recursive, expand)
	if err != nil {
		zap.S().Errorf("TreeInfo error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}

	return h.sendCacheContent(ctx, cacheContent, method)
}

// WhoAmIV2 handles GET /api/whoami-v2
func (h *MetaHandler) WhoAmIV2(ctx fiber.Ctx) error {
	authorization := ctx.Get(model.HeaderAuthorization)

	result, err := h.metaService.WhoAmIV2(ctx.Context(), authorization)
	if err != nil {
		zap.S().Errorf("WhoAmIV2 error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}

	for k, v := range result.Headers {
		ctx.Set(k, v)
	}

	return ctx.Status(result.StatusCode).Send(result.OriginContent)
}

// ForwardToUpstream handles any unmatched routes by forwarding to upstream.
func (h *MetaHandler) ForwardToUpstream(ctx fiber.Ctx) error {
	path := ctx.Path()
	method := ctx.Method()
	authorization := ctx.Get(model.HeaderAuthorization)

	result, err := h.metaService.ForwardRequest(ctx.Context(), method, path, authorization)
	if err != nil {
		zap.S().Errorf("ForwardToUpstream error: %v", err)
		return ctx.Status(fiber.StatusBadGateway).JSON(model.ErrorResponse(502, "upstream error"))
	}

	for k, v := range result.Headers {
		ctx.Set(k, v)
	}

	return ctx.Status(result.StatusCode).Send(result.OriginContent)
}

// sendCacheContent sends a CacheContent as the response.
func (h *MetaHandler) sendCacheContent(ctx fiber.Ctx, content *model.CacheContent, method string) error {
	if content == nil {
		return ctx.Status(fiber.StatusNotFound).JSON(model.ErrorResponse(404, "not found"))
	}

	for k, v := range content.Headers {
		ctx.Set(k, v)
	}

	if method == model.MethodHead {
		return ctx.SendStatus(content.StatusCode)
	}

	return ctx.Status(content.StatusCode).Send(content.OriginContent)
}

// joinOrgRepo combines org and repo into "org/repo" format.
func joinOrgRepo(org, repo string) string {
	if org == "" && repo == "" {
		return ""
	}
	if org == "" {
		return repo
	}
	return org + "/" + repo
}
