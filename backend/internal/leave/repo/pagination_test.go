package repo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizePagination(t *testing.T) {
	cases := []struct {
		name               string
		page, size         int
		wantPage, wantSize int
		wantOffset         int
	}{
		{"默认分页", 0, 0, 1, 10, 0},
		{"负值归正", -3, -8, 1, 10, 0},
		{"每页条数有上限", 2, 500, 2, 100, 100},
		{"页码过大防溢出", 1 << 40, 100, maxPage, 100, (maxPage - 1) * 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page, size, offset := NormalizePagination(tc.page, tc.size)
			assert.Equal(t, tc.wantPage, page)
			assert.Equal(t, tc.wantSize, size)
			assert.Equal(t, tc.wantOffset, offset)
			assert.GreaterOrEqual(t, offset, 0, "offset 不应为负")
		})
	}
}
