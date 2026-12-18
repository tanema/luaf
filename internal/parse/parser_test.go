package parse

import (
	"bytes"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tanema/luaf/internal/bytecode"
	"github.com/tanema/luaf/internal/conf"
	"github.com/tanema/luaf/internal/ldoc"
	"github.com/tanema/luaf/internal/types"
)

type TestFn struct {
	description  string
	input        string
	locals       []*Local
	upindexes    []Upindex
	constants    []any
	bytecodes    []uint32
	stackpointer uint8
	afterAssert  func(t *testing.T, p *Parser, fn *FnProto)
}

func TestParser(t *testing.T) {
	_envUpIndex := Upindex{
		FromStack: true,
		Name:      _ENVName,
		Index:     0,
		typeDefn: &types.Table{
			KeyDefn:   types.Any,
			ValDefn:   types.Any,
			FieldDefn: map[string]types.Definition{},
		},
	}

	t.Parallel()
	testcases := []TestFn{
		{
			description: "parser config",
			input: `---@disable stringarith,globals
---@enable requireonly,readonlyenv,strict`,
			afterAssert: func(t *testing.T, p *Parser, _ *FnProto) {
				t.Helper()
				assert.False(t, p.config.StringArith)
				assert.False(t, p.config.Globals)
				assert.True(t, p.config.ReadOnlyEnv)
				assert.True(t, p.config.RequireOnly)
				assert.True(t, p.config.Strict)
			},
		},
		{
			description: "suffix expression",
			input:       `class.name:foo(bar)`,
			constants:   []any{"class", "name", "foo", "bar"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true),
				bytecode.IABC(bytecode.GETTABLE, 0, 0, 1, true),
				bytecode.IABC(bytecode.SELF, 0, 0, 2, true),
				bytecode.IABC(bytecode.GETTABUP, 2, 0, 3, true),
				bytecode.IABC(bytecode.CALL, 0, 3, 2, false),
			},
			stackpointer: 1,
		},
		{
			description: "index assign",
			input:       `table.window = 23`,
			constants:   []any{"table", "window"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 23),
				bytecode.IABC(bytecode.GETTABUP, 1, 0, 0, true),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.SETTABLE, 1, 2, 0, false),
			},
			stackpointer: 3,
		},
		{
			description: "assignment attributes",
			input:       `local a <const> = 42`,
		},
		{
			description: "const assignment",
			input:       `const a = 42`,
		},
		{
			description: "folded const as an index key",
			input: `local k <const> = "key"
local t = {}
t.x = t[k]`,
			locals:    []*Local{{name: "t", typeDefn: types.NewTable(), startPC: 1, endPC: -1}},
			constants: []any{"key", "x"},
			bytecodes: []uint32{
				bytecode.IvABC(bytecode.NEWTABLE, 0, 0, 0, false),
				bytecode.IABC(bytecode.GETTABLE, 1, 0, 0, true),
				bytecode.IABx(bytecode.LOADK, 2, 1),
				bytecode.IABC(bytecode.SETTABLE, 0, 2, 1, false),
			},
			stackpointer: 3,
		},
		{
			description: "folded const in a local list",
			input:       `local a <const>, b, c <const> = 1, 2, {}`,
			locals: []*Local{
				{name: "b", typeDefn: types.Number, startPC: 1, endPC: -1},
				{name: "c", attrConst: true, typeDefn: types.NewTable(), register: 1, startPC: 2, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.IvABC(bytecode.NEWTABLE, 1, 0, 0, false),
			},
			stackpointer: 2,
		},
		{
			description: "numeric left operands of + and * are swapped",
			input: `local a = ...
local b, c = 1 + a, 2.5 * a`,
			locals: []*Local{
				{name: "a", typeDefn: types.Any, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Number, register: 1, startPC: 3, endPC: -1},
				{name: "c", typeDefn: types.Number, register: 2, startPC: 5, endPC: -1},
			},
			constants: []any{2.5},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.VARARG, 0, 2, 0, false),
				bytecode.IAB(bytecode.MOVE, 1, 0),
				bytecode.IABsC(bytecode.ADDI, 1, 1, 1, true),
				bytecode.IAB(bytecode.MOVE, 2, 0),
				bytecode.IABC(bytecode.MULK, 2, 2, 0, true),
			},
			stackpointer: 3,
		},
		{
			description: "integer left operands of bitwise operators and << are swapped",
			input: `local a = ...
local b, c = 3 & a, 1 << a`,
			locals: []*Local{
				{name: "a", typeDefn: types.Any, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Number, register: 1, startPC: 3, endPC: -1},
				{name: "c", typeDefn: types.Number, register: 2, startPC: 5, endPC: -1},
			},
			constants: []any{int64(3)},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.VARARG, 0, 2, 0, false),
				bytecode.IAB(bytecode.MOVE, 1, 0),
				bytecode.IABC(bytecode.BANDK, 1, 1, 0, true),
				bytecode.IAB(bytecode.MOVE, 2, 0),
				bytecode.IABsC(bytecode.SHLI, 2, 2, 1, true),
			},
			stackpointer: 3,
		},
		{
			description: "integral floats load without a constant",
			input:       `local a, b, c = 2.0, -0.0, 2.5`,
			locals: []*Local{
				{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Number, register: 1, startPC: 2, endPC: -1},
				{name: "c", typeDefn: types.Number, register: 2, startPC: 3, endPC: -1},
			},
			constants: []any{math.Copysign(0, -1), 2.5},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADF, 0, 2),
				bytecode.IABx(bytecode.LOADK, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 1),
			},
			stackpointer: 3,
		},
		{
			description: "folded const in a closure is not an upvalue",
			input: `local k <const> = 5
local function f() return k end`,
			locals:       []*Local{{name: "f", typeDefn: &types.Function{}, startPC: 0, endPC: -1}},
			bytecodes:    []uint32{bytecode.IABx(bytecode.CLOSURE, 0, 0)},
			stackpointer: 1,
			afterAssert: func(t *testing.T, _ *Parser, fn *FnProto) {
				t.Helper()
				assert.Empty(t, fn.FnTable[0].UpIndexes)
				assert.Equal(t, bytecode.IAsBx(bytecode.LOADI, 0, 5), fn.FnTable[0].ByteCodes[0])
			},
		},
		{
			description: "local multiple assignment",
			input:       `local a, b, c = 1, true, "abcd"`,
			locals: []*Local{
				{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Bool, register: 1, startPC: 2, endPC: -1},
				{name: "c", typeDefn: types.String, register: 2, startPC: 3, endPC: -1},
			},
			constants: []any{"abcd"},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAB(bytecode.LOADTRUE, 1, 0),
				bytecode.IABx(bytecode.LOADK, 2, 0),
			},
			stackpointer: 3,
		},
		{
			description: "multiple assignment",
			input:       `a, b, c = 1, true, "defg"`,
			constants:   []any{"defg", "a", "b", "c"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),             // 1
				bytecode.IAB(bytecode.LOADTRUE, 1, 0),            // true
				bytecode.IABx(bytecode.LOADK, 2, 0),              // "defg"
				bytecode.IABC(bytecode.GETUPVAL, 3, 0, 0, false), // ENV
				bytecode.IABC(bytecode.GETUPVAL, 4, 0, 0, false), // ENV
				bytecode.IABC(bytecode.GETUPVAL, 5, 0, 0, false), // ENV
				bytecode.IABx(bytecode.LOADK, 6, 1),              // a
				bytecode.IABC(bytecode.SETTABLE, 3, 6, 0, false), // ENV[a] = 1
				bytecode.IABx(bytecode.LOADK, 7, 2),              // b
				bytecode.IABC(bytecode.SETTABLE, 4, 7, 1, false), // ENV[b] = true
				bytecode.IABx(bytecode.LOADK, 8, 3),              // c
				bytecode.IABC(bytecode.SETTABLE, 5, 8, 2, false), // ENV[c] = "defg"
			},
			stackpointer: 9,
		},
		{
			description: "local function assignment",
			input: `local greeting = "hello world"
local function testFn(a, b, ...)
	print(greeting)
end
testFn()
`,
			locals: []*Local{
				{name: "greeting", upvalRef: true, typeDefn: types.String, startPC: 1, endPC: -1},
				{name: "testFn", typeDefn: &types.Function{}, register: 1, startPC: 1, endPC: -1},
			},
			constants: []any{"hello world"},
			upindexes: []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.IABx(bytecode.CLOSURE, 1, 0),
				bytecode.IAB(bytecode.MOVE, 2, 1),
				bytecode.IABC(bytecode.CALL, 2, 1, 2, false),
			},
			stackpointer: 3,
			afterAssert: func(t *testing.T, _ *Parser, fn *FnProto) {
				t.Helper()
				testFn := fn.FnTable[0]
				assert.Equal(t, int64(2), testFn.Arity)
				assert.Equal(t, []any{"print"}, testFn.Constants)
				compareFn(t, TestFn{
					locals: []*Local{
						{name: "a", typeDefn: types.Any, endPC: 4},
						{name: "b", typeDefn: types.Any, register: 1, endPC: 4},
					},
					constants: []any{"print"},
					upindexes: []Upindex{
						{FromStack: false, Name: _ENVName, Index: 0, typeDefn: types.NewTable()},
						{FromStack: true, Name: "greeting", Index: 0, typeDefn: types.String},
					},
					bytecodes: []uint32{
						bytecode.IABC(bytecode.GETTABUP, 2, 0, 0, true),
						bytecode.IABC(bytecode.GETUPVAL, 3, 1, 0, false),
						bytecode.IABC(bytecode.CALL, 2, 2, 2, false),
						bytecode.Return(0, 0),
					},
					stackpointer: 2,
				}, testFn)
			},
		},
		{
			description: "const function assignment",
			input:       `const function hello() end`,
			locals: []*Local{
				{name: "hello", attrConst: true, typeDefn: &types.Function{}, register: 0, startPC: 0, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IABx(bytecode.CLOSURE, 0, 0),
			},
			stackpointer: 1,
		},
		{
			description: "func stat",
			input: `local greet = "hello world"
function tbl.robot:testFn()
	print(hello)
end
testFn()
`,
			locals: []*Local{
				{name: "greet", upvalRef: false, typeDefn: types.String, startPC: 1, endPC: -1},
			},
			constants: []any{"hello world", "tbl", "robot", "testFn"},
			upindexes: []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),              // "hello world"
				bytecode.IABx(bytecode.CLOSURE, 1, 0),            // function
				bytecode.IABC(bytecode.GETTABUP, 2, 0, 1, true),  // ENV[tbl]
				bytecode.IABC(bytecode.GETTABLE, 2, 2, 2, true),  // tbl["robot"]
				bytecode.IABx(bytecode.LOADK, 3, 3),              // testFn
				bytecode.IABC(bytecode.SETTABLE, 2, 3, 1, false), // tbl["robot"]["testFn"] = function
				bytecode.IABC(bytecode.GETTABUP, 1, 0, 3, true),  // ENV["testFn"] # this is bad lua but accurate bytecode
				bytecode.IABC(bytecode.CALL, 1, 1, 2, false),     // ENV["testFn"]()
			},
			stackpointer: 2,
		},
		{
			description: "plain return",
			input:       `return 42`,
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 42),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "nil coalesce",
			input:       `return a ?? 1`,
			constants:   []any{"a"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true),
				bytecode.IABx(bytecode.LOADNIL, 1, 0),
				bytecode.IABC(bytecode.EQ, 0, 0, 1, false),
				bytecode.Jump(1),
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "nil coalesce folds nil lhs",
			input:       `return nil ?? 1`,
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "nil coalesce folds number lhs",
			input:       `return 0 ?? 42`,
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "nil coalesce folds string lhs",
			input:       `return "" ?? 42`,
			constants:   []any{""},
			bytecodes: []uint32{
				bytecode.IABx(bytecode.LOADK, 0, 0),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "nil coalesce folds false lhs",
			input:       `return false ?? 42`,
			bytecodes: []uint32{
				bytecode.Bool(false, 0),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "ternary",
			input:       `return a ? 1 : 2`,
			constants:   []any{"a"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true),
				bytecode.Test(0, false),
				bytecode.Jump(2),
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.Jump(1),
				bytecode.IAsBx(bytecode.LOADI, 0, 2),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "and with local lhs uses testset",
			input:       `local a, b = 1, 2 return a and b`,
			locals: []*Local{
				{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Number, register: 1, startPC: 2, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.TestSet(2, 0, false),
				bytecode.Jump(1),
				bytecode.IAB(bytecode.MOVE, 2, 1),
				bytecode.Return(2, 1),
			},
			stackpointer: 3,
		},
		{
			description: "or with local lhs uses testset",
			input:       `local a, b = 1, 2 return a or b`,
			locals: []*Local{
				{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Number, register: 1, startPC: 2, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.TestSet(2, 0, true),
				bytecode.Jump(1),
				bytecode.IAB(bytecode.MOVE, 2, 1),
				bytecode.Return(2, 1),
			},
			stackpointer: 3,
		},
		{
			description: "and with global lhs uses test",
			input:       `return a and 1`,
			constants:   []any{"a"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true),
				bytecode.Test(0, false),
				bytecode.Jump(1),
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "ternary with local question tests local register",
			input:       `local a = 1 return a ? 2 : 3`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.Test(0, false),
				bytecode.Jump(2),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.Jump(1),
				bytecode.IAsBx(bytecode.LOADI, 1, 3),
				bytecode.Return(1, 1),
			},
			stackpointer: 2,
		},
		{
			description: "compare value with local uses local register",
			input:       `local a = 1 return a < 3`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IABsC(bytecode.LTI, 0, 0, 3, false),
				bytecode.IAB(bytecode.LFALSESKIP, 1, 0),
				bytecode.True(1),
				bytecode.Return(1, 1),
			},
			stackpointer: 2,
		},
		{
			description: "if compare jumps directly",
			input:       `local a = 1 if a < -3 then a = 2 end`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IABsC(bytecode.LTI, 0, 0, -3, false),
				bytecode.Jump(2),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.IAB(bytecode.MOVE, 0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "if and with not jumps on each falsy operand",
			input:       `local a, b = 1, 2 if a and not b then a = 3 end`,
			locals: []*Local{
				{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Number, register: 1, startPC: 2, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.Test(0, false),
				bytecode.Jump(4),
				bytecode.Test(1, true),
				bytecode.Jump(2),
				bytecode.IAsBx(bytecode.LOADI, 2, 3),
				bytecode.IAB(bytecode.MOVE, 0, 2),
			},
			stackpointer: 2,
		},
		{
			description: "if or skips right operand when left is truthy",
			input:       `local a, b = 1, 2 if a or b then a = 3 end`,
			locals: []*Local{
				{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Number, register: 1, startPC: 2, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.Test(0, true),
				bytecode.Jump(2),
				bytecode.Test(1, false),
				bytecode.Jump(2),
				bytecode.IAsBx(bytecode.LOADI, 2, 3),
				bytecode.IAB(bytecode.MOVE, 0, 2),
			},
			stackpointer: 2,
		},
		{
			description: "while local tests local register",
			input:       `local a = 1 while a do end`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.Test(0, false),
				bytecode.Jump(1),
				bytecode.Jump(-3),
			},
			stackpointer: 1,
		},
		{
			description: "repeat not equal jumps back directly",
			input:       `local a = 1 repeat until a ~= 1`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IABsC(bytecode.EQI, 1, 0, 1, false),
				bytecode.Jump(-2),
			},
			stackpointer: 1,
		},
		{
			description: "greater than immediate uses gti",
			input:       `local a = 1 return a > 3`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IABsC(bytecode.GTI, 0, 0, 3, false),
				bytecode.IAB(bytecode.LFALSESKIP, 1, 0),
				bytecode.True(1),
				bytecode.Return(1, 1),
			},
			stackpointer: 2,
		},
		{
			description: "less than with immediate on left flips to gti",
			input:       `local a = 1 return 3 < a`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IABsC(bytecode.GTI, 0, 0, 3, false),
				bytecode.IAB(bytecode.LFALSESKIP, 1, 0),
				bytecode.True(1),
				bytecode.Return(1, 1),
			},
			stackpointer: 2,
		},
		{
			description: "greater equal with immediate on left flips to lei",
			input:       `local a = 1 return -3 >= a`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IABsC(bytecode.LEI, 0, 0, -3, false),
				bytecode.IAB(bytecode.LFALSESKIP, 1, 0),
				bytecode.True(1),
				bytecode.Return(1, 1),
			},
			stackpointer: 2,
		},
		{
			description: "greater than registers uses lt with swapped registers",
			input:       `local a, b = 1, 2 return a > b`,
			locals: []*Local{
				{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Number, register: 1, startPC: 2, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.IABC(bytecode.LT, 0, 1, 0, false),
				bytecode.IAB(bytecode.LFALSESKIP, 2, 0),
				bytecode.True(2),
				bytecode.Return(2, 1),
			},
			stackpointer: 3,
		},
		{
			description: "if greater equal jumps directly with le",
			input:       `local a, b = 1, 2 if a >= b then a = 3 end`,
			locals: []*Local{
				{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1},
				{name: "b", typeDefn: types.Number, register: 1, startPC: 2, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.IABC(bytecode.LE, 0, 1, 0, false),
				bytecode.Jump(2),
				bytecode.IAsBx(bytecode.LOADI, 2, 3),
				bytecode.IAB(bytecode.MOVE, 0, 2),
			},
			stackpointer: 2,
		},
		{
			description: "equal with immediate on left flips to eqi",
			input:       `local a = 1 return 3 == a`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IABsC(bytecode.EQI, 0, 0, 3, false),
				bytecode.IAB(bytecode.LFALSESKIP, 1, 0),
				bytecode.True(1),
				bytecode.Return(1, 1),
			},
			stackpointer: 2,
		},
		{
			description: "not equal with constant on left flips to eqk",
			input:       `local a = 1 return "s" ~= a`,
			locals:      []*Local{{name: "a", typeDefn: types.Number, startPC: 1, endPC: -1}},
			constants:   []any{"s"},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IABC(bytecode.EQK, 1, 0, 0, true),
				bytecode.IAB(bytecode.LFALSESKIP, 1, 0),
				bytecode.True(1),
				bytecode.Return(1, 1),
			},
			stackpointer: 2,
		},
		{
			description: "fold compares large integers exactly",
			input:       `return 9007199254740993 == 9007199254740992`,
			bytecodes: []uint32{
				bytecode.Bool(false, 0),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "fold compares nan as unordered",
			input:       `return 0 * 1e400 <= 0 * 1e400`,
			bytecodes: []uint32{
				bytecode.Bool(false, 0),
				bytecode.Return(0, 1),
			},
			stackpointer: 1,
		},
		{
			description: "multiple return",
			input:       `return a, 42, ...`,
			constants:   []any{"a"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true),
				bytecode.IAsBx(bytecode.LOADI, 1, 42),
				bytecode.IAB(bytecode.VARARG, 2, 0),
				bytecode.Return(0, -1),
			},
			stackpointer: 3,
		},
		{
			description: "empty return",
			input:       `return`,
			bytecodes: []uint32{
				bytecode.Return(0, 0),
			},
		},
		{
			description: "tailcall",
			input:       `return min(2, 1)`,
			constants:   []any{"min"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true),
				bytecode.IAsBx(bytecode.LOADI, 1, 2),
				bytecode.IAsBx(bytecode.LOADI, 2, 1),
				bytecode.IABC(bytecode.TAILCALL, 0, 3, 0, false),
			},
			stackpointer: 1,
		},
		{
			description: "repeat stat",
			input:       `repeat until true`,
		},
		{
			description: "while stat",
			input: `while true do 
				print(a)
			end`,
			upindexes: []Upindex{_envUpIndex},
			constants: []any{"print", "a"},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true),
				bytecode.IABC(bytecode.GETTABUP, 1, 0, 1, true),
				bytecode.IABC(bytecode.CALL, 0, 2, 2, false),
				bytecode.Jump(-4),
			},
		},
		{
			description: "break stat",
			input:       `while true do break end`,
			bytecodes: []uint32{
				bytecode.Jump(1),
				bytecode.Jump(-2),
			},
		},
		{
			// continue must land on the backward jump so the condition is
			// retested, not past it like break (which would exit the loop).
			description: "continue stat in while",
			input:       `while true do continue end`,
			bytecodes: []uint32{
				bytecode.Jump(0),
				bytecode.Jump(-2),
			},
		},
		{
			description: "continue stat in for num",
			input:       `for i = 1, 10, 2 do continue end`,
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
				bytecode.IAsBx(bytecode.LOADI, 1, 10),
				bytecode.IAsBx(bytecode.LOADI, 2, 2),
				bytecode.IABx(bytecode.FORPREP, 0, 2),
				bytecode.IABC(bytecode.MOVE, 3, 0, 0, false),
				bytecode.Jump(0),
				bytecode.IABx(bytecode.FORLOOP, 0, 3),
			},
		},
		{
			description: "continue stat in for in",
			input:       `for k, v in pairs(tbl) do continue end`,
			constants:   []any{"pairs", "tbl"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true), // pairs
				bytecode.IABC(bytecode.GETTABUP, 1, 0, 1, true), // tbl
				bytecode.IABC(bytecode.CALL, 0, 2, 5, false),    // pairs(tbl), 4 values
				bytecode.IAB(bytecode.TBC, 3, 0),                // closing value
				bytecode.Jump(1),                                // jump to TFORCALL
				bytecode.Jump(0),                                // continue, lands on TFORCALL
				bytecode.IAsBx(bytecode.TFORCALL, 0, 2),
				bytecode.IABx(bytecode.TFORLOOP, 1, 3),
				bytecode.IAB(bytecode.CLOSE, 0, 0), // close the closing value
			},
		},
		{
			// continue must land on the until-condition, not the top of the
			// body, since repeat-until checks the condition after the body.
			description: "continue stat in repeat",
			input:       `repeat continue until x`,
			constants:   []any{"x"},
			upindexes:   []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.Jump(0),
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true),
				bytecode.Test(0, false),
				bytecode.Jump(-4),
			},
		},
		{
			description: "table constructor",
			input: `local a = {
				1,
				2,
				3,
				-- throw a comment in there
				settings = true,
				["tim"] = 42,
				54,
				othertable,
			}`,
			locals: []*Local{
				{name: "a", typeDefn: types.NewTable(), startPC: 12, endPC: -1},
			},
			constants: []any{"othertable", "settings", "tim", int64(42)},
			upindexes: []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IvABC(bytecode.NEWTABLE, 0, 5, 2, false),
				bytecode.IAsBx(bytecode.LOADI, 1, 1),
				bytecode.IAsBx(bytecode.LOADI, 2, 2),
				bytecode.IAsBx(bytecode.LOADI, 3, 3),
				bytecode.IAsBx(bytecode.LOADI, 4, 54),
				bytecode.IABC(bytecode.GETTABUP, 5, 0, 0, true),
				bytecode.IvABC(bytecode.SETLIST, 0, 6, 1, false),
				bytecode.IABx(bytecode.LOADK, 1, 1),
				bytecode.IAB(bytecode.LOADTRUE, 2, 0),
				bytecode.IABC(bytecode.SETTABLE, 0, 1, 2, false),
				bytecode.IABx(bytecode.LOADK, 1, 2),
				bytecode.IABC(bytecode.SETTABLE, 0, 1, 3, true),
			},
			stackpointer: 1,
		},
		{
			description: "do stat",
			input: `do
				local a = 1
			end`,
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),
			},
		},
		{
			description: "If Stat",
			input: `if 2 == 1 then
				a = 44
			elseif 1 == 2 then
				a = 22
			else
				a = 1
			end`,
			constants: []any{"a"},
			upindexes: []Upindex{_envUpIndex},
			bytecodes: []uint32{
				// Simple because the other branches were optimized out.
				bytecode.IAsBx(bytecode.LOADI, 0, 1),             // 1
				bytecode.IABx(bytecode.LOADK, 1, 0),              // a
				bytecode.IABC(bytecode.SETTABUP, 0, 1, 0, false), // ENV[a] = 1
			},
		},
		{
			description: "for num",
			input: `for i = 1, 10, 2 do
				a = i
			end`,
			constants: []any{"a"},
			upindexes: []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 1),             // 1
				bytecode.IAsBx(bytecode.LOADI, 1, 10),            // 10
				bytecode.IAsBx(bytecode.LOADI, 2, 2),             // 2
				bytecode.IABx(bytecode.FORPREP, 0, 4),            // Start for loop jump 4
				bytecode.IABC(bytecode.MOVE, 3, 0, 0, false),     // Copy counter into loop var i
				bytecode.IABC(bytecode.MOVE, 4, 3, 0, false),     // Move i to 4
				bytecode.IABx(bytecode.LOADK, 5, 0),              // a
				bytecode.IABC(bytecode.SETTABUP, 0, 5, 4, false), // ENV[a] = i
				bytecode.IABx(bytecode.FORLOOP, 0, 5),            // jump back 4
			},
		},
		{
			description: "for num reverse",
			input: `local forNumSum = 0
			for i = 10, 1, -1 do
				forNumSum = forNumSum + i
			end`,
			locals: []*Local{
				{name: "forNumSum", typeDefn: types.Number, startPC: 1, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IAsBx(bytecode.LOADI, 0, 0),        // 0 [forNumSum]
				bytecode.IAsBx(bytecode.LOADI, 1, 10),       // 1
				bytecode.IAsBx(bytecode.LOADI, 2, 1),        // 10
				bytecode.IAsBx(bytecode.LOADI, 3, -1),       // 2
				bytecode.IABx(bytecode.FORPREP, 1, 5),       // Start for loop jump 5
				bytecode.IAB(bytecode.MOVE, 4, 1),           // Copy counter into loop var i
				bytecode.IAB(bytecode.MOVE, 5, 0),           // Move forNumSum to 5
				bytecode.IAB(bytecode.MOVE, 6, 4),           // Move i to 6
				bytecode.IABC(bytecode.ADD, 5, 5, 6, false), // forNumSum + i
				bytecode.IAB(bytecode.MOVE, 0, 5),           // forNumSum = (forNumSum + i)
				bytecode.IABx(bytecode.FORLOOP, 1, 6),       // Jump back 4
			},
			stackpointer: 1,
		},
		{
			description: "for in",
			input: `for k, v in pairs(tbl) do
				tbl[v] = k
			end`,
			constants: []any{"pairs", "tbl"},
			upindexes: []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.IABC(bytecode.GETTABUP, 0, 0, 0, true),  // pairs
				bytecode.IABC(bytecode.GETTABUP, 1, 0, 1, true),  // tbl
				bytecode.IABC(bytecode.CALL, 0, 2, 5, false),     // pairs(tbl), 4 values
				bytecode.IAB(bytecode.TBC, 3, 0),                 // closing value
				bytecode.Jump(4),                                 // Jump to TFORCALL
				bytecode.IABC(bytecode.MOVE, 6, 4, 0, false),     // k
				bytecode.IABC(bytecode.GETTABUP, 7, 0, 1, true),  // ENV[tbl]
				bytecode.IABC(bytecode.MOVE, 8, 5, 0, false),     // v
				bytecode.IABC(bytecode.SETTABLE, 7, 8, 6, false), // tbl[v] = k
				bytecode.IAsBx(bytecode.TFORCALL, 0, 2),
				bytecode.IABx(bytecode.TFORLOOP, 1, 6),
				bytecode.IAB(bytecode.CLOSE, 0, 0), // close the closing value
			},
		},
		{
			description: "GOTO",
			input: `goto first
			::first::
			::comehere::
			a = 1
			goto comehere`,
			constants: []any{"a"},
			upindexes: []Upindex{_envUpIndex},
			bytecodes: []uint32{
				bytecode.Jump(0),
				bytecode.IAsBx(bytecode.LOADI, 0, 1),             // 1
				bytecode.IABx(bytecode.LOADK, 1, 0),              // a
				bytecode.IABC(bytecode.SETTABUP, 0, 1, 0, false), // ENV[a] = 1
				bytecode.Jump(-4),
			},
			stackpointer: 0,
		},
		{
			description: "close leaked locals",
			//nolint:dupword
			input: `local function test()
				local a = 42

				return function()
					return a
				end
			end

			local a = test()()
			return a`,
			locals: []*Local{
				{name: "test", typeDefn: &types.Function{}, endPC: -1},
				{name: "a", typeDefn: types.Any, register: 1, startPC: 4, endPC: -1},
			},
			bytecodes: []uint32{
				bytecode.IABx(bytecode.CLOSURE, 0, 0),
				bytecode.IABC(bytecode.MOVE, 1, 0, 0, false),
				bytecode.IABC(bytecode.CALL, 1, 1, 2, false),
				bytecode.IABC(bytecode.CALL, 1, 1, 2, false),
				bytecode.IABC(bytecode.MOVE, 2, 1, 0, false),
				bytecode.Return(2, 1),
			},
			stackpointer: 3,
			afterAssert: func(t *testing.T, _ *Parser, fn *FnProto) {
				t.Helper()
				require.Len(t, fn.FnTable, 1)
				compareFn(t, TestFn{
					bytecodes: []uint32{
						bytecode.IAsBx(bytecode.LOADI, 0, 42),
						bytecode.IABx(bytecode.CLOSURE, 1, 0),
						bytecode.Return(1, 1),
						bytecode.IABC(bytecode.CLOSE, 0, 0, 0, false),
						bytecode.Return(0, 0),
					},
				}, fn.FnTable[0])
				compareFn(t, TestFn{
					upindexes: []Upindex{{Name: "a", FromStack: true, typeDefn: &types.Union{Defn: []types.Definition{
						&types.Simple{Name: "int"}, &types.Simple{Name: "float"},
					}}}},
					bytecodes: []uint32{
						bytecode.IAB(bytecode.GETUPVAL, 0, 0),
						bytecode.Return(0, 1),
						bytecode.Return(0, 0),
					},
				}, fn.FnTable[0].FnTable[0])
			},
		},
	}

	for _, tc := range testcases {
		assert.NotEmpty(t, tc.description, "no description on testcase")
		assert.NotEmpty(t, tc.input, "no parse input")
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			p := &Parser{
				rootfn: newRootFn(),
				lex:    newLexer("test", bytes.NewBufferString(tc.input)),
				config: conf.New(),
			}
			fn := NewFnProto(
				"test",
				"main",
				p.rootfn,
				[]*Local{},
				LineInfo{},
			)

			require.NoError(t, p.chunk(fn))
			compareFn(t, tc, fn)
			if tc.afterAssert != nil {
				tc.afterAssert(t, p, fn)
			}
		})
	}
}

