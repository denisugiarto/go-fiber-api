package book

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	// MaxTitleLength is the maximum allowed title length in characters.
	MaxTitleLength = 255
	// MaxAuthorLength is the maximum allowed author length in characters.
	MaxAuthorLength = 255
)

// ErrNotFound is returned when a book does not exist.
var ErrNotFound = errors.New("book not found")

// Book is the API representation of a book.
type Book struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Author string `json:"author"`
}

// Input holds client-supplied fields for creating or updating a book.
type Input struct {
	Title  string `json:"title"`
	Author string `json:"author"`
}

// ValidationError describes invalid client input.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// NormalizeAndValidate trims whitespace and validates field constraints.
func (in *Input) NormalizeAndValidate() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Author = strings.TrimSpace(in.Author)

	switch {
	case in.Title == "":
		return &ValidationError{Message: "title is required"}
	case in.Author == "":
		return &ValidationError{Message: "author is required"}
	case utf8.RuneCountInString(in.Title) > MaxTitleLength:
		return &ValidationError{Message: fmt.Sprintf("title must be at most %d characters", MaxTitleLength)}
	case utf8.RuneCountInString(in.Author) > MaxAuthorLength:
		return &ValidationError{Message: fmt.Sprintf("author must be at most %d characters", MaxAuthorLength)}
	}

	return nil
}
