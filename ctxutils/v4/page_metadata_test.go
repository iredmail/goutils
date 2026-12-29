package ctxutils

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewPageMetadata(t *testing.T) {
	tests := []struct {
		name  string
		total int64
		page  int
		limit int
		want  PageMetadata
	}{
		{name: "multiple pages", total: 10, page: 2, limit: 5, want: PageMetadata{Total: 10, CurrentPage: 2, TotalPages: 2}},
		{name: "partial last page", total: 11, page: 3, limit: 5, want: PageMetadata{Total: 11, CurrentPage: 3, TotalPages: 3}},
		{name: "no records", total: 0, page: 1, limit: 50, want: PageMetadata{Total: 0, CurrentPage: 1, TotalPages: 0}},
		{name: "zero limit", total: 10, page: 1, limit: 0, want: PageMetadata{Total: 10, CurrentPage: 1, TotalPages: 0}},
		{name: "negative limit", total: 10, page: 1, limit: -1, want: PageMetadata{Total: 10, CurrentPage: 1, TotalPages: 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, NewPageMetadata(tt.total, tt.page, tt.limit))
		})
	}
}

func TestPageMetadataJSON(t *testing.T) {
	raw, err := json.Marshal(NewPageMetadata(11, 2, 5))
	require.NoError(t, err)
	require.JSONEq(t, `{"total":11,"current_page":2,"total_pages":3}`, string(raw))
}