// fixtures below don't specify declaration position, so clear it before comparing.
func stripLocalPositions(locals []*Local) []*Local {
	if locals == nil {
		return nil
	}
	out := make([]*Local, len(locals))
	for i, l := range locals {
		cp := *l
		cp.LineInfo = LineInfo{}
		out[i] = &cp
	}
	return out
}

// fixtures below can't express the origin-local pointer, so clear it before comparing.
func stripUpindexOrigins(ups []Upindex) []Upindex {
	if ups == nil {
		return nil
	}
	out := make([]Upindex, len(ups))
	for i, u := range ups {
		u.lvar = nil
		out[i] = u
	}
	return out
}

func compareFn(t *testing.T, tc TestFn, fn *FnProto) {
	t.Helper()
	if len(tc.locals) == 0 {
		assert.Empty(t, fn.Locals)
	} else {
		assert.Equal(t, tc.locals, stripLocalPositions(fn.Locals))
	}
	if len(tc.constants) == 0 {
		assert.Empty(t, fn.Constants)
	} else {
		assert.Equal(t, tc.constants, fn.Constants)
	}
	assert.Equal(t, tc.bytecodes, fn.ByteCodes, fmtBytecodeDiff(tc.bytecodes, fn.ByteCodes))
	assert.Equal(t, tc.stackpointer, fn.stackPointer)
	assert.Equal(t, tc.upindexes, stripUpindexOrigins(fn.UpIndexes))
}

