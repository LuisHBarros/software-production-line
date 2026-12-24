package bill

import (
	"slices"
	"testing"
)

func TestSplitEvenly(t *testing.T) {
	if got, want := Split(900, 3), []int{300, 300, 300}; !slices.Equal(got, want) {
		t.Errorf("Split(900, 3) = %v, want %v", got, want)
	}
}
