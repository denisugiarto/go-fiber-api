package book

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/denzord/go-fiber-api/internal/httpapi"
	"github.com/gofiber/fiber/v2"
)

const (
	defaultPage    = 1
	defaultPerPage = 10
	maxPerPage     = 100
	maxSearchLen   = 100
	requestTimeout = 5 * time.Second
)

// Handler exposes book endpoints over HTTP.
type Handler struct {
	repo   Repository
	logger *slog.Logger
}

// NewHandler creates a Handler backed by repo.
func NewHandler(repo Repository, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{repo: repo, logger: logger}
}

type paginationMeta struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

type listResponse struct {
	Data []Book         `json:"data"`
	Meta paginationMeta `json:"meta"`
}

// GetBooks returns a paginated, optionally filtered list of books.
func (h *Handler) GetBooks(c *fiber.Ctx) error {
	page, err := parsePositiveInt(c.Query("page"), defaultPage, "page")
	if err != nil {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeInvalidRequest, err.Error())
	}
	perPage, err := parsePositiveInt(c.Query("per_page"), defaultPerPage, "per_page")
	if err != nil {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeInvalidRequest, err.Error())
	}
	if perPage > maxPerPage {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeInvalidRequest,
			fmt.Sprintf("per_page must be at most %d", maxPerPage))
	}

	search := strings.TrimSpace(c.Query("search"))
	if utf8.RuneCountInString(search) > maxSearchLen {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeInvalidRequest,
			fmt.Sprintf("search must be at most %d characters", maxSearchLen))
	}

	ctx, cancel := context.WithTimeout(c.UserContext(), requestTimeout)
	defer cancel()

	books, total, err := h.repo.List(ctx, ListParams{Page: page, PerPage: perPage, Search: search})
	if err != nil {
		return h.internalError(c, "list books", err)
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + perPage - 1) / perPage
	}

	return c.JSON(listResponse{
		Data: books,
		Meta: paginationMeta{
			Page:       page,
			PerPage:    perPage,
			Total:      total,
			TotalPages: totalPages,
		},
	})
}

// GetBook returns a single book by ID.
func (h *Handler) GetBook(c *fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeInvalidRequest, err.Error())
	}

	ctx, cancel := context.WithTimeout(c.UserContext(), requestTimeout)
	defer cancel()

	b, err := h.repo.GetByID(ctx, id)
	if err != nil {
		return h.repositoryError(c, "get book", err)
	}
	return c.JSON(b)
}

// NewBook creates a book.
func (h *Handler) NewBook(c *fiber.Ctx) error {
	var in Input
	if err := c.BodyParser(&in); err != nil {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeInvalidRequest, "invalid request body")
	}
	if err := in.NormalizeAndValidate(); err != nil {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeValidationError, err.Error())
	}

	ctx, cancel := context.WithTimeout(c.UserContext(), requestTimeout)
	defer cancel()

	b, err := h.repo.Create(ctx, in)
	if err != nil {
		return h.internalError(c, "create book", err)
	}
	return c.Status(fiber.StatusCreated).JSON(b)
}

// UpdateBook updates an existing book.
func (h *Handler) UpdateBook(c *fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeInvalidRequest, err.Error())
	}

	var in Input
	if err := c.BodyParser(&in); err != nil {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeInvalidRequest, "invalid request body")
	}
	if err := in.NormalizeAndValidate(); err != nil {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeValidationError, err.Error())
	}

	ctx, cancel := context.WithTimeout(c.UserContext(), requestTimeout)
	defer cancel()

	b, err := h.repo.Update(ctx, id, in)
	if err != nil {
		return h.repositoryError(c, "update book", err)
	}
	return c.JSON(b)
}

// DeleteBook deletes a book by ID.
func (h *Handler) DeleteBook(c *fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return httpapi.WriteError(c, fiber.StatusBadRequest, httpapi.CodeInvalidRequest, err.Error())
	}

	ctx, cancel := context.WithTimeout(c.UserContext(), requestTimeout)
	defer cancel()

	if err := h.repo.Delete(ctx, id); err != nil {
		return h.repositoryError(c, "delete book", err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) repositoryError(c *fiber.Ctx, action string, err error) error {
	if errors.Is(err, ErrNotFound) {
		return httpapi.WriteError(c, fiber.StatusNotFound, httpapi.CodeNotFound, "book not found")
	}
	return h.internalError(c, action, err)
}

func (h *Handler) internalError(c *fiber.Ctx, action string, err error) error {
	h.logger.Error("request failed",
		"action", action,
		"method", c.Method(),
		"path", c.Path(),
		"request_id", httpapi.RequestID(c),
		"error", err,
	)
	return httpapi.WriteError(c, fiber.StatusInternalServerError, httpapi.CodeInternalError, "internal server error")
}

func parseID(c *fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, errors.New("invalid book id")
	}
	return id, nil
}

func parsePositiveInt(raw string, fallback int, name string) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return value, nil
}