func TestContinueOutsideLoop(t *testing.T) {
	t.Parallel()

	p := &Parser{
		rootfn: newRootFn(),
		lex:    newLexer("test", bytes.NewBufferString("continue")),
		config: conf.New(),
	}
	fn := NewFnProto(
		"test",
		"main",
		p.rootfn,
		[]*Local{},
		LineInfo{},
	)

	err := p.chunk(fn)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "use of a continue outside of loop")
}

func TestNamedVarargParams(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input          string
		arity          int64
		hasNamedVararg bool
	}{
		{input: `local function f(a, b) end`, arity: 2, hasNamedVararg: false},
		{input: `local function f(a, ...) end`, arity: 1, hasNamedVararg: false},
		{input: `local function f(a, ...rest) end`, arity: 1, hasNamedVararg: true},
		{input: `local function f(...rest) end`, arity: 0, hasNamedVararg: true},
		{input: `local t = {} function t:m(...rest) end`, arity: 1, hasNamedVararg: true},
		{input: `local f = |a, ...rest| -> rest`, arity: 1, hasNamedVararg: true},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			p := &Parser{
				rootfn: newRootFn(),
				lex:    newLexer("test", bytes.NewBufferString(tc.input)),
				config: conf.New(),
			}
			fn := NewFnProto("test", "main", p.rootfn, []*Local{}, LineInfo{})
			require.NoError(t, p.chunk(fn))
			require.Len(t, fn.FnTable, 1)
			assert.Equal(t, tc.arity, fn.FnTable[0].Arity)
			assert.Equal(t, tc.hasNamedVararg, fn.FnTable[0].HasNamedVararg)
		})
	}
}

func TestMaxStackSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    string
		mainSize int64
		fnSize   int64
	}{
		{input: `local a, b, c = 1, 2, 3`, mainSize: 3},
		{input: `local t = {1, 2, 3}`, mainSize: 4},
		{input: `local function f(a, b, c) end`, mainSize: 1, fnSize: 3},
		{input: `local function f(a, ...rest) end`, mainSize: 1, fnSize: 2},
		{input: `local function f(...rest) end`, mainSize: 1, fnSize: 1},
		{input: `local f = |a, ...rest| -> rest`, mainSize: 1, fnSize: 3},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			fn, err := Parse("test", strings.NewReader(tc.input), ModeText, conf.New())
			require.NoError(t, err)
			assert.Equal(t, tc.mainSize, fn.MaxStackSize)
			if tc.fnSize > 0 {
				require.Len(t, fn.FnTable, 1)
				assert.Equal(t, tc.fnSize, fn.FnTable[0].MaxStackSize)
			}
		})
	}
}

func TestMaxStackSizeSurvivesDump(t *testing.T) {
	t.Parallel()

	src := `local function f(a, b) local c, d, e = a, b, a + b return c, d, e end return f(1, 2)`
	fn, err := Parse("test", strings.NewReader(src), ModeText, conf.New())
	require.NoError(t, err)
	data, err := fn.Dump(false)
	require.NoError(t, err)
	loaded, err := UndumpFnProto(bytes.NewReader(data))
	require.NoError(t, err)

	assert.Equal(t, fn.MaxStackSize, loaded.MaxStackSize)
	require.Len(t, loaded.FnTable, 1)
	assert.Equal(t, fn.FnTable[0].MaxStackSize, loaded.FnTable[0].MaxStackSize)
	assert.Positive(t, loaded.FnTable[0].MaxStackSize)
}

