package runtime

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tanema/luaf/internal/bytecode"
	"github.com/tanema/luaf/internal/conf"
	"github.com/tanema/luaf/internal/lerrors"
	"github.com/tanema/luaf/internal/parse"
)

func TestVM_Eval(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		desc      string
		constants []any
		code      []uint32
		fntbl     []*parse.FnProto
		result    []any
		err       error
	}{
		{
			desc:      "MOV",
			constants: []any{int64(23)},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0), bytecode.IAB(bytecode.MOVE, 1, 0), bytecode.IAB(bytecode.RETURN, 0, 3),
			},
			result: []any{int64(23), int64(23)},
		},
		{
			desc:      "LOADK",
			constants: []any{int64(23)},
			code:      []uint32{bytecode.IABx(bytecode.LOADK, 0, 0), bytecode.IAB(bytecode.RETURN, 0, 2)},
			result:    []any{int64(23)},
		},
		// {
		// TODO
		//	desc: "LOADBOOL",
		//	code: []uint32{
		//		bytecode.IAB(bytecode.LOADTRUE, 0, 0), bytecode.IAB(bytecode.LOADFALSE, 1, 0),
		//		bytecode.IAB(bytecode.RETURN, 0, 0), bytecode.IAB(bytecode.RETURN, 0, 3),
		//	},
		//	result: []any{true, false},
		// },
		{
			desc:   "LOADI",
			code:   []uint32{bytecode.IAsBx(bytecode.LOADI, 0, 1274), bytecode.IAB(bytecode.RETURN, 0, 2)},
			result: []any{int64(1274)},
		},
		{
			desc: "LOADNil",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0), bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IAsBx(bytecode.LOADI, 2, 2), bytecode.IAsBx(bytecode.LOADI, 3, 3),
				bytecode.IAsBx(bytecode.LOADI, 4, 4), bytecode.IAsBx(bytecode.LOADI, 5, 5),
				bytecode.IABx(bytecode.LOADNIL, 0, 4), bytecode.IAB(bytecode.RETURN, 0, 7),
			},
			result: []any{nil, nil, nil, nil, nil, int64(5)},
		},
		{
			desc:      "ADD",
			constants: []any{float64(32), float64(112)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1274),
				bytecode.IAsBx(bytecode.LOADI, 1, 72),
				bytecode.IABC(bytecode.ADD, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.ADD, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 42),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.ADD, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 99),
				bytecode.IABC(bytecode.ADD, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(1346), float64(144), float64(74), float64(131)},
		},
		{
			desc:      "ADD incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.ADD, 0, 0, 1, false),
			},
			err: errors.New("cannot __add string and number"),
		},
		{
			desc:      "SUB",
			constants: []any{float64(32), float64(112)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1274),
				bytecode.IAsBx(bytecode.LOADI, 1, 72),
				bytecode.IABC(bytecode.SUB, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.SUB, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 42),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.SUB, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 99),
				bytecode.IABC(bytecode.SUB, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(1202), float64(-80), float64(10), float64(-67)},
		},
		{
			desc:      "SUB incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.SUB, 0, 0, 1, false),
			},
			err: errors.New("cannot __sub string and number"),
		},
		{
			desc:      "MUL",
			constants: []any{float64(32), float64(112)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1274),
				bytecode.IAsBx(bytecode.LOADI, 1, 72),
				bytecode.IABC(bytecode.MUL, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.MUL, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 42),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.MUL, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 99),
				bytecode.IABC(bytecode.MUL, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(91728), float64(3584), float64(1344), float64(3168)},
		},
		{
			desc:      "MUL incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.MUL, 0, 0, 1, false),
			},
			err: errors.New("cannot __mul string and number"),
		},
		{
			desc:      "DIV",
			constants: []any{float64(112), float64(32)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1274),
				bytecode.IAsBx(bytecode.LOADI, 1, 10),
				bytecode.IABC(bytecode.DIV, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.DIV, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 42),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.DIV, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.DIV, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{float64(127.4), float64(3.5), float64(0.375), float64(112)},
		},
		{
			desc:      "DIV incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.DIV, 0, 0, 1, false),
			},
			err: errors.New("cannot __div string and number"),
		},
		{
			desc:      "MOD",
			constants: []any{float64(112), float64(32), "Don't touch me"},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1274),
				bytecode.IAsBx(bytecode.LOADI, 1, 72),
				bytecode.IABC(bytecode.MOD, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.MOD, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 42),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.MOD, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.MOD, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(50), float64(16), float64(42), float64(0)},
		},
		{
			desc:      "MOD incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.MOD, 0, 0, 1, false),
			},
			err: errors.New("cannot __mod string and number"),
		},
		{
			desc:      "POW",
			constants: []any{float64(2), float64(3)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 4),
				bytecode.IABC(bytecode.POW, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.POW, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 2),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.POW, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.POW, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{float64(16), float64(8), float64(4), float64(2)},
		},
		{
			desc:      "POW incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.POW, 0, 0, 1, false),
			},
			err: errors.New("cannot __pow string and number"),
		},
		{
			desc:      "IDIV",
			constants: []any{float64(112), float64(32)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 98),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.IABC(bytecode.IDIV, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.IDIV, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 42),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.IDIV, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.IDIV, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(49), float64(3), float64(0), float64(112)},
		},
		{
			desc:      "IDIV incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.IDIV, 0, 0, 1, false),
			},
			err: errors.New("cannot __idiv string and number"),
		},
		{
			desc:      "BAND",
			constants: []any{float64(2), float64(3)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 4),
				bytecode.IABC(bytecode.BAND, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.BAND, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 2),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.BAND, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.BAND, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(0), int64(2), int64(2), int64(0)},
		},
		{
			desc:      "BAND incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.BAND, 0, 0, 1, false),
			},
			err: errors.New("attempt to perform bitwise operation on a string value"),
		},
		{
			desc:      "BOR",
			constants: []any{float64(2), float64(3)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 4),
				bytecode.IABC(bytecode.BOR, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.BOR, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 2),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.BOR, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.BOR, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(6), int64(3), int64(2), int64(3)},
		},
		{
			desc:      "BOR incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.BOR, 0, 0, 1, false),
			},
			err: errors.New("attempt to perform bitwise operation on a string value"),
		},
		{
			desc:      "BXOR",
			constants: []any{float64(2), float64(3)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 4),
				bytecode.IABC(bytecode.BXOR, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.BXOR, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 2),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.BXOR, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.BXOR, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(6), int64(1), int64(0), int64(3)},
		},
		{
			desc:      "BXOR incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.BXOR, 0, 0, 1, false),
			},
			err: errors.New("attempt to perform bitwise operation on a string value"),
		},
		{
			desc:      "SHL",
			constants: []any{float64(2), float64(3)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 4),
				bytecode.IABC(bytecode.SHL, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.SHL, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 2),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IABC(bytecode.SHL, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.SHL, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(32), int64(16), int64(8), int64(4)},
		},
		{
			desc:      "SHL incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.SHL, 0, 0, 1, false),
			},
			err: errors.New("attempt to perform bitwise operation on a string value"),
		},
		{
			desc:      "SHR",
			constants: []any{float64(100), float64(1)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 100),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.SHR, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.SHR, 1, 1, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 2, 500),
				bytecode.IABx(bytecode.LOADK, 3, 1),
				bytecode.IABC(bytecode.SHR, 2, 2, 3, false),
				bytecode.IABx(bytecode.LOADK, 3, 0),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.SHR, 3, 3, 4, false),
				bytecode.IAB(bytecode.RETURN, 0, 5),
			},
			result: []any{int64(50), int64(50), int64(250), int64(50)},
		},
		{
			desc:      "SHR incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.SHR, 0, 0, 1, false),
			},
			err: errors.New("attempt to perform bitwise operation on a string value"),
		},
		{
			desc:      "UNM",
			constants: []any{float64(200)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 100),
				bytecode.IAB(bytecode.UNM, 0, 0),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IAB(bytecode.UNM, 1, 1),
				bytecode.IAB(bytecode.RETURN, 0, 3),
			},
			result: []any{int64(-100), float64(-200)},
		},
		{
			desc:      "UNM incompatible types",
			constants: []any{"Don't touch me"},
			code:      []uint32{bytecode.IABx(bytecode.LOADK, 0, 0), bytecode.IAB(bytecode.UNM, 0, 0)},
			err:       errors.New("cannot __unm string"),
		},
		{
			desc:      "BNOT",
			constants: []any{float64(100)},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 100),
				bytecode.IAB(bytecode.BNOT, 0, 0),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IAB(bytecode.BNOT, 1, 1),
				bytecode.IAB(bytecode.RETURN, 0, 3),
			},
			result: []any{int64(-101), int64(-101)},
		},
		{
			desc:      "BNOT incompatible types",
			constants: []any{"Don't touch me"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAB(bytecode.BNOT, 0, 0),
			},
			err: errors.New("attempt to perform bitwise operation on a string value"),
		},
		{
			desc:      "NOT",
			constants: []any{float64(0), float64(1), "Don't touch me"},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0), bytecode.IAB(bytecode.NOT, 0, 0), // integer == 0
				bytecode.IAsBx(bytecode.LOADI, 1, 1), bytecode.IAB(bytecode.NOT, 1, 1), // integer != 0
				bytecode.IABx(bytecode.LOADK, 2, 0), bytecode.IAB(bytecode.NOT, 2, 2), // float == 0
				bytecode.IABx(bytecode.LOADK, 3, 1), bytecode.IAB(bytecode.NOT, 3, 3), // float != 0
				bytecode.IABx(bytecode.LOADNIL, 4, 1), bytecode.IAB(bytecode.NOT, 4, 4), // nil
				bytecode.IAB(bytecode.LOADTRUE, 5, 0), bytecode.IAB(bytecode.NOT, 5, 5), // true
				bytecode.IAB(bytecode.LOADFALSE, 6, 0), bytecode.IAB(bytecode.NOT, 6, 6), // false
				bytecode.IABx(bytecode.LOADK, 7, 2), bytecode.IAB(bytecode.NOT, 7, 7), // string
				bytecode.IAB(bytecode.RETURN, 0, 9),
			},
			result: []any{false, false, false, false, true, false, true, false},
		},
		{
			desc:      "CONCAT",
			constants: []any{float64(200), "Don't touch me"},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 100),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.CONCAT, 0, 0, 2, false),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{"100200.0Don't touch me"},
		},
		{
			desc: "EQ is false expecting false should not increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.EQ, 0, 0, 1, false),
				bytecode.IAB(bytecode.RETURN, 0, 3), 0xFFFFFFFF,
			},
			result: []any{int64(2), int64(1)},
		},
		{
			desc: "EQ is true expecting false should increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.EQ, 0, 0, 1, false),
				0xFFFFFFFF, bytecode.IAB(bytecode.RETURN, 0, 3),
			},
			result: []any{int64(1), int64(1)},
		},
		{
			desc: "EQ is true expecting true should not increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.EQ, 1, 0, 1, false),
				bytecode.IAB(bytecode.RETURN, 0, 3), 0xFFFFFFFF,
			},
			result: []any{int64(1), int64(1)},
		},
		{
			desc: "EQ is false expecting true should increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.EQ, 1, 0, 1, false),
				0xFFFFFFFF, bytecode.IAB(bytecode.RETURN, 0, 3),
			},
			result: []any{int64(2), int64(1)},
		},
		{
			desc: "LT is false expecting false should not increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LT, 0, 0, 1, false),
				bytecode.IAB(bytecode.RETURN, 0, 3),
				0xFFFFFFFF,
			},
			result: []any{int64(2), int64(1)},
		},
		{
			desc: "LT is true expecting false should increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LT, 0, 0, 1, false),
				0xFFFFFFFF,
				bytecode.IAB(bytecode.RETURN, 0, 3),
			},
			result: []any{int64(0), int64(1)},
		},
		{
			desc: "LT is true expecting true should not increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LT, 1, 0, 1, false),
				bytecode.IAB(bytecode.RETURN, 0, 3),
				0xFFFFFFFF,
			},
			result: []any{int64(0), int64(1)},
		},
		{
			desc: "LT is false expecting true should increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LT, 1, 0, 1, false),
				0xFFFFFFFF,
				bytecode.IAB(bytecode.RETURN, 0, 3),
			},
			result: []any{int64(2), int64(1)},
		},
		{
			desc:      "LT compare non-number should err",
			constants: []any{"nope"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LT, 1, 0, 1, false),
			},
			err: errors.New("attempt to compare string with number"),
		},
		{
			desc: "LE is false expecting false should not increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LE, 0, 0, 1, false),
				bytecode.IAB(bytecode.RETURN, 0, 3),
				0xFFFFFFFF,
			},
			result: []any{int64(2), int64(1)},
		},
		{
			desc: "LE is true expecting false should increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LE, 0, 0, 1, false),
				0xFFFFFFFF,
				bytecode.IAB(bytecode.RETURN, 0, 3),
			},
			result: []any{int64(0), int64(1)},
		},
		{
			desc: "LE is true expecting true should not increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LE, 1, 0, 1, false),
				bytecode.IAB(bytecode.RETURN, 0, 3),
				0xFFFFFFFF,
			},
			result: []any{int64(0), int64(1)},
		},
		{
			desc: "LE is false expecting true should increment pc",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LE, 1, 0, 1, false),
				0xFFFFFFFF,
				bytecode.IAB(bytecode.RETURN, 0, 3),
			},
			result: []any{int64(2), int64(1)},
		},
		{
			desc:      "LE compare non-number should err",
			constants: []any{"nope"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IABC(bytecode.LE, 1, 0, 1, false),
			},
			err: errors.New("attempt to compare string with number"),
		},
		{
			desc: "TEST is false expecting false should not increment pc",
			code: []uint32{
				bytecode.IAB(bytecode.LOADFALSE, 0, 0),
				bytecode.Test(0, false),
				bytecode.IAB(bytecode.RETURN, 0, 2),
				0xFFFFFFFF,
			},
			result: []any{false},
		},
		{
			desc: "TEST is true expecting false should increment pc",
			code: []uint32{
				bytecode.IAB(bytecode.LOADTRUE, 0, 0),
				bytecode.Test(0, false),
				0xFFFFFFFF,
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{true},
		},
		{
			desc: "TEST is true expecting true should not increment pc",
			code: []uint32{
				bytecode.IAB(bytecode.LOADTRUE, 0, 0),
				bytecode.Test(0, true),
				bytecode.IAB(bytecode.RETURN, 0, 2),
				0xFFFFFFFF,
			},
			result: []any{true},
		},
		{
			desc: "TEST is false expecting true should increment pc",
			code: []uint32{
				bytecode.IAB(bytecode.LOADFALSE, 0, 0),
				bytecode.Test(0, true),
				0xFFFFFFFF,
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{false},
		},
		{
			desc:      "LEN string",
			constants: []any{"test string"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IAB(bytecode.LEN, 0, 0),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{int64(11)},
		},
		{
			desc: "LEN table",
			code: []uint32{
				bytecode.IvABC(bytecode.NEWTABLE, 0, 3, 0, false),
				bytecode.IAsBx(bytecode.LOADI, 1, 21),
				bytecode.IAsBx(bytecode.LOADI, 2, 22),
				bytecode.IAsBx(bytecode.LOADI, 3, 23),
				bytecode.IvABC(bytecode.SETLIST, 0, 4, 1, false),
				bytecode.IAB(bytecode.LEN, 0, 0),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{int64(3)},
		},
		{
			desc:      "LEN others",
			constants: []any{123.0},
			code:      []uint32{bytecode.IABx(bytecode.LOADK, 0, 0), bytecode.IAB(bytecode.LEN, 0, 0)},
			err:       errors.New("attempt to get length of a number"),
		},
		{
			desc:      "SETTABLE",
			constants: []any{"hello", "world"},
			code: []uint32{
				bytecode.IvABC(bytecode.NEWTABLE, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABC(bytecode.SETTABLE, 0, 1, 1, true),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{&Table{val: []any{}, entries: []tableEntry{{key: "hello", val: "world"}}}},
		},
		{
			desc:      "GETTABLE",
			constants: []any{"hello", "world"},
			code: []uint32{
				bytecode.IvABC(bytecode.NEWTABLE, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABC(bytecode.SETTABLE, 0, 1, 1, true),
				bytecode.IABC(bytecode.GETTABLE, 0, 0, 0, true),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{"world"},
		},
		{
			desc: "SETLIST with defined count at zero position",
			code: []uint32{
				bytecode.IvABC(bytecode.NEWTABLE, 0, 3, 0, false),
				bytecode.IAsBx(bytecode.LOADI, 1, 20),
				bytecode.IAsBx(bytecode.LOADI, 2, 20),
				bytecode.IAsBx(bytecode.LOADI, 3, 20),
				bytecode.IvABC(bytecode.SETLIST, 0, 4, 1, false),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{&Table{val: []any{int64(20), int64(20), int64(20)}}},
		},
		{
			desc: "SETLIST with defined count at c position",
			code: []uint32{
				bytecode.IvABC(bytecode.NEWTABLE, 0, 3, 0, false),
				bytecode.IAsBx(bytecode.LOADI, 1, 20),
				bytecode.IAsBx(bytecode.LOADI, 2, 20),
				bytecode.IAsBx(bytecode.LOADI, 3, 20),
				bytecode.IvABC(bytecode.SETLIST, 0, 4, 3, false),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{&Table{val: []any{nil, nil, int64(20), int64(20), int64(20)}}},
		},
		{
			desc:      "RETURN all values",
			constants: []any{"don't touch me", "hello", "world"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IABx(bytecode.LOADK, 1, 1),
				bytecode.IABx(bytecode.LOADK, 2, 2),
				bytecode.IAB(bytecode.RETURN, 1, 0),
			},
			result: []any{"hello", "world"},
		},
		{
			desc:      "RETURN specified return vals",
			constants: []any{"don't touch me", "hello", "world"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IABx(bytecode.LOADK, 1, 1),
				bytecode.IABx(bytecode.LOADK, 2, 2),
				bytecode.IAB(bytecode.RETURN, 1, 3),
			},
			result: []any{"hello", "world"},
		},
		{
			desc:      "RETURN specified return vals more than provided",
			constants: []any{"don't touch me", "hello", "world"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IABx(bytecode.LOADK, 1, 1),
				bytecode.IABx(bytecode.LOADK, 2, 2),
				bytecode.IAB(bytecode.RETURN, 1, 5),
			},
			result: []any{"hello", "world", nil, nil},
		},
		{
			desc:      "RETURN no return values",
			constants: []any{"don't touch me", "hello", "world"},
			code:      []uint32{bytecode.IAB(bytecode.RETURN, 0, 1)},
			result:    []any{},
		},
		{
			desc:      "RETURN  return more values than available",
			constants: []any{"don't touch me", "hello", "world"},
			code:      []uint32{bytecode.IAB(bytecode.RETURN, 0, 5)},
			result:    []any{nil, nil, nil, nil},
		},
		{
			desc:      "RETURN0",
			constants: []any{"don't touch me", "hello", "world"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IABx(bytecode.LOADK, 1, 1),
				bytecode.IABx(bytecode.LOADK, 2, 2),
				bytecode.IAB(bytecode.RETURN0, 0, 0),
			},
			result: []any{},
		},
		{
			desc:      "RETURN1",
			constants: []any{"don't touch me", "hello", "world"},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IABx(bytecode.LOADK, 1, 1),
				bytecode.IABx(bytecode.LOADK, 2, 2),
				bytecode.IAB(bytecode.RETURN1, 1, 0),
			},
			result: []any{"hello"},
		},
		{
			desc: "JMP",
			code: []uint32{
				bytecode.Jump(1),
				0xFFFFFFFF, bytecode.IAB(bytecode.RETURN, 0, 1),
			},
			result: []any{},
		},
		{
			desc: "FOR",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IAsBx(bytecode.LOADI, 2, 10),
				bytecode.IAsBx(bytecode.LOADI, 3, 1),
				bytecode.IABx(bytecode.FORPREP, 1, 2),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.ADD, 0, 0, 4, false),
				bytecode.IABx(bytecode.FORLOOP, 1, 3),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{int64(10)},
		},
		{
			desc:      "FOR with float",
			constants: []any{float64(0), float64(1), float64(10)},
			code: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IABx(bytecode.LOADK, 1, 1), // 1.0
				bytecode.IABx(bytecode.LOADK, 2, 2), // 10.0
				bytecode.IABx(bytecode.LOADK, 3, 1), // 1.0
				bytecode.IABx(bytecode.FORPREP, 1, 2),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.ADD, 0, 0, 4, false),
				bytecode.IABx(bytecode.FORLOOP, 1, 3),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			result: []any{float64(10)},
		},
		{
			desc: "FOR With zero step",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IAsBx(bytecode.LOADI, 2, 10),
				bytecode.IAsBx(bytecode.LOADI, 3, 0),
				bytecode.IABx(bytecode.FORPREP, 1, 2),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.ADD, 0, 0, 4, false),
				bytecode.IABx(bytecode.FORLOOP, 1, 4),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			err: errors.New("'for' step is zero"),
		},
		{
			desc: "FOR bad var",
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0),
				bytecode.IAB(bytecode.LOADTRUE, 1, 0),
				bytecode.IAsBx(bytecode.LOADI, 2, 10),
				bytecode.IAsBx(bytecode.LOADI, 3, 0),
				bytecode.IABx(bytecode.FORPREP, 1, 2),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IABC(bytecode.ADD, 0, 0, 4, false),
				bytecode.IABx(bytecode.FORLOOP, 1, 3),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			err: errors.New("bad 'for' initial value (number expected, got boolean)"),
		},
		{
			desc:      "TFOR",
			constants: []any{"ipairs"},
			code: []uint32{
				bytecode.IvABC(bytecode.NEWTABLE, 0, 4, 0, false),
				bytecode.IAsBx(bytecode.LOADI, 1, 4),
				bytecode.IAsBx(bytecode.LOADI, 2, 3),
				bytecode.IAsBx(bytecode.LOADI, 3, 2),
				bytecode.IAsBx(bytecode.LOADI, 4, 1),
				bytecode.IvABC(bytecode.SETLIST, 0, 5, 1, false),
				bytecode.IAsBx(bytecode.LOADI, 1, 0),
				bytecode.IABC(bytecode.GETTABUP, 2, 0, 0, true),
				bytecode.IAB(bytecode.MOVE, 3, 0),
				bytecode.IABC(bytecode.CALL, 2, 2, 4, false),
				bytecode.Jump(4),
				bytecode.IAB(bytecode.MOVE, 7, 1),
				bytecode.IAB(bytecode.MOVE, 8, 6),
				bytecode.IABC(bytecode.ADD, 7, 7, 8, false),
				bytecode.IAB(bytecode.MOVE, 1, 7),
				bytecode.IAsBx(bytecode.TFORCALL, 2, 2),
				bytecode.IABx(bytecode.TFORLOOP, 3, 6),
				bytecode.IAB(bytecode.MOVE, 2, 1),
				bytecode.IAB(bytecode.RETURN, 2, 2),
			},
			result: []any{int64(10)},
		},
		{
			desc:      "SELF and CLOSURE and CALL",
			constants: []any{"test"},
			code: []uint32{
				bytecode.IvABC(bytecode.NEWTABLE, 0, 0, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.CLOSURE, 2, 0),
				bytecode.IABC(bytecode.SETTABLE, 0, 1, 2, false),
				bytecode.IAB(bytecode.MOVE, 1, 0),
				bytecode.IABC(bytecode.SELF, 1, 1, 0, true),
				bytecode.IABC(bytecode.TAILCALL, 1, 2, 0, false),
				bytecode.IAB(bytecode.RETURN, 0, 1),
			},
			fntbl: []*parse.FnProto{{ByteCodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 42),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			}}},
			result: []any{int64(42)},
		},
		{
			desc:      "GETTABUP and SETTABUP",
			constants: []any{"test"},
			code: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 42),
				bytecode.IABx(bytecode.CLOSURE, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 0),
				bytecode.IABC(bytecode.SETTABUP, 0, 2, 1, false),
				bytecode.IABC(bytecode.GETTABUP, 1, 0, 0, true),
				bytecode.IABC(bytecode.CALL, 1, 1, 2, false),
				bytecode.IAB(bytecode.MOVE, 2, 1),
				bytecode.IAB(bytecode.RETURN, 2, 2),
			},
			fntbl: []*parse.FnProto{{
				ByteCodes: []uint32{
					bytecode.IAB(bytecode.GETUPVAL, 0, 0),
					bytecode.IAB(bytecode.RETURN, 0, 2),
				},
				UpIndexes: []parse.Upindex{{Name: "a", FromStack: true, Index: 0}},
			}},
			result: []any{int64(42)},
		},
		{
			desc: "GETUPVAL and SETUPVAL closed upval",
			code: []uint32{
				bytecode.IABx(bytecode.CLOSURE, 0, 0),
				bytecode.IABC(bytecode.CALL, 0, 1, 2, false),
				bytecode.IABC(bytecode.CALL, 0, 1, 2, false),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			fntbl: []*parse.FnProto{{
				ByteCodes: []uint32{
					bytecode.IAsBx(bytecode.LOADI, 1, 42),
					bytecode.IABx(bytecode.CLOSURE, 0, 0),
					bytecode.IAB(bytecode.CLOSE, 1, 0),
					bytecode.IAB(bytecode.RETURN, 0, 2),
				},
				FnTable: []*parse.FnProto{{
					ByteCodes: []uint32{
						bytecode.IAsBx(bytecode.LOADI, 0, 32),
						bytecode.IAB(bytecode.SETUPVAL, 0, 0),
						bytecode.IAB(bytecode.GETUPVAL, 0, 0),
						bytecode.IAB(bytecode.RETURN, 0, 2),
					},
					UpIndexes: []parse.Upindex{{Name: "a", FromStack: true, Index: 1}},
				}},
			}},
			result: []any{int64(32)},
		},
		{
			desc: "VARARG all args",
			code: []uint32{
				bytecode.IABx(bytecode.CLOSURE, 0, 0),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IAsBx(bytecode.LOADI, 2, 2),
				bytecode.IAsBx(bytecode.LOADI, 3, 3),
				bytecode.IABC(bytecode.CALL, 0, 4, 2, false),
				bytecode.IAB(bytecode.RETURN, 0, 2),
			},
			fntbl: []*parse.FnProto{{
				ByteCodes: []uint32{
					bytecode.IvABC(bytecode.NEWTABLE, 0, 1, 0, false),
					bytecode.IAB(bytecode.VARARG, 1, 0),
					bytecode.IvABC(bytecode.SETLIST, 0, 0, 1, false),
					bytecode.IAB(bytecode.RETURN, 0, 2),
				},
			}},
			result: []any{&Table{
				val: []any{int64(1), int64(2), int64(3)},
			}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()

			vm, err := New(context.Background(), conf.New())
			require.NoError(t, err)
			value, err := vm.Eval(withStackSize(&parse.FnProto{
				Constants: tc.constants,
				ByteCodes: tc.code,
				FnTable:   tc.fntbl,
			}))
			if tc.err == nil {
				require.NoError(t, err)
				assert.Equal(t, tc.result, value, "result value not equal")
			} else {
				require.ErrorContains(t, err, tc.err.Error())
				require.Nil(t, value)
			}
		})
	}
}

