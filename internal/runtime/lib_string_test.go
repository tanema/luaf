package runtime

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tanema/luaf/internal/conf"
	"github.com/tanema/luaf/internal/types"
)

func TestFormatString(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		pattern string
		val     any
		output  string
	}{
		{pattern: "%%", val: int64(42), output: "%"},
		{pattern: "%d", val: int64(42), output: "42"},
		{pattern: "%i", val: int64(42), output: "42"},
		{pattern: "%u", val: int64(42), output: "42"},
		{pattern: "%o", val: int64(42), output: "52"},
		{pattern: "%x", val: int64(42), output: "2a"},
		{pattern: "%X", val: int64(42), output: "2A"},
		{pattern: "%c", val: int64(42), output: "*"},
		{pattern: "%f", val: float64(42), output: "42"},
		{pattern: "%e", val: float64(42), output: "4.200000e+01"},
		{pattern: "%E", val: float64(42), output: "4.200000E+01"},
		{pattern: "%g", val: float64(42), output: "42"},
		{pattern: "%G", val: float64(42), output: "42"},
		{pattern: "%a", val: float64(42), output: "0x1.5p+05"},
		{pattern: "%A", val: float64(42), output: "0X1.5P+05"},
		{pattern: "%s", val: "test this", output: "test this"},
		{pattern: "%02x", val: float64(0.0), output: "00"},
		{pattern: "%08X", val: float64(0xFFFFFFFF), output: "FFFFFFFF"},
		{pattern: "%+08d", val: int64(31501), output: "+0031501"},
		{pattern: "%u", val: int64(0xffffffff), output: "4294967295"},
		{pattern: "%o", val: int64(0xABCD), output: "125715"},
		{pattern: "0x%8X", val: int64(0x8f000003), output: "0x8F000003"},
		{pattern: "%d", val: int64(9007199254740992), output: "9007199254740992"},
		{pattern: "%i", val: int64(-9007199254740992), output: "-9007199254740992"},
		{pattern: "%#12o", val: int64(10), output: "         012"},
		{pattern: "%#10x", val: int64(10), output: "       0xa"},
		{pattern: "%#-17X", val: int64(100), output: "0X64             "},
		{pattern: "%013i", val: int64(-100), output: "-000000000100"},
		{pattern: "%2.5d", val: int64(-100), output: "-00100"},
		{pattern: "%.u", val: int64(0), output: "0"},
		{pattern: "%+#014.0f", val: int64(100), output: "+000000000100."},
		{pattern: "%-16c", val: int64(97), output: "a               "},
		{pattern: "%+.3G", val: float64(1.5), output: "+1.5"},
		{pattern: "%.0s", val: "alo", output: ""},
		{pattern: "%.s", val: "alo", output: ""},
		{pattern: "% 1.0E", val: float64(100), output: " 1E+02"},
		{pattern: "% .1g", val: float64(1024), output: " 1e+03"},
		{pattern: "%q", val: nil, output: types.NameNil},
		{pattern: "%s", val: nil, output: types.NameNil},
		{pattern: "abc\xC3def %d", val: int64(5), output: "abc\xC3def 5"},
		{pattern: "%f|", val: float64(1.5), output: "1.5|"},
		{pattern: "%f", val: math.Inf(1), output: "inf"},
		{pattern: "%f", val: math.Inf(-1), output: "-inf"},
		{pattern: "%f", val: math.NaN(), output: "nan"},
		{pattern: "%f", val: math.Copysign(math.NaN(), -1), output: "-nan"},
		{pattern: "%.2f", val: math.Inf(1), output: "inf"},
		{pattern: "%g", val: math.Inf(-1), output: "-inf"},
		{pattern: "%e", val: math.Inf(1), output: "inf"},
		{pattern: "%a", val: math.Inf(1), output: "inf"},
		{pattern: "%E", val: math.Inf(1), output: "INF"},
		{pattern: "%G", val: math.NaN(), output: "NAN"},
		{pattern: "%F", val: math.Inf(-1), output: "-INF"},
		{pattern: "%+f", val: math.Inf(1), output: "+inf"},
		{pattern: "% f", val: math.Inf(1), output: " inf"},
		{pattern: "%+f", val: math.Inf(-1), output: "-inf"},
		{pattern: "%6f", val: math.Inf(1), output: "   inf"},
		{pattern: "%-6f|", val: math.Inf(1), output: "inf   |"},
		{pattern: "%06.2f", val: math.Inf(-1), output: "  -inf"},
		{pattern: "%s", val: math.Inf(1), output: "inf"},
		{pattern: "%s", val: math.NaN(), output: "nan"},
		{pattern: "%q", val: math.Inf(1), output: "1e9999"},
		{pattern: "%q", val: math.Inf(-1), output: "-1e9999"},
		{pattern: "%q", val: math.NaN(), output: "(0/0)"},
	}

	vm, err := New(context.Background(), conf.New())
	require.NoError(t, err)
	for _, tc := range testcases {
		out, err := formatString(vm, tc.pattern, tc.val)
		require.NoError(t, err)
		assert.Equal(t, tc.output, out, tc.pattern)
	}
}

func TestStdStringMatch(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		desc   string
		args   []any
		result []any
	}{
		{desc: "simple match", args: []any{"hello", "l+"}, result: []any{"ll"}},
		{desc: "init past a non-empty string returns no match", args: []any{"hello", "l+", int64(50)}, result: []any{nil}},
		{desc: "init past an empty string returns no match, not a panic", args: []any{"", "x", int64(5)}, result: []any{nil}},
		{desc: "negative init counts from the end", args: []any{"hello", "l+", int64(-3)}, result: []any{"ll"}},
	}

	vm, err := New(context.Background(), conf.New())
	require.NoError(t, err)
	for _, tc := range testcases {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()
			out, err := stdStringMatch(vm, tc.args)
			require.NoError(t, err)
			assert.Equal(t, tc.result, out)
		})
	}
}

func TestSubstring(t *testing.T) {
	t.Parallel()

	l := int64(len("123456789"))
	testcases := []struct {
		input      string
		start, end int64
		expected   string
	}{
		{"123456789", 2, 4, "234"},
		{"123456789", 7, l, "789"},
		{"123456789", 7, 6, ""},
		{"123456789", 7, 7, "7"},
		{"123456789", 0, 0, ""},
		{"123456789", -10, 10, "123456789"},
		{"123456789", 1, 9, "123456789"},
		{"123456789", -10, -20, ""},
		{"123456789", -1, l, "9"},
		{"123456789", -4, l, "6789"},
		{"123456789", -6, -4, "456"},
		{"\000123456789", 3, 5, "234"},
		{"\000123456789", 8, int64(len("\000123456789")), "789"},
		{" \n isto e assim", 12, 16, "ssim"},
		{" \n isto é assim", 12, 16, "assim"},
	}

	for _, tc := range testcases {
		out := substring(tc.input, tc.start, tc.end)
		assert.Equal(t, tc.expected, out)
	}
}