func TestNamedVarargSurvivesDump(t *testing.T) {
	t.Parallel()

	src := `local function a(x, ...rest) end local function b(...) end`
	fn, err := Parse("test", strings.NewReader(src), ModeText, conf.New())
	require.NoError(t, err)
	data, err := fn.Dump(false)
	require.NoError(t, err)
	loaded, err := UndumpFnProto(bytes.NewReader(data))
	require.NoError(t, err)

	require.Len(t, loaded.FnTable, 2)
	assert.True(t, loaded.FnTable[0].HasNamedVararg)
	assert.False(t, loaded.FnTable[1].HasNamedVararg)
}

func TestNamedVarargMustBeLast(t *testing.T) {
	t.Parallel()

	p := &Parser{
		rootfn: newRootFn(),
		lex:    newLexer("test", bytes.NewBufferString(`local function f(...rest, a) end`)),
		config: conf.New(),
	}
	fn := NewFnProto("test", "main", p.rootfn, []*Local{}, LineInfo{})
	require.Error(t, p.chunk(fn))
}

func TestParserReferences(t *testing.T) {
	t.Parallel()

	t.Run("local variable references resolve to their declaration", func(t *testing.T) {
		t.Parallel()

		fn, err := parseString("local x = 1\nprint(x)\nprint(x)") //nolint:dupword
		require.NoError(t, err)
		require.Len(t, fn.Locals, 1)
		xLocal := fn.Locals[0]
		assert.Equal(t, "x", xLocal.Name())
		assert.Equal(t, LineInfo{Line: 1, Column: 7}, xLocal.LineInfo)

		require.Len(t, fn.References, 2)
		for _, ref := range fn.References {
			assert.Equal(t, "x", ref.Name)
			assert.Same(t, xLocal, ref.Local)
		}
		assert.Equal(t, LineInfo{Line: 2, Column: 7}, fn.References[0].LineInfo)
		assert.Equal(t, LineInfo{Line: 3, Column: 7}, fn.References[1].LineInfo)
	})

	t.Run("a global read is not recorded as a reference", func(t *testing.T) {
		t.Parallel()

		fn, err := parseString("print(1)")
		require.NoError(t, err)
		assert.Empty(t, fn.References)
	})

	t.Run("a closure capturing an outer local resolves back to it", func(t *testing.T) {
		t.Parallel()

		fn, err := parseString("local x = 1\nlocal function f() return x end")
		require.NoError(t, err)
		require.Len(t, fn.Locals, 2) // x, f
		xLocal := fn.Locals[0]

		require.Len(t, fn.References, 1)
		assert.Equal(t, "x", fn.References[0].Name)
		assert.Same(t, xLocal, fn.References[0].Local)
	})

	t.Run("a two level deep closure chain resolves back to the original local", func(t *testing.T) {
		t.Parallel()

		fn, err := parseString(`
			local x = 1
			local function outer()
				local function inner()
					return x
				end
				return inner
			end
		`)
		require.NoError(t, err)
		require.Len(t, fn.Locals, 2) // x, outer
		xLocal := fn.Locals[0]

		require.Len(t, fn.References, 2) // x inside inner, and inner inside outer's return
		xRef, ok := findRef(fn.References, "x")
		require.True(t, ok, "expected a reference to x")
		assert.Same(t, xLocal, xRef.Local)
	})
}