func TestVM_StackIsCleanAfterRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		desc string
		src  string
	}{
		{desc: "arithmetic metamethod", src: `
			local t = setmetatable({}, {__add = function(a, b) return 10 end, __unm = function() return -1 end})
			local x = t + 1
			assert(x == 10 and -t == -1)`},
		{desc: "index and newindex metamethods", src: `
			local log = {}
			local t = setmetatable({}, {
				__index = function(_, k) return k .. "!" end,
				__newindex = function(_, k, v) log[#log + 1] = k end,
			})
			t.a = 1
			assert(t.b == "b!" and log[1] == "a")`},
		{desc: "comparison and length metamethods", src: `
			local mt = {__eq = function() return true end, __lt = function() return true end, __len = function() return 7 end}
			local a, b = setmetatable({}, mt), setmetatable({}, mt)
			assert(a == b and a < b and #a == 7)`},
		{desc: "concat with metamethod", src: `
			local t = setmetatable({}, {__concat = function(a, b) return "meta" end})
			assert(("a" .. 1 .. "b" .. 2.5) == "a1b2.5")
			assert(("x" .. t) == "meta")`},
		{desc: "call metamethod", src: `
			local t = setmetatable({}, {__call = function(self, a, b) return a + b end})
			assert(t(1, 2) == 3)`},
		{desc: "table constructor", src: `
			local function f() local t = {1, 2, 3, 4, 5} return t end
			assert(#f() == 5)`},
		{desc: "fewer results than requested", src: `
			local function one() return 1 end
			local function fill() local a, b, c, d = 9, 9, 9, 9 return a end
			fill()
			local x, y, z = one()
			assert(x == 1 and y == nil and z == nil)`},
		{desc: "more results than requested", src: `
			local function three() return 1, 2, 3 end
			local a = three()
			local t = {three()}
			assert(a == 1 and #t == 3)`},
		{desc: "varargs", src: `
			local function v(...) return select('#', ...), ... end
			local n, a, b = v(1, nil, 3)
			assert(n == 3 and a == 1 and b == nil)`},
		{desc: "tail calls", src: `
			local function loop(n) if n == 0 then return "done" end return loop(n - 1) end
			assert(loop(1000) == "done")`},
		{desc: "generic for", src: `
			local sum = 0
			for _, v in ipairs({1, 2, 3}) do sum = sum + v end
			for _, v in pairs({a = 1}) do sum = sum + v end
			assert(sum == 7)`},
		{desc: "errors unwind frames", src: `
			local ok = pcall(function() local a, b, c = {}, {}, {} error("x") end)
			local ok2, msg = xpcall(function() return nil + 1 end, function(m) return "handled" end)
			assert(not ok and not ok2 and msg == "handled")`},
		{desc: "error inside metamethod", src: `
			local t = setmetatable({}, {__add = function() error("boom") end})
			assert(not pcall(function() return t + 1 end))`},
		{desc: "to be closed variables", src: `
			local closed = false
			do local c <close> = setmetatable({}, {__close = function() closed = true end}) end
			assert(closed)`},
		{desc: "coroutines", src: `
			local co = coroutine.wrap(function(a) local b = coroutine.yield(a + 1) return b * 2 end)
			assert(co(1) == 2 and co(5) == 10)`},
	}

	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()
			vm, err := New(context.Background(), conf.New())
			require.NoError(t, err)
			require.NoError(t, vm.Run("test", tc.src))
			assert.Equal(t, int64(0), vm.top)
			for i, val := range vm.Stack {
				assert.Nil(t, val, "stack index %d was not cleared", i)
			}
		})
	}
}

