package api

import (
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// ResourceHandler generic CRUD handler for resources
type ResourceHandler[T any] struct {
	resourceName string
	repository   ResourceRepository[T]
}

// ResourceRepository interface for working with resources
type ResourceRepository[T any] interface {
	List(page, pageSize int, filters map[string]string) ([]T, int, error)
	Get(id string) (*T, error)
}

// NewResourceHandler creates new generic handler
func NewResourceHandler[T any](resourceName string, repo ResourceRepository[T]) *ResourceHandler[T] {
	return &ResourceHandler[T]{
		resourceName: resourceName,
		repository:   repo,
	}
}

// pageParams reads the number and the size of the page from the query.
func pageParams(c fiber.Ctx) (page, pageSize int) {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil || page < 1 {
		page = 1
	}
	pageSize, err = strconv.Atoi(c.Query("page_size"))
	if err != nil || pageSize < 1 {
		pageSize = 20
	}
	return page, min(pageSize, 100)
}

func pageOf[T any](items []T, total, page, pageSize int) map[string]any {
	return map[string]any{
		"items":       items,
		"total":       total,
		"page":        page,
		"page_size":   pageSize,
		"total_pages": (total + pageSize - 1) / pageSize,
	}
}

// List returns paginated list of resources
// @Summary List resources
// @Description Returns a paginated list of the configured resource. Supports `page`, `page_size` and any extra query parameters as filters.
// @Tags {resourceName}
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size" default(20)
// @Success 200 {object} map[string]any
// @Router /{resourceName} [get]
func (h *ResourceHandler[T]) List(c fiber.Ctx) error {
	page, pageSize := pageParams(c)

	// Collect filters
	filters := make(map[string]string)
	for key, value := range c.RequestCtx().QueryArgs().All() {
		keyStr := string(key)
		// Skip pagination parameters
		if keyStr != "page" && keyStr != "page_size" {
			filters[keyStr] = string(value)
		}
	}

	// Get data from repository
	items, total, err := h.repository.List(page, pageSize, filters)
	if err != nil {
		log.Error().Err(err).Str("resource", h.resourceName).Msg("Failed to list resources")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to retrieve "+h.resourceName, nil)
	}

	return webutil.Response(c, fiber.StatusOK, h.resourceName, pageOf(items, total, page, pageSize))
}

// Get returns resource by ID
// @Summary Get resource by ID
// @Description Returns a single resource item by its ID.
// @Tags {resourceName}
// @Param id path string true "Resource ID"
// @Success 200 {object} T
// @Failure 404 {object} map[string]any
// @Router /{resourceName}/{id} [get]
func (h *ResourceHandler[T]) Get(c fiber.Ctx) error {
	id := c.Params("id")
	if id == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "ID is required", nil)
	}

	item, err := h.repository.Get(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, pgx.ErrNoRows) {
			return webutil.Response(c, fiber.StatusNotFound, h.resourceName+" not found", nil)
		}
		log.Error().Err(err).Str("resource", h.resourceName).Str("id", id).Msg("Failed to get resource")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to retrieve "+h.resourceName, nil)
	}

	return webutil.Response(c, fiber.StatusOK, h.resourceName, item)
}

// RegisterRoutes registers the reading routes of the resource with the action they require
func (h *ResourceHandler[T]) RegisterRoutes(router fiber.Router, read authz.Action) {
	router.Get("/", authz.Require(read), h.List)
	router.Get("/:id", authz.Require(read), h.Get)
}