func findRef(refs []Reference, name string) (Reference, bool) {
	for _, ref := range refs {
		if ref.Name == name {
			return ref, true
		}
	}
	return Reference{}, false
}

func TestExplistWantExcess(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		description string
		input       string
	}{
		{
			description: "local declaration with more values than names",
			input:       `local a, b = 1, 2, 3`,
		},
		{
			description: "assignment with more values than targets",
			input: `local a, b
				a, b = 1, 2, 3`,
		},
		{
			description: "generic for with more values than the f,s,control triple",
			input: `for k, v in pairs({}), 1, 2, 3 do
				end`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			p := &Parser{
				rootfn: newRootFn(),
				lex:    newLexer("test", bytes.NewBufferString(tc.input)),
				config: conf.New(),
			}
			fn := NewFnProto(
				"test",
				"main",
				p.rootfn,
				[]*Local{},
				LineInfo{},
			)

			require.NoError(t, p.chunk(fn))
			for _, inst := range fn.ByteCodes {
				if bytecode.GetOp(inst) == bytecode.LOADNIL {
					msg := "LOADNIL covers a suspiciously large register range: " + bytecode.ToString(inst)
					assert.LessOrEqual(t, bytecode.GetBx(inst), int64(8), msg)
				}
			}
		})
	}
}

