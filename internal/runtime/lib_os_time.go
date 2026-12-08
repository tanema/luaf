package runtime

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const fieldMin = "min"

// dateField is a field of a date table for os.time. delta is subtracted before
// checking the value fits a C int, like Lua's tm fields (tm_year counts from 1900).
type dateField struct {
	name  string
	def   int64 // default when absent, -1 when required
	delta int64
}

var dateFields = []dateField{
	{"year", -1, 1900},
	{"month", -1, 1},
	{"day", -1, 0},
	{"hour", 12, 0},
	{fieldMin, 0, 0},
	{"sec", 0, 0},
}

func stdOSTime(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.time", "~table"); err != nil {
		return nil, err
	} else if len(args) == 0 || args[0] == nil {
		return []any{time.Now().Unix()}, nil
	}
	tbl := args[0].(*Table)
	vals := make([]int, len(dateFields))
	for i, field := range dateFields {
		val, err := tbl.Get(field.name)
		if err != nil {
			return nil, err
		}
		if val == nil {
			if field.def < 0 {
				return nil, fmt.Errorf("field '%s' missing in date table", field.name)
			}
			vals[i] = int(field.def)
			continue
		}
		if isString(val) {
			val = toNumber(val, 10)
		}
		n, ok := toIntExact(val)
		if !ok {
			return nil, fmt.Errorf("field '%s' is not an integer", field.name)
		} else if n-field.delta > math.MaxInt32 || n-field.delta < math.MinInt32 || n < math.MinInt64+field.delta {
			return nil, fmt.Errorf("field '%s' is out-of-bound", field.name)
		}
		vals[i] = int(n)
	}
	// time.Date normalizes out of range fields, like mktime
	date := time.Date(vals[0], time.Month(vals[1]), vals[2], vals[3], vals[4], vals[5], 0, time.Local)
	if err := setDateFields(tbl, date); err != nil {
		return nil, err
	}
	return []any{date.Unix()}, nil
}

// setDateFields writes the normalized fields of a date back into a date table.
func setDateFields(tbl *Table, date time.Time) error {
	fields := map[string]any{
		"year":   int64(date.Year()),
		"month":  int64(date.Month()),
		"day":    int64(date.Day()),
		"hour":   int64(date.Hour()),
		fieldMin: int64(date.Minute()),
		"sec":    int64(date.Second()),
		"wday":   int64(date.Weekday()) + 1,
		"yday":   int64(date.YearDay()),
		"isdst":  date.IsDST(),
	}
	for key, val := range fields {
		if err := tbl.Set(key, val); err != nil {
			return err
		}
	}
	return nil
}

func stdOSDifftime(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.difftime", "number", "number"); err != nil {
		return nil, err
	}
	return []any{toFloat(args[0]) - toFloat(args[1])}, nil
}

func stdOSDate(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.date", "~string", "~number"); err != nil {
		return nil, err
	}
	format := "%c"
	if len(args) > 0 && args[0] != nil {
		format = args[0].(string)
	}
	date := time.Now()
	if len(args) > 1 && args[1] != nil {
		secs, ok := toIntExact(args[1])
		if !ok {
			return nil, argumentErr(2, "os.date", errors.New("number has no integer representation"))
		}
		date = time.Unix(secs, 0)
	}
	if utc, isUTC := strings.CutPrefix(format, "!"); isUTC {
		format, date = utc, date.UTC()
	} else {
		date = date.Local()
	}
	if strings.HasPrefix(format, "*t") {
		tbl := NewTable(nil, nil)
		return []any{tbl}, setDateFields(tbl, date)
	}
	str, err := strftime(format, date)
	if err != nil {
		return nil, argumentErr(1, "os.date", err)
	}
	return []any{str}, nil
}