func TestVM_setTop(t *testing.T) {
	t.Parallel()

	t.Run("raising grows the stack and keeps values", func(t *testing.T) {
		t.Parallel()
		vm := &VM{Stack: []any{"a", nil}, top: 1}
		require.NoError(t, vm.setTop(10))
		assert.Equal(t, int64(10), vm.top)
		assert.Greater(t, len(vm.Stack), 10)
		assert.Equal(t, "a", vm.Stack[0])
	})

	t.Run("lowering clears the slots above top", func(t *testing.T) {
		t.Parallel()
		vm := &VM{Stack: []any{"a", "b", "c", nil}, top: 3}
		require.NoError(t, vm.setTop(1))
		assert.Equal(t, int64(1), vm.top)
		assert.Equal(t, []any{"a", nil, nil, nil}, vm.Stack)
	})

	t.Run("truncate does nothing above top", func(t *testing.T) {
		t.Parallel()
		vm := &VM{Stack: []any{"a", nil, nil}, top: 1}
		vm.truncate(2)
		assert.Equal(t, int64(1), vm.top)
		assert.Equal(t, []any{"a", nil, nil}, vm.Stack)
	})
}

func withStackSize(fn *parse.FnProto) *parse.FnProto {
	fn.MaxStackSize = max(bytecode.StackSize(fn.ByteCodes), fn.Arity)
	for _, nested := range fn.FnTable {
		withStackSize(nested)
	}
	return fn
}

