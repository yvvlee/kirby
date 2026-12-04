package repository

import (
	"fmt"
	"math"

	"github.com/yvvlee/lorm"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

type PageRequest struct {
	Page  int
	Limit int
}

type PageResult[T any] struct {
	Items []T
	Total int64
	Page  int
	Limit int
}

// NormalizePage applies the shared pagination defaults and upper bound.
// Parameters: page contains the requested page number and limit.
// Returns: a normalized page request.
// Throws: none.
func NormalizePage(page PageRequest) PageRequest {
	if page.Page < 1 {
		page.Page = 1
	}
	if page.Limit <= 0 {
		page.Limit = DefaultPageSize
	}
	if page.Limit > MaxPageSize {
		page.Limit = MaxPageSize
	}
	return page
}

// pageResult adapts lorm rows to the application's value-based result without
// duplicating the ORM's count or pagination queries.
func pageResult[M any, P lorm.ModelPointer[M]](rows []P, total uint64, page PageRequest, err error) (PageResult[M], error) {
	if err != nil {
		return PageResult[M]{}, WrapDatabaseError(err)
	}
	if total > math.MaxInt64 {
		return PageResult[M]{}, fmt.Errorf("database count exceeds supported range")
	}
	items := make([]M, 0, len(rows))
	for _, row := range rows {
		items = append(items, *row)
	}
	return PageResult[M]{
		Items: items,
		Total: int64(total),
		Page:  page.Page,
		Limit: page.Limit,
	}, nil
}
