package book

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/denzord/go-fiber-api/internal/database"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := database.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	return db
}

func seedBooks(t *testing.T, repo Repository, count int) {
	t.Helper()

	for i := 1; i <= count; i++ {
		if _, err := repo.Create(context.Background(), Input{
			Title:  fmt.Sprintf("Book %02d", i),
			Author: fmt.Sprintf("Author %02d", i),
		}); err != nil {
			t.Fatalf("seed book %d: %v", i, err)
		}
	}
}

func TestRepositoryCRUD(t *testing.T) {
	ctx := context.Background()
	repo := NewRepository(openTestDB(t))

	created, err := repo.Create(ctx, Input{Title: "Clean Code", Author: "Robert Martin"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID != 1 || created.Title != "Clean Code" || created.Author != "Robert Martin" {
		t.Fatalf("Create() = %+v, want ID 1 with provided fields", created)
	}

	got, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got != created {
		t.Fatalf("GetByID() = %+v, want %+v", got, created)
	}

	updated, err := repo.Update(ctx, created.ID, Input{Title: "Clean Architecture", Author: "Robert C. Martin"})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.ID != created.ID || updated.Title != "Clean Architecture" || updated.Author != "Robert C. Martin" {
		t.Fatalf("Update() = %+v", updated)
	}

	got, err = repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID() after update error = %v", err)
	}
	if got != updated {
		t.Fatalf("GetByID() after update = %+v, want %+v", got, updated)
	}

	if err := repo.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	if _, err := repo.GetByID(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByID() after delete error = %v, want ErrNotFound", err)
	}
	if _, err := repo.Update(ctx, created.ID, Input{Title: "X", Author: "Y"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update() missing error = %v, want ErrNotFound", err)
	}
	if err := repo.Delete(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete() missing error = %v, want ErrNotFound", err)
	}
}

func TestRepositoryListPaginationAndSearch(t *testing.T) {
	ctx := context.Background()
	repo := NewRepository(openTestDB(t))
	seedBooks(t, repo, 15)

	books, total, err := repo.List(ctx, ListParams{Page: 1, PerPage: 10})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if total != 15 || len(books) != 10 || books[0].ID != 1 || books[9].ID != 10 {
		t.Fatalf("page 1 = total %d, len %d, first %+v, last %+v", total, len(books), books[0], books[len(books)-1])
	}

	books, total, err = repo.List(ctx, ListParams{Page: 2, PerPage: 10})
	if err != nil {
		t.Fatalf("List() page 2 error = %v", err)
	}
	if total != 15 || len(books) != 5 || books[0].ID != 11 || books[4].ID != 15 {
		t.Fatalf("page 2 = total %d, len %d, books %+v", total, len(books), books)
	}

	books, total, err = repo.List(ctx, ListParams{Page: 3, PerPage: 10})
	if err != nil {
		t.Fatalf("List() page 3 error = %v", err)
	}
	if total != 15 || books == nil || len(books) != 0 {
		t.Fatalf("page 3 = total %d, books %#v, want non-nil empty slice", total, books)
	}

	books, total, err = repo.List(ctx, ListParams{Page: 1, PerPage: 10, Search: "book 1"})
	if err != nil {
		t.Fatalf("List() search error = %v", err)
	}
	if total != 6 || len(books) != 6 {
		t.Fatalf("search 'book 1' = total %d, len %d, want 6", total, len(books))
	}

	books, total, err = repo.List(ctx, ListParams{Page: 1, PerPage: 10, Search: "AUTHOR 15"})
	if err != nil {
		t.Fatalf("List() author search error = %v", err)
	}
	if total != 1 || len(books) != 1 || books[0].Title != "Book 15" {
		t.Fatalf("author search = total %d, books %+v, want Book 15", total, books)
	}
}

func TestRepositoryListEscapesWildcards(t *testing.T) {
	ctx := context.Background()
	repo := NewRepository(openTestDB(t))

	for _, input := range []Input{
		{Title: "100% Go", Author: "Author A"},
		{Title: "Go_Book", Author: "Author B"},
		{Title: "Plain Book", Author: "Author C"},
	} {
		if _, err := repo.Create(ctx, input); err != nil {
			t.Fatalf("create %q: %v", input.Title, err)
		}
	}

	books, total, err := repo.List(ctx, ListParams{Page: 1, PerPage: 10, Search: "100%"})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if total != 1 || len(books) != 1 || books[0].Title != "100% Go" {
		t.Fatalf("search '100%%' = total %d, books %+v, want only '100%% Go'", total, books)
	}

	books, total, err = repo.List(ctx, ListParams{Page: 1, PerPage: 10, Search: "_"})
	if err != nil {
		t.Fatalf("List() underscore search error = %v", err)
	}
	if total != 1 || len(books) != 1 || books[0].Title != "Go_Book" {
		t.Fatalf("search '_' = total %d, books %+v, want only 'Go_Book'", total, books)
	}
}