func TestVM_call(t *testing.T) {
	t.Parallel()
	t.Run("Go Func call", func(t *testing.T) {
		t.Parallel()
		fn := Fn("testFn", func(_ *VM, params []any) ([]any, error) {
			assert.Len(t, params, 3)
			return append(params, int64(42)), nil
		})

		vm, err := New(context.Background(), conf.New())
		require.NoError(t, err)
		vm.callDepth = 20
		vm.top = 32

		res, err := vm.call(fn, []any{"one", int64(2), float64(3)})
		require.NoError(t, err)
		assert.Equal(t, []any{"one", int64(2), float64(3), int64(42)}, res)
		assert.Equal(t, int64(20), vm.callDepth)
		assert.Equal(t, int64(32), vm.top)
	})

	t.Run("closure call", func(t *testing.T) {
		t.Parallel()

		fn := &Closure{
			val: withStackSize(&parse.FnProto{
				Constants: []any{float64(32), float64(112), "Don't touch me"},
				ByteCodes: []uint32{
					bytecode.IAsBx(bytecode.LOADI, 0, 1274),
					bytecode.IAsBx(bytecode.LOADI, 1, 72),
					bytecode.IABC(bytecode.ADD, 0, 0, 1, false),
					bytecode.IABx(bytecode.LOADK, 1, 0),
					bytecode.IABx(bytecode.LOADK, 2, 1),
					bytecode.IABC(bytecode.ADD, 1, 1, 2, false),
					bytecode.IAsBx(bytecode.LOADI, 2, 42),
					bytecode.IABx(bytecode.LOADK, 3, 0),
					bytecode.IABC(bytecode.ADD, 2, 2, 3, false),
					bytecode.IABx(bytecode.LOADK, 3, 0),
					bytecode.IAsBx(bytecode.LOADI, 4, 99),
					bytecode.IABC(bytecode.ADD, 3, 3, 4, false),
					bytecode.IAB(bytecode.RETURN, 0, 0),
				},
			}),
		}

		vm, err := New(context.Background(), conf.New())
		require.NoError(t, err)
		vm.callDepth = 20
		vm.top = 32

		res, err := vm.call(fn, []any{})
		require.NoError(t, err)
		assert.Equal(t, []any{int64(1346), float64(144), float64(74), float64(131), int64(99)}, res)
		assert.Equal(t, int64(20), vm.callDepth)
		assert.Equal(t, int64(32), vm.top)
	})

	t.Run("Trying to call something not callable", func(t *testing.T) {
		t.Parallel()
		vm, err := New(context.Background(), conf.New())
		require.NoError(t, err)
		_, err = vm.call(int64(22), []any{})
		assert.Error(t, err)
	})
}