func TestParseDocAssignment(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		description string
		input       string
		expected    map[string]ldoc.ObjectType
	}{
		{
			description: "global assignment",
			input: `---@class Config
				config = {}`,
			expected: map[string]ldoc.ObjectType{"config": ldoc.Class},
		},
		{
			description: "explicit _ENV assignment",
			input: `---@type number
				_ENV.count = 1`,
			expected: map[string]ldoc.ObjectType{"count": ""},
		},
		{
			description: "module table field",
			input: `local M = {}
				---@param a string
				M.fn = function(a) end`,
			expected: map[string]ldoc.ObjectType{"M.fn": ldoc.Func},
		},
		{
			description: "nested field",
			input: `local M = {sub = {}}
				---@type string
				M.sub.name = "x"`,
			expected: map[string]ldoc.ObjectType{"M.sub.name": ""},
		},
		{
			description: "docs inside function value do not override outer docs",
			input: `local M = {}
				---@type number
				M.fn = function()
					---@class Inner
					local x = 1
				end`,
			expected: map[string]ldoc.ObjectType{"M.fn": "", "x": ldoc.Class},
		},
		{
			description: "docs inside named function body do not override function docs",
			input: `---@param a string
				function fn(a)
					---@class Inner
					local x = 1
				end`,
			expected: map[string]ldoc.ObjectType{"fn": ldoc.Func, "x": ldoc.Class},
		},
		{
			description: "documented class does not leak into following method",
			input: `---@class Config
				config = {}
				---@param filename string
				function config:read(filename) end`,
			expected: map[string]ldoc.ObjectType{"config": ldoc.Class, "config.read": ldoc.Func},
		},
		{
			description: "multiple assignment is discarded",
			input: `---@class Pair
				a, b = 1, 2
				---@param x string
				function fn(x) end`,
			expected: map[string]ldoc.ObjectType{"fn": ldoc.Func},
		},
		{
			description: "non string key is discarded",
			input: `local t = {}
				---@class Item
				t[1] = {}`,
			expected: map[string]ldoc.ObjectType{},
		},
		{
			description: "local reassignment is discarded",
			input: `local x
				---@class Thing
				x = {}`,
			expected: map[string]ldoc.ObjectType{},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			doc := ldoc.New(ldoc.Config{ShowPrivate: true})
			_, err := ParseDoc("test.lua", strings.NewReader(tc.input), ModeText, conf.New(), doc)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, docPaths("", doc.Modules["test"].Variables))
		})
	}
}

func docPaths(prefix string, vars map[string]ldoc.Object) map[string]ldoc.ObjectType {
	paths := map[string]ldoc.ObjectType{}
	for name, v := range vars {
		paths[prefix+name] = v.ObjectType
		maps.Copy(paths, docPaths(prefix+name+".", v.Variables))
	}
	return paths
}

func TestParseDocDoesNotLeakTags(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		description string
		input       string
		expected    map[string]ldoc.ObjectType
	}{
		{
			description: "call statement",
			input: `local mt = {}
				---@class Thing
				setmetatable({}, mt)
				---@param a string
				function f(a) end`,
			expected: map[string]ldoc.ObjectType{"f": ldoc.Func},
		},
		{
			description: "call with function literal argument",
			input: `---@class Thing
				pcall(function()
					local inner = 1
				end)`,
			expected: map[string]ldoc.ObjectType{},
		},
		{
			description: "if block",
			input: `local x = 1
				---@class Thing
				if x then
					local y = 1
				end`,
			expected: map[string]ldoc.ObjectType{},
		},
		{
			description: "return statement",
			input: `local function f()
					---@class Thing
					return 1
				end
				---@param a string
				function g(a) end`,
			expected: map[string]ldoc.ObjectType{"g": ldoc.Func},
		},
		{
			description: "for loop",
			input: `local x = 1
				---@class Thing
				for i = 1, 2 do
					local y = i
				end`,
			expected: map[string]ldoc.ObjectType{},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			doc := ldoc.New(ldoc.Config{ShowPrivate: true})
			_, err := ParseDoc("test.lua", strings.NewReader(tc.input), ModeText, conf.New(), doc)
			require.NoError(t, err)
			vars := doc.Modules["test"].Variables
			assert.Equal(t, tc.expected, docPaths("", vars))
			for _, v := range vars {
				assert.NotEqual(t, "Thing", v.Name)
			}
		})
	}
}

