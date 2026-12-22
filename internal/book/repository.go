package book

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// ListParams controls pagination and filtering for List.
type ListParams struct {
	Page    int
	PerPage int
	Search  string
}

// Repository persists books.
type Repository interface {
	List(ctx context.Context, params ListParams) ([]Book, int, error)
	GetByID(ctx context.Context, id int64) (Book, error)
	Create(ctx context.Context, input Input) (Book, error)
	Update(ctx context.Context, id int64, input Input) (Book, error)
	Delete(ctx context.Context, id int64) error
}

// SQLRepository implements Repository using database/sql.
type SQLRepository struct {
	db *sql.DB
}

// NewRepository creates a SQLRepository backed by db.
func NewRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

// List returns a page of books matching params plus the total number of matches.
func (r *SQLRepository) List(ctx context.Context, params ListParams) ([]Book, int, error) {
	const (
		countQuery       = "SELECT COUNT(*) FROM books"
		countSearchQuery = `SELECT COUNT(*) FROM books WHERE (LOWER(title) LIKE LOWER(?) ESCAPE '\' OR LOWER(author) LIKE LOWER(?) ESCAPE '\')`
		listQuery        = "SELECT id, title, author FROM books ORDER BY id LIMIT ? OFFSET ?"
		listSearchQuery  = `SELECT id, title, author FROM books WHERE (LOWER(title) LIKE LOWER(?) ESCAPE '\' OR LOWER(author) LIKE LOWER(?) ESCAPE '\') ORDER BY id LIMIT ? OFFSET ?`
	)

	query := listQuery
	countSQL := countQuery
	args := make([]any, 0, 4)
	if params.Search != "" {
		like := "%" + escapeLike(params.Search) + "%"
		query = listSearchQuery
		countSQL = countSearchQuery
		args = append(args, like, like)
	}

	var total int
	if err := r.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count books: %w", err)
	}

	args = append(args, params.PerPage, (params.Page-1)*params.PerPage)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list books: %w", err)
	}
	defer func() { _ = rows.Close() }()

	books := make([]Book, 0)
	for rows.Next() {
		var b Book
		if err := rows.Scan(&b.ID, &b.Title, &b.Author); err != nil {
			return nil, 0, fmt.Errorf("scan book: %w", err)
		}
		books = append(books, b)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate books: %w", err)
	}

	return books, total, nil
}

// GetByID returns a single book or ErrNotFound.
func (r *SQLRepository) GetByID(ctx context.Context, id int64) (Book, error) {
	var b Book
	err := r.db.QueryRowContext(ctx, "SELECT id, title, author FROM books WHERE id = ?", id).
		Scan(&b.ID, &b.Title, &b.Author)
	if errors.Is(err, sql.ErrNoRows) {
		return Book{}, ErrNotFound
	}
	if err != nil {
		return Book{}, fmt.Errorf("get book %d: %w", id, err)
	}
	return b, nil
}

// Create inserts a new book and returns it with its generated ID.
func (r *SQLRepository) Create(ctx context.Context, input Input) (Book, error) {
	res, err := r.db.ExecContext(ctx, "INSERT INTO books (title, author) VALUES (?, ?)", input.Title, input.Author)
	if err != nil {
		return Book{}, fmt.Errorf("create book: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Book{}, fmt.Errorf("get created book id: %w", err)
	}
	return Book{ID: id, Title: input.Title, Author: input.Author}, nil
}

// Update replaces a book's fields or returns ErrNotFound.
func (r *SQLRepository) Update(ctx context.Context, id int64, input Input) (Book, error) {
	res, err := r.db.ExecContext(ctx, "UPDATE books SET title = ?, author = ? WHERE id = ?", input.Title, input.Author, id)
	if err != nil {
		return Book{}, fmt.Errorf("update book %d: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return Book{}, fmt.Errorf("check updated rows: %w", err)
	}
	if affected == 0 {
		return Book{}, ErrNotFound
	}
	return Book{ID: id, Title: input.Title, Author: input.Author}, nil
}

// Delete removes a book or returns ErrNotFound.
func (r *SQLRepository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM books WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete book %d: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
}