func TestVM_LoopClosures(t *testing.T) {
	t.Parallel()

	run := func(t *testing.T, src string) []any {
		t.Helper()
		fn, err := parse.Parse("test", strings.NewReader(src), parse.ModeText, conf.New())
		require.NoError(t, err)
		vm, err := New(context.Background(), conf.New())
		require.NoError(t, err)
		result, err := vm.Eval(fn)
		require.NoError(t, err)
		return result
	}

	t.Run("numeric for closes over a fresh loop variable each iteration", func(t *testing.T) {
		t.Parallel()
		//nolint:dupword
		result := run(t, `
			local fns = {}
			for i = 1, 3 do
				fns[i] = function() return i end
			end
			return fns[1](), fns[2](), fns[3]()
		`)
		assert.Equal(t, []any{int64(1), int64(2), int64(3)}, result)
	})

	t.Run("generic for closes over fresh loop variables each iteration", func(t *testing.T) {
		t.Parallel()
		//nolint:dupword
		result := run(t, `
			local fns = {}
			for i, v in ipairs({10, 20, 30}) do
				fns[i] = function() return v end
			end
			return fns[1](), fns[2](), fns[3]()
		`)
		assert.Equal(t, []any{int64(10), int64(20), int64(30)}, result)
	})

	t.Run("goto-based loop closes over a fresh local each iteration", func(t *testing.T) {
		t.Parallel()
		result := run(t, `
			local fns = {}
			local i = 0
			::top::
			i = i + 1
			local x = i
			fns[i] = function() return x end
			if i < 3 then goto top end
			return fns[1](), fns[2](), fns[3]()
		`)
		assert.Equal(t, []any{int64(1), int64(2), int64(3)}, result)
	})
}

