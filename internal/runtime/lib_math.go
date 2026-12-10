package runtime

import (
	"errors"
	"math"
	"math/rand"
	"time"
)

var randSource = rand.New(rand.NewSource(time.Now().Unix()))

func createMathLib() *Table {
	return &Table{
		hashtable: map[any]any{
			"huge":       math.Inf(1),
			"maxinteger": int64(math.MaxInt64),
			"mininteger": int64(math.MinInt64),
			"pi":         float64(math.Pi),
			"abs":        Fn("math.abs", stdMathAbs),
			"acos":       stdMathFn("acos", true, math.Acos),
			"asin":       stdMathFn("asin", true, math.Asin),
			"atan":       stdMathFn("atan", true, math.Atan),
			"cos":        stdMathFn("cos", true, math.Cos),
			"exp":        stdMathFn("exp", true, math.Exp),
			"sin":        stdMathFn("sin", true, math.Sin),
			"tan":        stdMathFn("tan", true, math.Tan),
			"log":        stdMathFn("log", true, math.Log),
			"sqrt":       stdMathFn("sqrt", true, math.Sqrt),
			"ceil":       stdMathFn("ceil", false, math.Ceil),
			"floor":      stdMathFn("floor", false, math.Floor),
			"deg":        stdMathFn("deg", true, mathDeg),
			"rad":        stdMathFn("rad", true, mathRad),
			"fmod":       Fn("math.fmod", stdMathFmod),
			"modf":       Fn("math.modf", stdMathModf),
			"max":        Fn("math.max", stdMathMax),
			"min":        Fn("math.min", stdMathMin),
			"random":     Fn("math.random", stdMathRandom),
			"randomseed": Fn("math.randomseed", stdMathRandomSeed),
			"tointeger":  Fn("math.tointeger", stdMathToInteger),
			"type":       Fn("math.type", stdMathType),
			"ult":        Fn("math.ult", stdMathUlt),
		},
	}
}

func stdMathFn(name string, mustFloat bool, fn func(float64) float64) *GoFunc {
	return &GoFunc{
		name: "math." + name,
		val: func(_ *VM, args []any) ([]any, error) {
			if err := assertArguments(args, "math."+name, "number"); err != nil {
				return nil, err
			}
			if _, isInt := args[0].(int64); isInt && !mustFloat {
				return []any{args[0]}, nil
			}
			res := fn(toFloat(args[0]))
			if ival, fits := toIntExact(res); fits && !mustFloat {
				return []any{ival}, nil
			}
			return []any{res}, nil
		},
	}
}

// isIntArg reports if an argument is an integer before assertArguments converts
// numeric strings, which Lua treats as floats.
func isIntArg(args []any, idx int) bool {
	if idx >= len(args) {
		return false
	}
	_, isInt := args[idx].(int64)
	return isInt
}

func stdMathAbs(_ *VM, args []any) ([]any, error) {
	isInt := isIntArg(args, 0)
	if err := assertArguments(args, "math.abs", "number"); err != nil {
		return nil, err
	}
	if ival := toInt(args[0]); isInt {
		if ival < 0 {
			ival = -ival // like Lua, the absolute value of mininteger wraps to itself
		}
		return []any{ival}, nil
	}
	return []any{math.Abs(toFloat(args[0]))}, nil
}

func stdMathModf(_ *VM, args []any) ([]any, error) {
	isInt := isIntArg(args, 0)
	if err := assertArguments(args, "math.modf", "number"); err != nil {
		return nil, err
	} else if isInt {
		return []any{args[0], 0.0}, nil
	}
	num := toFloat(args[0])
	intPart, frac := math.Modf(num)
	if intPart == num {
		frac = 0 // like Lua, infinities have no fractional part
	}
	return []any{intPart, frac}, nil
}

func stdMathFmod(_ *VM, args []any) ([]any, error) {
	bothInt := isIntArg(args, 0) && isIntArg(args, 1)
	if err := assertArguments(args, "math.fmod", "number", "number"); err != nil {
		return nil, err
	}
	if a, b := toInt(args[0]), toInt(args[1]); bothInt {
		if b == 0 {
			return nil, argumentErr(2, "math.fmod", errors.New("zero"))
		}
		return []any{a % b}, nil
	}
	return []any{math.Mod(toFloat(args[0]), toFloat(args[1]))}, nil
}

func stdMathMax(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "math.max", "number", "~number"); err != nil {
		return nil, err
	}
	var maxRes any
	maxRes = args[0]
	if len(args) > 1 {
		for _, val := range args[1:] {
			if toFloat(maxRes) < toFloat(val) {
				maxRes = val
			}
		}
	}
	return []any{maxRes}, nil
}

func stdMathMin(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "math.min", "number", "~number"); err != nil {
		return nil, err
	}
	var minRes any
	minRes = args[0]
	if len(args) > 1 {
		for _, val := range args[1:] {
			if toFloat(minRes) > toFloat(val) {
				minRes = val
			}
		}
	}
	return []any{minRes}, nil
}

func stdMathRandomSeed(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "math.randomseed", "~number"); err != nil {
		return nil, err
	}
	var x int64
	if len(args) == 0 {
		x = time.Now().Unix()
	} else {
		x = toInt(args[0])
	}
	randSource.Seed(x)
	return []any{x, int64(0)}, nil
}

func stdMathRandom(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "math.random", "~number", "~number"); err != nil {
		return nil, err
	}
	if len(args) == 0 {
		return []any{randSource.Float64()}, nil
	}
	start := int64(1)
	end := toInt(args[0])
	if len(args) > 1 {
		start = end
		end = toInt(args[1])
	}
	return []any{start + randSource.Int63n(end-start)}, nil
}

func stdMathToInteger(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "math.tointeger", "value"); err != nil {
		return nil, err
	} else if ival, isInt := toIntExact(toNumberArg(args[0])); isInt {
		return []any{ival}, nil
	}
	return []any{nil}, nil
}

func stdMathType(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "math.type", "value"); err != nil {
		return nil, err
	}
	switch args[0].(type) {
	case int64:
		return []any{"integer"}, nil
	case float64:
		return []any{"float"}, nil
	default:
		return []any{nil}, nil
	}
}

func stdMathUlt(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "math.ult", "number", "number"); err != nil {
		return nil, err
	}
	a, b := toInt(args[0]), toInt(args[1])
	return []any{a < b}, nil
}

func mathDeg(x float64) float64 {
	return x * 180 / math.Pi
}

func mathRad(x float64) float64 {
	return x * math.Pi / 180
}
