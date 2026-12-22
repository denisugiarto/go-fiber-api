package book

import (
	"errors"
	"strings"
	"testing"
)

func TestInputNormalizeAndValidate(t *testing.T) {
	t.Run("trims whitespace", func(t *testing.T) {
		in := Input{Title: "  The Go Programming Language  ", Author: "  Alan Donovan "}
		if err := in.NormalizeAndValidate(); err != nil {
			t.Fatalf("NormalizeAndValidate() error = %v", err)
		}
		if in.Title != "The Go Programming Language" || in.Author != "Alan Donovan" {
			t.Fatalf("unexpected normalized input: %+v", in)
		}
	})

	longTitle := strings.Repeat("a", MaxTitleLength+1)
	longAuthor := strings.Repeat("a", MaxAuthorLength+1)
	maxUnicodeTitle := strings.Repeat("é", MaxTitleLength)

	cases := []struct {
		name    string
		in      Input
		wantErr string
	}{
		{name: "missing title", in: Input{Author: "Author"}, wantErr: "title is required"},
		{name: "blank title", in: Input{Title: "   ", Author: "Author"}, wantErr: "title is required"},
		{name: "missing author", in: Input{Title: "Title"}, wantErr: "author is required"},
		{name: "title too long", in: Input{Title: longTitle, Author: "Author"}, wantErr: "title must be at most 255 characters"},
		{name: "author too long", in: Input{Title: "Title", Author: longAuthor}, wantErr: "author must be at most 255 characters"},
		{name: "unicode title at limit", in: Input{Title: maxUnicodeTitle, Author: "Author"}, wantErr: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.in.NormalizeAndValidate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("NormalizeAndValidate() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("NormalizeAndValidate() error = nil, want %q", tc.wantErr)
			}
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("error type = %T, want *ValidationError", err)
			}
			if err.Error() != tc.wantErr {
				t.Fatalf("error = %q, want %q", err.Error(), tc.wantErr)
			}
		})
	}
}