func TestVM_Ternary(t *testing.T) {
	t.Parallel()

	fn, err := parse.Parse("test", strings.NewReader(`
		local none, no, yes, i = nil, false, 0, 5
		return none ? "t" : "f",
			no ? "t" : "f",
			yes ? "t" : "f",
			(yes and not no) ? "t" : "f",
			(i < 3) ? "t" : "f",
			(none or yes) ? "t" : "f"
	`), parse.ModeText, conf.New())
	require.NoError(t, err)
	vm, err := New(context.Background(), conf.New())
	require.NoError(t, err)
	result, err := vm.Eval(fn)
	require.NoError(t, err)
	assert.Equal(t, []any{"f", "f", "t", "t", "f", "t"}, result)
}

func TestVM_ErrorTraceback(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		src  string
		want []string
	}{
		"error keeps the raising function": {
			src:  "local function raiser()\n  error('boom')\nend\nraiser()",
			want: []string{"\ttest:2: in raiser", "\ttest:4: in main"},
		},
		"runtime error includes the erroring function": {
			src:  "local function nilIndex()\n  local x = nil\n  return x.y\nend\nnilIndex()",
			want: []string{"\ttest:3: in nilIndex", "\ttest:5: in main"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fn, err := parse.Parse("test", strings.NewReader(tc.src), parse.ModeText, conf.New())
			require.NoError(t, err)
			vm, err := New(context.Background(), conf.New())
			require.NoError(t, err)
			_, err = vm.Eval(fn)
			luaErr, ok := errors.AsType[*lerrors.Error](err)
			require.True(t, ok, err)
			assert.Equal(t, tc.want, luaErr.Traceback)
		})
	}
}