// strftime formats a date like C's strftime in the C locale, accepting the same
// conversion specifiers as Lua: the C99 ones and their E and O modified forms.
func strftime(format string, date time.Time) (string, error) {
	var sb strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			sb.WriteByte(format[i])
			continue
		}
		spec := format[i+1 : min(i+2, len(format))]
		if (spec == "E" || spec == "O") && i+2 < len(format) {
			spec = format[i+1 : i+3]
		}
		conv, ok := strftimeConversion(spec)
		if !ok {
			return "", fmt.Errorf("invalid conversion specifier '%%%s'", spec)
		}
		sb.WriteString(conv(date))
		i += len(spec)
	}
	return sb.String(), nil
}

// strftimeConversion returns the formatter of a conversion specifier. The E and O
// modifiers only change the result in other locales so they format like the
// plain conversion.
func strftimeConversion(spec string) (func(time.Time) string, bool) {
	if len(spec) == 2 {
		valid := map[byte]string{'E': "cCxXyY", 'O': "deHImMSuUVwWy"}[spec[0]]
		if !strings.Contains(valid, spec[1:]) {
			return nil, false
		}
		spec = spec[1:]
	}
	pad2 := func(n int) string { return fmt.Sprintf("%02d", n) }
	conversions := map[string]func(time.Time) string{
		"a": func(t time.Time) string { return t.Format("Mon") },
		"A": func(t time.Time) string { return t.Format("Monday") },
		"b": func(t time.Time) string { return t.Format("Jan") },
		"h": func(t time.Time) string { return t.Format("Jan") },
		"B": func(t time.Time) string { return t.Format("January") },
		"c": func(t time.Time) string { return t.Format("Mon Jan _2 15:04:05 ") + strconv.Itoa(t.Year()) },
		"C": func(t time.Time) string { return pad2(t.Year() / 100) },
		"d": func(t time.Time) string { return pad2(t.Day()) },
		"D": func(t time.Time) string { return t.Format("01/02/06") },
		"e": func(t time.Time) string { return fmt.Sprintf("%2d", t.Day()) },
		"F": func(t time.Time) string { return fmt.Sprintf("%d-%02d-%02d", t.Year(), t.Month(), t.Day()) },
		"g": func(t time.Time) string { year, _ := t.ISOWeek(); return pad2(year % 100) },
		"G": func(t time.Time) string { year, _ := t.ISOWeek(); return strconv.Itoa(year) },
		"H": func(t time.Time) string { return pad2(t.Hour()) },
		"I": func(t time.Time) string { return t.Format("03") },
		"j": func(t time.Time) string { return fmt.Sprintf("%03d", t.YearDay()) },
		"m": func(t time.Time) string { return pad2(int(t.Month())) },
		"M": func(t time.Time) string { return pad2(t.Minute()) },
		"n": func(time.Time) string { return "\n" },
		"p": func(t time.Time) string { return t.Format("PM") },
		"r": func(t time.Time) string { return t.Format("03:04:05 PM") },
		"R": func(t time.Time) string { return t.Format("15:04") },
		"S": func(t time.Time) string { return pad2(t.Second()) },
		"t": func(time.Time) string { return "\t" },
		"T": func(t time.Time) string { return t.Format("15:04:05") },
		"u": func(t time.Time) string { return strconv.Itoa((int(t.Weekday())+6)%7 + 1) },
		"U": func(t time.Time) string { return pad2((t.YearDay() + 6 - int(t.Weekday())) / 7) },
		"V": func(t time.Time) string { _, week := t.ISOWeek(); return pad2(week) },
		"w": func(t time.Time) string { return strconv.Itoa(int(t.Weekday())) },
		"W": func(t time.Time) string { return pad2((t.YearDay() + 6 - (int(t.Weekday())+6)%7) / 7) },
		"x": func(t time.Time) string { return t.Format("01/02/06") },
		"X": func(t time.Time) string { return t.Format("15:04:05") },
		"y": func(t time.Time) string { return pad2(t.Year() % 100) },
		"Y": func(t time.Time) string { return strconv.Itoa(t.Year()) },
		"z": func(t time.Time) string { return t.Format("-0700") },
		"Z": func(t time.Time) string { return t.Format("MST") },
		"%": func(time.Time) string { return "%" },
	}
	conv, ok := conversions[spec]
	return conv, ok
}
