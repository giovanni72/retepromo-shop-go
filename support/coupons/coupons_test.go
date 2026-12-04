package coupons

import (
	"math"
	"slices"
	"testing"
)

func TestAllocateConservesCentsAndBreaksTiesInLineOrder(t *testing.T) {
	for _, test := range []struct {
		amounts         []int64
		total, discount int64
		expected        []int64
	}{
		{[]int64{1, 1, 1}, 3, 2, []int64{1, 1, 0}},
		{[]int64{0, 100, 300}, 400, 100, []int64{0, 25, 75}},
		{[]int64{math.MaxInt64 - 1, 1}, math.MaxInt64, math.MaxInt64 - 1, []int64{math.MaxInt64 - 2, 1}},
	} {
		if got := Allocate(test.amounts, test.total, test.discount); !slices.Equal(got, test.expected) {
			t.Errorf("Allocate(%v, %d) = %v, atteso %v", test.amounts, test.discount, got, test.expected)
		}
	}
}
