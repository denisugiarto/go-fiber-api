package book

import (
	"strconv"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
)

type Book struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Author string `json:"author"`
}

type bookInput struct {
	Title  string `json:"title"`
	Author string `json:"author"`
}

var (
	mu     sync.RWMutex
	books  = []Book{}
	nextID = 1
)

func resetStore() {
	mu.Lock()
	defer mu.Unlock()
	books = []Book{}
	nextID = 1
}

func parseID(c *fiber.Ctx) (int, error) {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil || id < 1 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "invalid book id")
	}
	return id, nil
}

func (in *bookInput) validate() string {
	in.Title = strings.TrimSpace(in.Title)
	in.Author = strings.TrimSpace(in.Author)
	if in.Title == "" {
		return "title is required"
	}
	if in.Author == "" {
		return "author is required"
	}
	return ""
}

func GetBooks(c *fiber.Ctx) error {
	mu.RLock()
	defer mu.RUnlock()
	result := make([]Book, len(books))
	copy(result, books)
	return c.JSON(result)
}

func GetBook(c *fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	mu.RLock()
	defer mu.RUnlock()
	for _, b := range books {
		if b.ID == id {
			return c.JSON(b)
		}
	}
	return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "book not found"})
}

func NewBook(c *fiber.Ctx) error {
	var in bookInput
	if err := c.BodyParser(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if msg := in.validate(); msg != "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": msg})
	}

	mu.Lock()
	defer mu.Unlock()
	b := Book{ID: nextID, Title: in.Title, Author: in.Author}
	nextID++
	books = append(books, b)
	return c.Status(fiber.StatusCreated).JSON(b)
}

func UpdateBook(c *fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	var in bookInput
	if err := c.BodyParser(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if msg := in.validate(); msg != "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": msg})
	}

	mu.Lock()
	defer mu.Unlock()
	for i := range books {
		if books[i].ID == id {
			books[i].Title = in.Title
			books[i].Author = in.Author
			return c.JSON(books[i])
		}
	}
	return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "book not found"})
}

func DeleteBook(c *fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	mu.Lock()
	defer mu.Unlock()
	for i := range books {
		if books[i].ID == id {
			books = append(books[:i], books[i+1:]...)
			return c.SendStatus(fiber.StatusNoContent)
		}
	}
	return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "book not found"})
}
