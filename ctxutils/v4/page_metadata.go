package ctxutils

// PageMetadata 描述 API 分页响应中的条目总数、当前页和总页数。
type PageMetadata struct {
	Total       int64 `json:"total"`
	CurrentPage int   `json:"current_page"`
	TotalPages  int   `json:"total_pages"`
}

// NewPageMetadata 根据总条目数、当前页和每页条目数构造分页元数据。
// limit <= 0 时 TotalPages 为 0，CurrentPage 保留传入值。
func NewPageMetadata(total int64, page, limit int) (p PageMetadata) {
	p.Total = total
	p.CurrentPage = page

	if limit > 0 {
		p.TotalPages = int(total / int64(limit))
		if total%int64(limit) != 0 {
			p.TotalPages++
		}
	}

	return
}