func TestParseDocItemTagsAfterBody(t *testing.T) {
	t.Parallel()

	src := `---@usage require("test")
		---@description module docs

		local x = 1

		---@deprecated
		---@see other
		---@usage old()
		function old() end`

	doc := ldoc.New(ldoc.Config{ShowPrivate: true})
	_, err := ParseDoc("test.lua", strings.NewReader(src), ModeText, conf.New(), doc)
	require.NoError(t, err)

	mod := doc.Modules["test"]
	assert.False(t, mod.Deprecated)
	assert.Empty(t, mod.References)
	assert.Equal(t, []string{`require("test")`}, mod.Usage)
	assert.Equal(t, "module docs", mod.Description)
	assert.NotContains(t, mod.Variables, "x")

	old := mod.Variables["old"]
	assert.True(t, old.Deprecated)
	assert.Equal(t, []string{"other"}, old.References)
	assert.Equal(t, []string{"old()"}, old.Usage)
}

func TestDocTypeScopeAnnotation(t *testing.T) {
	t.Parallel()

	tests := map[string]ldoc.ScopeLevel{
		"name string":           ldoc.Public,
		"public name string":    ldoc.Public,
		"private name string":   ldoc.Private,
		"package name string":   ldoc.Package,
		"protected name string": ldoc.Protected,
		"privatename string":    ldoc.Public,
	}
	p := &Parser{
		config: conf.New(),
	}
	for input, want := range tests {
		scope, rest := p.docTypeScopeAnnotation(input)
		assert.Equal(t, want, scope, input)
		assert.Contains(t, rest, "name string", input)
	}
}

func TestParseDocNestedFields(t *testing.T) {
	t.Parallel()

	src := `---@class Person
		---@field name string the persons name
		---@field private age number
		Person = {}

		---@description updated name docs
		Person.name = "x"

		---@type number
		Person.age = 1

		---@param greeting string
		function Person:greet(greeting) end

		---@table
		Person.meta = {}

		---@type string
		Person.meta.kind = "human"

		local M = {}
		---@type string
		M.loose = "x"`

	doc := ldoc.New(ldoc.Config{})
	_, err := ParseDoc("test.lua", strings.NewReader(src), ModeText, conf.New(), doc)
	require.NoError(t, err)

	vars := doc.Modules["test"].Variables
	assert.Contains(t, vars, "M.loose")
	assert.NotContains(t, vars, "Person.name")
	assert.NotContains(t, vars, "Person:greet")

	person := vars["Person"]
	name := person.Variables["name"]
	assert.Equal(t, []string{"string"}, name.Type)
	assert.Equal(t, "updated name docs", name.Description)
	assert.Equal(t, ldoc.Public, name.Scope)

	age := person.Variables["age"]
	assert.Equal(t, []string{"number"}, age.Type)
	assert.Equal(t, ldoc.Private, age.Scope)

	greet := person.Variables["greet"]
	assert.Equal(t, ldoc.Func, greet.ObjectType)
	assert.Equal(t, []string{"method"}, greet.Attrs)

	assert.Equal(t, []string{"string"}, person.Variables["meta"].Variables["kind"].Type)
}

func TestParseDocClassName(t *testing.T) {
	t.Parallel()

	src := `---@class Config configuration
		config = {}

		---@param filename string
		function config:read(filename) end

		---@enum States
		local states = {}`

	doc := ldoc.New(ldoc.Config{})
	_, err := ParseDoc("test.lua", strings.NewReader(src), ModeText, conf.New(), doc)
	require.NoError(t, err)

	vars := doc.Modules["test"].Variables
	config := vars["config"]
	assert.Equal(t, "Config", config.Name)
	assert.Equal(t, ldoc.Func, config.Variables["read"].ObjectType)
	assert.Equal(t, "States", vars["states"].Name)
	assert.NotContains(t, vars, "Config")
}

func fmtBytecodeDiff(expected, actual []uint32) string {
	parts := []string{}
	for i := range max(len(expected), len(actual)) {
		if i < len(expected) && i < len(actual) {
			exp, act := expected[i], actual[i]
			if exp == act {
				parts = append(parts, "  "+bytecode.ToString(exp))
			} else {
				parts = append(parts, "╔-"+bytecode.ToString(exp))
				parts = append(parts, "╚+"+bytecode.ToString(act))
			}
		} else if i < len(expected) && i >= len(actual) {
			parts = append(parts, " -", bytecode.ToString(expected[i]))
		} else if i >= len(expected) && i < len(actual) {
			parts = append(parts, " +", bytecode.ToString(actual[i]))
		}
	}
	return `
Bytcodes are not equal.
` + strings.Join(parts, "\n")
}

func parseString(src string) (*FnProto, error) {
	return Parse("<string>", strings.NewReader(src), ModeText, conf.New())
}

// TestConcatOperandsAreTopmost checks the invariant the VM relies on to keep the
// progress of a CONCAT in the stack top: no local is live in the operand registers
// or above them, so lowering top to the operands never discards a live value.
func TestConcatOperandsAreTopmost(t *testing.T) {
	t.Parallel()
	var checkFn func(t *testing.T, fn *FnProto)
	checkFn = func(t *testing.T, fn *FnProto) {
		t.Helper()
		for pc, code := range fn.ByteCodes {
			if bytecode.GetOp(code) != bytecode.CONCAT {
				continue
			}
			for reg := bytecode.GetB(code); reg <= 255; reg++ {
				name, live := fn.LocalNameAt(uint8(reg), pc)
				assert.False(t, live, "%s:%d local %q live in register %d at or above concat operands",
					fn.Filename, fn.LineTrace[pc].Line, name, reg)
			}
		}
		for _, child := range fn.FnTable {
			checkFn(t, child)
		}
	}

	files, err := filepath.Glob("../../test/*.lua")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, path := range files {
		src, err := os.ReadFile(path)
		require.NoError(t, err)
		fn, err := Parse(path, bytes.NewReader(src), ModeText, conf.New())
		require.NoError(t, err, path)
		checkFn(t, fn)
	}
}
