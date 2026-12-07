package runtime

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNumLess(t *testing.T) {
	t.Parallel()

	nan := math.NaN()
	maxInt, minInt := int64(math.MaxInt64), int64(math.MinInt64)
	exactLimit := int64(1 << 53)
	twoTo63 := math.Ldexp(1, 63)

	testCases := []struct {
		desc      string
		lval      any
		rval      any
		less      bool
		lessEqual bool
	}{
		{"ints less", int64(1), int64(2), true, true},
		{"ints equal", int64(2), int64(2), false, true},
		{"ints greater", int64(3), int64(2), false, false},
		{"adjacent max ints", maxInt - 1, maxInt, true, true},
		{"adjacent max ints reversed", maxInt, maxInt - 1, false, false},
		{"floats less", 1.5, 2.5, true, true},
		{"floats equal", 2.5, 2.5, false, true},
		{"nan left", nan, 1.0, false, false},
		{"nan right", 1.0, nan, false, false},
		{"nan with int left", nan, int64(1), false, false},
		{"nan with int right", int64(1), nan, false, false},
		{"nan with large int left", nan, maxInt, false, false},
		{"nan with large int right", maxInt, nan, false, false},
		{"small int less float", int64(1), 1.5, true, true},
		{"small int equal float", int64(2), 2.0, false, true},
		{"float less small int", 1.5, int64(2), true, true},
		{"float equal small int", 2.0, int64(2), false, true},
		{"large int above float", exactLimit + 1, float64(exactLimit), false, false},
		{"float below large int", float64(exactLimit), exactLimit + 1, true, true},
		{"large int below fractional float", exactLimit + 1, float64(exactLimit) + 2.5, true, true},
		{"max int below 2^63", maxInt, twoTo63, true, true},
		{"2^63 above max int", twoTo63, maxInt, false, false},
		{"min int equal -2^63", minInt, -twoTo63, false, true},
		{"-2^63 equal min int", -twoTo63, minInt, false, true},
		{"large int below inf", maxInt, math.Inf(1), true, true},
		{"large int above -inf", minInt, math.Inf(-1), false, false},
		{"-inf below large int", math.Inf(-1), minInt, true, true},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.less, numLess(tc.lval, tc.rval, false), "less")
			assert.Equal(t, tc.lessEqual, numLess(tc.lval, tc.rval, true), "less equal")
		})
	}
}

func TestNumEq(t *testing.T) {
	t.Parallel()

	maxInt := int64(math.MaxInt64)
	exactLimit := int64(1 << 53)

	testCases := []struct {
		desc string
		lval any
		rval any
		eq   bool
	}{
		{"equal ints", int64(5), int64(5), true},
		{"adjacent max ints", maxInt, maxInt - 1, false},
		{"int equal float", int64(5), 5.0, true},
		{"float equal int", 5.0, int64(5), true},
		{"int not equal fractional float", int64(5), 5.5, false},
		{"large int not equal rounded float", exactLimit + 1, float64(exactLimit), false},
		{"rounded float not equal large int", float64(exactLimit), exactLimit + 1, false},
		{"max int not equal 2^63", maxInt, math.Ldexp(1, 63), false},
		{"min int equal -2^63", int64(math.MinInt64), -math.Ldexp(1, 63), true},
		{"nan not equal nan", math.NaN(), math.NaN(), false},
		{"nan not equal int", math.NaN(), int64(0), false},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.eq, numEq(tc.lval, tc.rval))
		})
	}
}