func TestVM_CallVarargLeak(t *testing.T) {
	t.Parallel()

	run := func(t *testing.T, src string) []any {
		t.Helper()
		fn, err := parse.Parse("test", strings.NewReader(src), parse.ModeText, conf.New())
		require.NoError(t, err)
		vm, err := New(context.Background(), conf.New())
		require.NoError(t, err)
		result, err := vm.Eval(fn)
		require.NoError(t, err)
		return result
	}

	result := run(t, `
		local function capture(...)
			return ...
		end
		local x
		for i = 1, 2 do
			x = i
		end
		return capture(x)
	`)
	assert.Equal(t, []any{int64(2)}, result)
}

func TestVM_ExplistWantExcess(t *testing.T) {
	t.Parallel()

	run := func(t *testing.T, src string) []any {
		t.Helper()
		fn, err := parse.Parse("test", strings.NewReader(src), parse.ModeText, conf.New())
		require.NoError(t, err)
		vm, err := New(context.Background(), conf.New())
		require.NoError(t, err)
		result, err := vm.Eval(fn)
		require.NoError(t, err)
		return result
	}

	t.Run("local declaration with more values than names", func(t *testing.T) {
		t.Parallel()
		result := run(t, `
			local order = {}
			local function mark(n) table.insert(order, n) return n end
			local a, b = mark(1), mark(2), mark(3)
			return a, b, table.concat(order, ",")
		`)
		assert.Equal(t, []any{int64(1), int64(2), "1,2,3"}, result)
	})

	t.Run("assignment with more values than targets", func(t *testing.T) {
		t.Parallel()
		result := run(t, `
			local order = {}
			local function mark(n) table.insert(order, n) return n end
			local a, b
			a, b = mark(1), mark(2), mark(3)
			return a, b, table.concat(order, ",")
		`)
		assert.Equal(t, []any{int64(1), int64(2), "1,2,3"}, result)
	})

	t.Run("generic for with more values than the f,s,control,closing values", func(t *testing.T) {
		t.Parallel()
		result := run(t, `
			local order = {}
			local function mark(n, ret) table.insert(order, n) return ret end
			local t = {10, 20}
			local seen = {}
			for k in mark(1, next), mark(2, t), mark(3, nil), mark(4, nil), mark(5, "unused") do
				seen[#seen+1] = k
			end
			return table.concat(order, ","), table.concat(seen, ",")
		`)
		assert.Equal(t, []any{"1,2,3,4,5", "1,2"}, result)
	})
}

func TestVM_FrameReuse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		desc string
		src  string
		want []any
	}{
		{desc: "recursion", want: []any{int64(610)}, src: `
			local function fib(n) if n < 2 then return n end return fib(n-1) + fib(n-2) end
			return fib(15)`},
		{desc: "mutual recursion", want: []any{true, false}, src: `
			local isOdd
			local function isEven(n) if n == 0 then return true end return isOdd(n-1) end
			function isOdd(n) if n == 0 then return false end return isEven(n-1) end
			return isEven(100), isEven(51)`},
		{desc: "tail calls deeper than the call depth limit", want: []any{int64(1000)}, src: `
			local function count(n, acc) if n == 0 then return acc end return count(n-1, acc+1) end
			return count(1000, 0)`},
		{desc: "upvalues outlive reused frames", want: []any{"1,2,3"}, src: `
			local fns = {}
			local function make(n)
				local v = n
				fns[n] = function() return v end
				return v
			end
			for i = 1, 3 do make(i) end
			local function noise(n) return n > 0 and noise(n-1) end
			noise(10)
			return fns[1]() .. "," .. fns[2]() .. "," .. fns[3]()`},
		{desc: "to-be-closed values in reused frames", want: []any{int64(5)}, src: `
			local closed = 0
			local mt = {__close = function() closed = closed + 1 end}
			local function use() local x <close> = setmetatable({}, mt) return 1 end
			for _ = 1, 5 do use() end
			return closed`},
		{desc: "error unwinding through pcall", want: []any{false, int64(55)}, src: `
			local function boom(n) if n == 0 then error("x") end return boom(n-1) + 1 end
			local ok = pcall(boom, 20)
			local function sum(n) if n == 0 then return 0 end return n + sum(n-1) end
			return ok, sum(10)`},
		{desc: "coroutine yields mid chain", want: []any{"a1,a2,a3,done"}, src: `
			local function inner(tag)
				coroutine.yield(tag .. 1)
				coroutine.yield(tag .. 2)
				return tag .. 3
			end
			local function outer(tag) return (inner(tag)) end
			local co = coroutine.wrap(function() coroutine.yield(outer("a")) return "done" end)
			local function noise(n) return n > 0 and noise(n-1) end
			local out = {}
			for _ = 1, 4 do noise(10) out[#out+1] = co() end
			return table.concat(out, ",")`},
		{desc: "pcall resumed after a yield", want: []any{true, "r", false}, src: `
			local co = coroutine.create(function()
				local ok, v = pcall(function() return coroutine.yield() end)
				local bad = pcall(function() coroutine.yield() error("e") end)
				return ok, v, bad
			end)
			coroutine.resume(co)
			coroutine.resume(co, "r")
			local _, ok, v, bad = coroutine.resume(co)
			return ok, v, bad`},
		{desc: "close yielding during return", want: []any{"y", int64(7)}, src: `
			local co = coroutine.wrap(function()
				local function f()
					local x <close> = setmetatable({}, {__close = function() coroutine.yield("y") end})
					return 7
				end
				return f()
			end)
			return co(), co()`},
	}
	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()
			fn, err := parse.Parse("test", strings.NewReader(tc.src), parse.ModeText, conf.New())
			require.NoError(t, err)
			vm, err := New(context.Background(), conf.New())
			require.NoError(t, err)
			result, err := vm.Eval(fn)
			require.NoError(t, err)
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestVM_TailCallAfterYieldInPcall(t *testing.T) {
	t.Parallel()

	tests := []struct {
		desc string
		src  string
		want []any
	}{
		{desc: "returns through pcall", want: []any{true, "tail"}, src: `
			local function id(...) return ... end
			local co = coroutine.wrap(function()
				local ok, v = pcall(function() coroutine.yield() return id("tail") end)
				return ok, v
			end)
			co()
			return co()`},
		{desc: "chain of tail calls", want: []any{true, int64(0)}, src: `
			local function down(n) if n == 0 then return n end return down(n-1) end
			local co = coroutine.wrap(function()
				local ok, v = pcall(function() coroutine.yield() return down(10) end)
				return ok, v
			end)
			co()
			return co()`},
		{desc: "error is caught by pcall", want: []any{false, true}, src: `
			local function boom() error("boom") end
			local co = coroutine.wrap(function()
				local ok, e = pcall(function() coroutine.yield() return boom() end)
				return ok, string.find(e, "boom") ~= nil
			end)
			co()
			return co()`},
		{desc: "error goes through the xpcall handler", want: []any{false, "handled"}, src: `
			local function boom() error("boom") end
			local co = coroutine.wrap(function()
				local ok, v = xpcall(function() coroutine.yield() return boom() end, function() return "handled" end)
				return ok, v
			end)
			co()
			return co()`},
	}
	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()
			fn, err := parse.Parse("test", strings.NewReader(tc.src), parse.ModeText, conf.New())
			require.NoError(t, err)
			vm, err := New(context.Background(), conf.New())
			require.NoError(t, err)
			result, err := vm.Eval(fn)
			require.NoError(t, err)
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestVM_FramePool(t *testing.T) {
	t.Parallel()

	newVM := func(t *testing.T) *VM {
		t.Helper()
		vm, err := New(context.Background(), conf.New())
		require.NoError(t, err)
		return vm
	}

	t.Run("pool grows to the deepest call and is reused", func(t *testing.T) {
		t.Parallel()
		fn, err := parse.Parse("test", strings.NewReader(`
			local function down(n) if n == 0 then return 0 end return down(n-1) + 1 end
			return down(50)`), parse.ModeText, conf.New())
		require.NoError(t, err)
		vm := newVM(t)
		_, err = vm.Eval(fn)
		require.NoError(t, err)
		size := len(vm.framePool)
		assert.GreaterOrEqual(t, size, 50)
		_, err = vm.Eval(fn)
		require.NoError(t, err)
		assert.LessOrEqual(t, len(vm.framePool), size+1)
	})

	t.Run("allocated frames are reset", func(t *testing.T) {
		t.Parallel()
		vm := newVM(t)
		f := vm.allocFrame()
		f.pc, f.finish, f.protected, f.handler = 3, true, true, "h"
		f.openBrokers = append(f.openBrokers, &upvalueBroker{})
		f.tbcValues = append(f.tbcValues, 1)
		vm.releaseFrame(f)
		reused := vm.allocFrame()
		require.Same(t, f, reused)
		assert.Equal(t, int64(0), reused.pc)
		assert.False(t, reused.finish || reused.protected || reused.released)
		assert.Nil(t, reused.handler)
		assert.Empty(t, reused.openBrokers)
		assert.Empty(t, reused.tbcValues)
	})

	t.Run("double release panics with luafdebug", func(t *testing.T) {
		t.Parallel()
		if !checkStack {
			t.Skip("only checked with luafdebug")
		}
		vm := newVM(t)
		f := vm.allocFrame()
		vm.releaseFrame(f)
		assert.Panics(t, func() { vm.releaseFrame(f) })
	})
}

func TestEnsureSize(t *testing.T) {
	t.Parallel()
	a := []string{}
	assert.Empty(t, a)
	ensureSize(&a, 5)
	assert.Len(t, a, 6)
	a[5] = "did it"
}

func TestVM_CancelInterruptsRunningCode(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"while true do end",
		"coroutine.wrap(function() while true do end end)()",
	} {
		t.Run(src, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			vm, err := New(ctx, conf.New())
			require.NoError(t, err)
			fn, err := parse.Parse("test", strings.NewReader(src), parse.ModeText, conf.New())
			require.NoError(t, err)

			done := make(chan error, 1)
			go func() {
				_, err := vm.Eval(fn)
				done <- err
			}()
			cancel()
			select {
			case err := <-done:
				require.Error(t, err)
				assert.Contains(t, err.Error(), "vm interrupted")
			case <-time.After(5 * time.Second):
				t.Fatal("eval was not interrupted by cancelling the context")
			}
		})
	}
}
