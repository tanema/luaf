package parse

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/tanema/luaf/internal/bytecode"
	"github.com/tanema/luaf/internal/types"
)

type (
	expression interface {
		discharge(p *Parser, fn *FnProto, dst uint8) error
		inferType() types.Definition
	}
	exString struct {
		val string
		LineInfo
	}
	exInteger struct {
		LineInfo
		val int64
	}
	exFloat struct {
		LineInfo
		val float64
	}
	exNil struct {
		LineInfo
		num uint16
	}
	exBool struct {
		LineInfo
		val bool
	}
	exTernary struct {
		LineInfo
		question expression
		onTrue   expression
		onFalse  expression
	}
	exClosure struct {
		LineInfo
		fnproto *FnProto
		fn      uint16
	}
	exTable struct {
		array []expression
		keys  []expression
		vals  []expression
		LineInfo
	}
	exVarArgs struct {
		LineInfo
		want  uint8
		paren bool
	}
	exVariable struct { // upvalue or local
		lvar *Local
		name string
		LineInfo
		typeDefn  types.Definition
		local     bool
		attrConst bool
		attrClose bool
		address   uint8
	}
	exIndex struct {
		table     expression
		key       expression
		safe      bool
		attrConst bool // a global declared const
		typeDefn  types.Definition
		LineInfo
	}
	exCall struct {
		fn   expression
		args []expression
		LineInfo
		self        bool
		safe        bool
		tail        bool
		paren       bool
		nargs, nret uint8
	}
	exInfixOp struct {
		exprs   []expression
		operand tokenType
		LineInfo
	}
	exUnaryOp struct {
		val expression
		LineInfo
		op bytecode.Op
	}
)

const defaultRetN = 2

func newCallExpr(fn expression, args []expression, self bool, li LineInfo) *exCall {
	nargs := uint8(len(args) + 1)
	if self {
		nargs++
	}
	if len(args) > 0 && setAllOut(args[len(args)-1]) {
		nargs = 0
	}
	return &exCall{
		fn:       fn,
		self:     self,
		nargs:    nargs,
		nret:     defaultRetN,
		args:     args,
		LineInfo: li,
	}
}

func newInfixExpr(kind tokenType, left, right expression, li LineInfo) expression {
	return constFold(&exInfixOp{
		operand:  kind,
		exprs:    []expression{left, right},
		LineInfo: li,
	})
}

func setAllOut(ex expression) bool {
	switch expr := ex.(type) {
	case *exCall:
		if !expr.paren {
			expr.nret = 0
			return true
		}
	case *exVarArgs:
		if !expr.paren {
			expr.want = 0
			return true
		}
	}
	return false
}

func (ex *exString) discharge(p *Parser, fn *FnProto, dst uint8) error {
	kaddr, err := fn.addConst(p, ex.val)
	fn.code(bytecode.IABx(bytecode.LOADK, dst, kaddr), ex.LineInfo)
	return err
}

func (ex *exString) inferType() types.Definition { return types.String }

func (ex *exInteger) discharge(p *Parser, fn *FnProto, dst uint8) error {
	if ex.val > math.MinInt16 && ex.val < math.MaxInt16-1 {
		fn.code(bytecode.IAsBx(bytecode.LOADI, dst, int16(ex.val)), ex.LineInfo)
		return nil
	}
	kaddr, err := fn.addConst(p, ex.val)
	fn.code(bytecode.IABx(bytecode.LOADK, dst, kaddr), ex.LineInfo)
	return err
}

func (ex *exInteger) inferType() types.Definition { return types.Int }

func (ex *exFloat) discharge(p *Parser, fn *FnProto, dst uint8) error {
	isNegZero := ex.val == 0 && math.Signbit(ex.val)
	if ex.val == math.Trunc(ex.val) && ex.val > math.MinInt16 && ex.val < math.MaxInt16-1 && !isNegZero {
		fn.code(bytecode.IAsBx(bytecode.LOADF, dst, int16(ex.val)), ex.LineInfo)
		return nil
	}
	kaddr, err := fn.addConst(p, ex.val)
	fn.code(bytecode.IABx(bytecode.LOADK, dst, kaddr), ex.LineInfo)
	return err
}

func (ex *exFloat) inferType() types.Definition { return types.Float }

func (ex *exNil) discharge(_ *Parser, fn *FnProto, dst uint8) error {
	fn.code(bytecode.IABx(bytecode.LOADNIL, dst, ex.num), ex.LineInfo)
	return nil
}

func (ex *exNil) inferType() types.Definition { return types.Nil }

func (ex *exTernary) discharge(p *Parser, fn *FnProto, dst uint8) error {
	falseJmps, err := codeCondJump(p, fn, ex.question, dst, false, ex.LineInfo)
	if err != nil {
		return err
	}
	if err := ex.onTrue.discharge(p, fn, dst); err != nil {
		return err
	}
	trueJmp := fn.code(bytecode.Jump(0), ex.LineInfo)
	patchJumpsToHere(fn, falseJmps)
	if err := ex.onFalse.discharge(p, fn, dst); err != nil {
		return err
	}
	patchJumpToHere(fn, trueJmp)
	return nil
}

func (ex *exTernary) inferType() types.Definition { return types.Any }

func (ex *exClosure) discharge(_ *Parser, fn *FnProto, dst uint8) error {
	fn.code(bytecode.IABx(bytecode.CLOSURE, dst, ex.fn), ex.LineInfo)
	return nil
}

func (ex *exClosure) inferType() types.Definition { return ex.fnproto.defn }

func (ex *exCall) discharge(p *Parser, fn *FnProto, dst uint8) error {
	offset := uint8(1)
	safe := ex.safe
	skipJumps := []int{}
	if ex.self {
		index, isIndex := ex.fn.(*exIndex)
		if !isIndex {
			panic("found non index on self fn call expression")
		} else if err := index.table.discharge(p, fn, dst); err != nil {
			return err
		}
		if index.safe {
			safe = true
			skipJumps = append(skipJumps, codeJumpIfNil(fn, dst, dst+1, index.LineInfo))
		}
		kaddr, err := fn.addConst(p, index.key.(*exString).val)
		if err != nil {
			return err
		}
		if kaddr <= p.config.MaxInlineConst {
			fn.code(bytecode.IABC(bytecode.SELF, dst, dst, uint8(kaddr), true), index.LineInfo)
		} else {
			keyReg := dst + 2
			fn.code(bytecode.IAB(bytecode.MOVE, dst+1, dst), index.LineInfo)
			fn.code(bytecode.IABx(bytecode.LOADK, keyReg, kaddr), index.LineInfo)
			fn.code(bytecode.IABC(bytecode.GETTABLE, dst, dst, keyReg, false), index.LineInfo)
		}
		offset++
	} else if err := ex.fn.discharge(p, fn, dst); err != nil {
		return err
	}
	if ex.safe {
		skipJumps = append(skipJumps, codeJumpIfNil(fn, dst, dst+offset, ex.LineInfo))
	}
	for i, arg := range ex.args {
		if int(dst)+int(offset)+i >= int(p.config.MaxRegs) {
			return errors.New("too many registers")
		}
		if err := arg.discharge(p, fn, dst+offset+uint8(i)); err != nil {
			return err
		}
	}
	for _, ijmp := range skipJumps {
		patchJumpToHere(fn, ijmp)
	}
	if ex.tail {
		fn.code(bytecode.IABC(bytecode.TAILCALL, dst, ex.nargs, 0, safe), ex.LineInfo)
	} else {
		fn.code(bytecode.IABC(bytecode.CALL, dst, ex.nargs, ex.nret, safe), ex.LineInfo)
	}
	return nil
}

func (ex *exCall) inferType() types.Definition { return types.Any }

func (ex *exVarArgs) discharge(_ *Parser, fn *FnProto, dst uint8) error {
	fn.code(bytecode.IAB(bytecode.VARARG, dst, ex.want), ex.LineInfo)
	return nil
}

func (ex *exVarArgs) inferType() types.Definition { return types.Any }

func (ex *exUnaryOp) discharge(p *Parser, fn *FnProto, dst uint8) error {
	if err := ex.val.discharge(p, fn, dst); err != nil {
		return err
	}
	fn.code(bytecode.IAB(ex.op, dst, dst), ex.LineInfo)
	return nil
}

func (ex *exUnaryOp) inferType() types.Definition {
	kind := ex.val.inferType()
	// TODO once all defined we should be able to get return types
	_, isTable := kind.(*types.Table)
	switch ex.op {
	case bytecode.NOT:
		if isTable || kind == types.Any {
			return types.Any
		}
		return types.Bool
	case bytecode.UNM:
		if kind == types.Number || kind == types.Int || kind == types.Float {
			return kind
		}
		return types.Any
	case bytecode.LEN:
		if kind == types.String {
			return types.Int
		}
		return types.Any
	case bytecode.BNOT:
		if kind == types.Number || kind == types.Int || kind == types.Float {
			return kind
		}
		return types.Any
	default:
		return types.Any
	}
}

func (ex *exBool) discharge(_ *Parser, fn *FnProto, dst uint8) error {
	fn.code(bytecode.Bool(ex.val, dst), ex.LineInfo)
	return nil
}

func (ex *exBool) inferType() types.Definition { return types.Bool }

func (ex *exVariable) discharge(_ *Parser, fn *FnProto, dst uint8) error {
	if !ex.local {
		fn.code(bytecode.IAB(bytecode.GETUPVAL, dst, ex.address), ex.LineInfo)
	} else if dst != ex.address { // already there
		fn.code(bytecode.IAB(bytecode.MOVE, dst, ex.address), ex.LineInfo)
	}
	return nil
}

func (ex *exVariable) inferType() types.Definition { return ex.typeDefn }

func (ex *exTable) discharge(p *Parser, fn *FnProto, dst uint8) error {
	if len(ex.array) >= math.MaxUint8 {
		fn.code(bytecode.IvABC(bytecode.NEWTABLE, dst, 0, uint16(len(ex.vals)), true), ex.LineInfo)
		fn.code(bytecode.ExArg(uint32(len(ex.array))), ex.LineInfo)
	} else {
		fn.code(bytecode.IvABC(bytecode.NEWTABLE, dst, uint8(len(ex.array)), uint16(len(ex.vals)), false), ex.LineInfo)
	}

	numOut := 0
	tableIndex := uint64(1)

	dischargeValues := func() error {
		if tableIndex > math.MaxUint8 && tableIndex <= math.MaxUint32 {
			fn.code(bytecode.IvABC(bytecode.SETLIST, dst, uint8(numOut+1), 0, true), ex.LineInfo)
			fn.code(bytecode.ExArg(uint32(tableIndex)), ex.LineInfo)
		} else if tableIndex > math.MaxUint32 {
			return errors.New("table index overflow")
		} else {
			fn.code(bytecode.IvABC(bytecode.SETLIST, dst, uint8(numOut+1), uint16(tableIndex), false), ex.LineInfo)
		}
		tableIndex += uint64(numOut)
		numOut = 0
		return nil
	}

	if len(ex.array) > 0 {
		for i := range len(ex.array) - 1 {
			if err := ex.array[i].discharge(p, fn, dst+1+uint8(numOut)); err != nil {
				return err
			}
			numOut++
			if numOut+1 == math.MaxUint8 {
				if err := dischargeValues(); err != nil {
					return err
				}
			}
		}

		lastExpr := ex.array[len(ex.array)-1]
		allOut := setAllOut(lastExpr)
		if err := lastExpr.discharge(p, fn, dst+1+uint8(numOut)); err != nil {
			return err
		}
		numOut++
		if allOut {
			fn.code(bytecode.IvABC(bytecode.SETLIST, dst, 0, uint16(tableIndex), false), ex.LineInfo)
		} else if err := dischargeValues(); err != nil {
			return err
		}
	}

	for i, key := range ex.keys {
		if err := key.discharge(p, fn, dst+1); err != nil {
			return err
		}
		ival, valIsConst, err := dischargeMaybeConst(p, fn, ex.vals[i], dst+2)
		if err != nil {
			return err
		}
		fn.code(bytecode.IABC(bytecode.SETTABLE, dst, dst+1, ival, valIsConst), ex.LineInfo)
	}

	return nil
}

// TODO this is not right yet.
func (ex *exTable) inferType() types.Definition {
	defn := types.NewTable()
	if len(ex.array) > 0 && len(ex.keys) == 0 && len(ex.vals) == 0 {
		defn.Hint = types.TblArray
		defn.ValDefn = types.Reduce(inferTypeArray(ex.vals))
	} else if len(ex.array) == 0 && len(ex.keys) > 0 && len(ex.vals) > 0 {
		defn.Hint = types.TblMap
		defn.KeyDefn = types.Reduce(inferTypeArray(ex.keys))
		defn.ValDefn = types.Reduce(inferTypeArray(ex.vals))
	}
	return defn
}

func (ex *exIndex) discharge(p *Parser, fn *FnProto, dst uint8) error {
	if val, isVal := ex.table.(*exVariable); isVal && !ex.safe {
		ikey, keyIsConst, err := dischargeMaybeConst(p, fn, ex.key, dst+1)
		if err != nil {
			return err
		}
		if val.local {
			fn.code(bytecode.IABC(bytecode.GETTABLE, dst, val.address, ikey, keyIsConst), ex.LineInfo)
		} else {
			fn.code(bytecode.IABC(bytecode.GETTABUP, dst, val.address, ikey, keyIsConst), ex.LineInfo)
		}
		return nil
	}
	// if the table is not a value, it is a value that will be colocated in the stack after discharging.
	if err := ex.table.discharge(p, fn, dst); err != nil {
		return err
	}
	ijmp := -1
	if ex.safe {
		ijmp = codeJumpIfNil(fn, dst, dst+1, ex.LineInfo)
	}
	ikey, keyIsConst, err := dischargeMaybeConst(p, fn, ex.key, dst+1)
	if err != nil {
		return err
	}
	fn.code(bytecode.IABC(bytecode.GETTABLE, dst, dst, ikey, keyIsConst), ex.LineInfo)
	if ex.safe {
		patchJumpToHere(fn, ijmp)
	}
	return nil
}

func codeJumpIfNil(fn *FnProto, src, scratch uint8, linfo LineInfo) int {
	fn.code(bytecode.IABx(bytecode.LOADNIL, scratch, 0), linfo)
	fn.code(bytecode.IABC(bytecode.EQ, 1, src, scratch, false), linfo)
	return fn.code(bytecode.Jump(0), linfo)
}

func patchJumpToHere(fn *FnProto, ijmp int) {
	patchJumpTo(fn, ijmp, len(fn.ByteCodes))
}

func patchJumpsToHere(fn *FnProto, ijmps []int) {
	for _, ijmp := range ijmps {
		patchJumpToHere(fn, ijmp)
	}
}

func patchJumpTo(fn *FnProto, ijmp, target int) {
	fn.ByteCodes[ijmp] = bytecode.Jump(int32(target - ijmp - 1))
}

func (ex *exIndex) inferType() types.Definition { return ex.typeDefn }

func (ex *exInfixOp) discharge(p *Parser, fn *FnProto, dst uint8) error {
	switch ex.operand {
	case tokenShiftLeft, tokenShiftRight:
		other, num, swapped := ex.exprs[0], ex.exprs[1], false
		if ex.operand == tokenShiftLeft && exIsImmInt(other) && !exIsNum(num) {
			other, num, swapped = num, other, true
		}
		if exIsImmInt(num) {
			if err := other.discharge(p, fn, dst); err != nil {
				return err
			}
			op := bytecode.SHRI
			if ex.operand == tokenShiftLeft {
				op = bytecode.SHLI
			}
			fn.code(bytecode.IABsC(op, dst, dst, int8(num.(*exInteger).val), swapped), ex.LineInfo)
			return nil
		}

		if err := ex.dischargeBoth(p, fn, dst); err != nil {
			return err
		}
		fn.code(bytecode.IABC(tokenToBytecodeOp[ex.operand], dst, dst, dst+1, false), ex.LineInfo)
	case tokenArithShiftRight:
		if err := ex.dischargeBoth(p, fn, dst); err != nil {
			return err
		}
		fn.code(bytecode.IABC(tokenToBytecodeOp[ex.operand], dst, dst, dst+1, false), ex.LineInfo)
	case tokenAdd, tokenMultiply, tokenDivide, tokenMinus, tokenFloorDivide, tokenModulo,
		tokenExponent, tokenBitwiseAnd, tokenBitwiseOrUnion, tokenBitwiseNotOrXOr:
		other, num, swapped := ex.exprs[0], ex.exprs[1], false
		if exIsCommutativeConst(ex.operand, other) && !exIsNum(num) {
			other, num, swapped = num, other, true
		}
		if exIsNum(num) {
			if ex.operand == tokenAdd {
				if nval, ok := num.(*exInteger); ok && nval.val >= math.MinInt8 && nval.val <= math.MaxInt8 {
					if err := other.discharge(p, fn, dst); err != nil {
						return err
					}
					fn.code(bytecode.IABsC(bytecode.ADDI, dst, dst, int8(nval.val), swapped), ex.LineInfo)
					return nil
				}
			}

			if kval, isConst := exIsConst(num); isConst && len(fn.Constants) < math.MaxUint8-1 {
				if err := other.discharge(p, fn, dst); err != nil {
					return err
				}

				kaddr, err := fn.addConst(p, kval)
				if err != nil {
					return err
				}

				fn.code(bytecode.IABC(tokenToConstBytecodeOp[ex.operand], dst, dst, uint8(kaddr), swapped), ex.LineInfo)
				return nil
			}
		}

		if err := ex.dischargeBoth(p, fn, dst); err != nil {
			return err
		}

		fn.code(bytecode.IABC(tokenToBytecodeOp[ex.operand], dst, dst, dst+1, false), ex.LineInfo)
	case tokenLt, tokenLe, tokenGt, tokenGe, tokenEq, tokenNe:
		if err := ex.codeCompare(p, fn, dst, false); err != nil {
			return err
		}
		fn.code(bytecode.IAB(bytecode.LFALSESKIP, dst, 0), ex.LineInfo) // set false don't skip next
		fn.code(bytecode.True(dst), ex.LineInfo)                        // set true then skip next
	case tokenAnd, tokenOr:
		isOr := ex.operand == tokenOr
		if lvar, isVar := ex.exprs[0].(*exVariable); isVar && lvar.local && lvar.address != dst {
			fn.code(bytecode.TestSet(dst, lvar.address, isOr), ex.LineInfo)
		} else {
			if err := ex.exprs[0].discharge(p, fn, dst); err != nil {
				return err
			}
			fn.code(bytecode.Test(dst, isOr), ex.LineInfo)
		}
		ijmp := fn.code(bytecode.Jump(0), ex.LineInfo)
		if err := ex.exprs[1].discharge(p, fn, dst); err != nil {
			return err
		}
		patchJumpToHere(fn, ijmp)
	case tokenNilCoalesce:
		if err := ex.exprs[0].discharge(p, fn, dst); err != nil {
			return err
		}
		fn.code(bytecode.IABx(bytecode.LOADNIL, dst+1, 0), ex.LineInfo)
		fn.code(bytecode.IABC(bytecode.EQ, 0, dst, dst+1, false), ex.LineInfo)
		ijmp := fn.code(bytecode.Jump(0), ex.LineInfo)
		if err := ex.exprs[1].discharge(p, fn, dst); err != nil {
			return err
		}
		patchJumpToHere(fn, ijmp)
	case tokenConcat:
		for i, expr := range ex.exprs {
			if err := expr.discharge(p, fn, dst+uint8(i)); err != nil {
				return err
			}
		}
		fn.code(bytecode.IABC(bytecode.CONCAT, dst, dst, dst+uint8(len(ex.exprs)-1), false), ex.LineInfo)
	default:
		panic(fmt.Sprintf("unknown binop %s", ex.operand))
	}
	return nil
}

// codeCompare emits a comparison that executes the next instruction only when
// the comparison result equals expected, and skips it otherwise.
func (ex *exInfixOp) codeCompare(p *Parser, fn *FnProto, dst uint8, expected bool) error {
	if ex.operand == tokenNe {
		expected = !expected
	}
	var a uint8
	if expected {
		a = 1
	}

	operand, other, num := ex.operand, ex.exprs[0], ex.exprs[1]
	isEquality := operand == tokenEq || operand == tokenNe
	if swapped, isOrder := tokenSwapCompare[operand]; isOrder && exIsImmInt(other) && !exIsImmInt(num) {
		operand, other, num = swapped, num, other
	} else if _, lconst := exIsConst(other); isEquality && lconst {
		if _, rconst := exIsConst(num); !rconst {
			other, num = num, other
		}
	}

	if exIsImmInt(num) {
		src, err := dischargeToReg(p, fn, other, dst)
		if err != nil {
			return err
		}
		imm := int8(num.(*exInteger).val)
		fn.code(bytecode.IABsC(tokenToImmBytecodeOp[operand], a, src, imm, false), ex.LineInfo)
		return nil
	}

	if kval, isConst := exIsConst(num); isConst && isEquality && len(fn.Constants) < math.MaxUint8-1 {
		src, err := dischargeToReg(p, fn, other, dst)
		if err != nil {
			return err
		}
		kaddr, err := fn.addConst(p, kval)
		if err != nil {
			return err
		}
		fn.code(bytecode.IABC(bytecode.EQK, a, src, uint8(kaddr), true), ex.LineInfo)
		return nil
	}

	lsrc, err := dischargeToReg(p, fn, other, dst)
	if err != nil {
		return err
	}
	rsrc, err := dischargeToReg(p, fn, num, dst+1)
	if err != nil {
		return err
	}
	if operand == tokenGt || operand == tokenGe {
		operand, lsrc, rsrc = tokenSwapCompare[operand], rsrc, lsrc
	}
	op := tokenToBytecodeOp[operand]
	if operand == tokenNe {
		op = bytecode.EQ
	}
	fn.code(bytecode.IABC(op, a, lsrc, rsrc, false), ex.LineInfo)
	return nil
}

// exIsCommutativeConst reports if a constant left operand of op can be swapped
// to the right, like Lua: numbers for + and *, integers for bitwise operators.
func exIsCommutativeConst(op tokenType, ex expression) bool {
	switch op {
	case tokenAdd, tokenMultiply:
		return exIsNum(ex)
	case tokenBitwiseAnd, tokenBitwiseOrUnion, tokenBitwiseNotOrXOr:
		_, isInt := ex.(*exInteger)
		return isInt
	default:
		return false
	}
}

func exIsImmInt(ex expression) bool {
	ival, isInt := ex.(*exInteger)
	return isInt && ival.val >= math.MinInt8 && ival.val <= math.MaxInt8
}

func dischargeToReg(p *Parser, fn *FnProto, ex expression, dst uint8) (uint8, error) {
	if lvar, isVar := ex.(*exVariable); isVar && lvar.local {
		return lvar.address, nil
	}
	return dst, ex.discharge(p, fn, dst)
}

// codeCondJump emits code that jumps when the truthiness of ex equals jumpIf and
// falls through otherwise. It returns the indexes of the jumps that still need
// to be patched to their destination.
func codeCondJump(p *Parser, fn *FnProto, ex expression, dst uint8, jumpIf bool, linfo LineInfo) ([]int, error) {
	switch tex := ex.(type) {
	case *exBool, *exNil, *exString, *exInteger, *exFloat:
		if exIsTruthyConst(tex) == jumpIf {
			return []int{fn.code(bytecode.Jump(0), linfo)}, nil
		}
		return nil, nil
	case *exUnaryOp:
		if tex.op == bytecode.NOT {
			return codeCondJump(p, fn, tex.val, dst, !jumpIf, linfo)
		}
	case *exInfixOp:
		switch tex.operand {
		case tokenLt, tokenLe, tokenGt, tokenGe, tokenEq, tokenNe:
			if err := tex.codeCompare(p, fn, dst, jumpIf); err != nil {
				return nil, err
			}
			return []int{fn.code(bytecode.Jump(0), tex.LineInfo)}, nil
		case tokenAnd, tokenOr:
			sharedJump := (tex.operand == tokenOr) == jumpIf
			leftJumpIf := jumpIf
			if !sharedJump {
				leftJumpIf = !jumpIf
			}
			left, err := codeCondJump(p, fn, tex.exprs[0], dst, leftJumpIf, linfo)
			if err != nil {
				return nil, err
			}
			right, err := codeCondJump(p, fn, tex.exprs[1], dst, jumpIf, linfo)
			if err != nil {
				return nil, err
			}
			if sharedJump {
				return append(left, right...), nil
			}
			patchJumpsToHere(fn, left)
			return right, nil
		}
	}

	src, err := dischargeToReg(p, fn, ex, dst)
	if err != nil {
		return nil, err
	}
	fn.code(bytecode.Test(src, jumpIf), linfo)
	return []int{fn.code(bytecode.Jump(0), linfo)}, nil
}

func (ex *exInfixOp) dischargeBoth(p *Parser, fn *FnProto, dst uint8) error {
	if err := ex.exprs[0].discharge(p, fn, dst); err != nil {
		return err
	}
	return ex.exprs[1].discharge(p, fn, dst+1)
}

func (ex *exInfixOp) inferType() types.Definition {
	switch ex.operand {
	case tokenConcat:
		// check all operands for string or coercable. If table, unknown, if others then error
		for _, x := range ex.exprs {
			kind := x.inferType()
			if kind != types.String && kind != types.Number && kind != types.Int && kind != types.Float {
				return types.Any
			}
		}
		return types.String
	case tokenFloorDivide:
		// should always be int except tables.
		for _, x := range ex.exprs {
			kind := x.inferType()
			if kind != types.Number && kind != types.Int && kind != types.Float {
				return types.Any
			}
		}
		return types.Int
	case tokenBitwiseAnd, tokenBitwiseOrUnion, tokenBitwiseNotOrXOr, tokenShiftLeft,
		tokenShiftRight, tokenArithShiftRight, tokenModulo, tokenMinus, tokenAdd, tokenMultiply:
		// could be number, int, float
		return types.Number
	case tokenDivide, tokenExponent:
		// should always be float except tables
		for _, x := range ex.exprs {
			kind := x.inferType()
			if kind != types.Number && kind != types.Int && kind != types.Float {
				return types.Any
			}
		}
		return types.Float
	case tokenEq, tokenNe:
		// should always be bool except tables
		for _, x := range ex.exprs {
			kind := x.inferType()
			if _, isTbl := kind.(*types.Table); isTbl {
				return types.Any
			}
		}
		return types.Bool
	case tokenLt, tokenLe, tokenGt, tokenGe:
		// should always be bool except tables
		for _, x := range ex.exprs {
			kind := x.inferType()
			if kind != types.String && kind != types.Number && kind != types.Int && kind != types.Float {
				return types.Any
			}
		}
		return types.Bool
	case tokenAnd, tokenOr, tokenNilCoalesce:
		// boolean operators any|or are often used to return the second or first value for assignment.
		return types.Any
	default:
		return types.Any
	}
}

// constFold does quick optimizations during the parsing phase to establish constants
// in the math, and simplify the math to just loading constants instead of repeatedly
// doing the math in the vm.
func constFold(ex *exInfixOp) expression {
	if ex.operand == tokenConcat {
		if exIsConcatFoldable(ex.exprs[0]) && exIsConcatFoldable(ex.exprs[1]) {
			return &exString{val: exToString(ex.exprs[0]) + exToString(ex.exprs[1]), LineInfo: ex.LineInfo}
		} else if infix, isInfix := ex.exprs[1].(*exInfixOp); isInfix && infix.operand == tokenConcat {
			infix.exprs = append([]expression{ex.exprs[0]}, infix.exprs...)
			return infix
		}
	} else if ex.operand == tokenNilCoalesce {
		if exIsNil(ex.exprs[0]) {
			return ex.exprs[1]
		} else if _, isBool := ex.exprs[0].(*exBool); isBool {
			return ex.exprs[0]
		} else if _, isConst := exIsConst(ex.exprs[0]); isConst {
			return ex.exprs[0]
		}
		return ex
	} else if exIsNum(ex.exprs[0]) && exIsNum(ex.exprs[1]) {
		switch ex.operand {
		case tokenBitwiseAnd, tokenBitwiseOrUnion, tokenBitwiseNotOrXOr, tokenShiftLeft,
			tokenShiftRight, tokenArithShiftRight:
			if _, lok := exToIntExact(ex.exprs[0]); lok {
				if _, rok := exToIntExact(ex.exprs[1]); rok {
					return foldIntArith(ex)
				}
			}
			return ex
		case tokenDivide, tokenExponent:
			return foldFloatArith(ex)
		case tokenEq, tokenNe, tokenLt, tokenLe, tokenGt, tokenGe:
			return foldCompare(ex)
		case tokenAnd:
			return ex.exprs[1]
		case tokenOr:
			return ex.exprs[0]
		default:
			_, lisInt := ex.exprs[0].(*exInteger)
			_, risInt := ex.exprs[1].(*exInteger)
			if lisInt && risInt {
				return foldIntArith(ex)
			}
			return foldFloatArith(ex)
		}
	} else if ex.operand == tokenEq && exIsString(ex.exprs[0]) && exIsString(ex.exprs[1]) {
		return &exBool{val: exToString(ex.exprs[0]) == exToString(ex.exprs[1]), LineInfo: ex.LineInfo}
	} else if ex.operand == tokenNe && exIsString(ex.exprs[0]) && exIsString(ex.exprs[1]) {
		return &exBool{val: exToString(ex.exprs[0]) != exToString(ex.exprs[1]), LineInfo: ex.LineInfo}
	}
	return ex
}

func foldCompare(ex *exInfixOp) expression {
	lint, lIsInt := ex.exprs[0].(*exInteger)
	rint, rIsInt := ex.exprs[1].(*exInteger)
	var order int
	switch {
	case lIsInt && rIsInt:
		order = cmp.Compare(lint.val, rint.val)
	case (lIsInt && !exIntFitsFloat(lint.val)) || (rIsInt && !exIntFitsFloat(rint.val)):
		return ex
	default:
		lval, rval := exToFloat(ex.exprs[0]), exToFloat(ex.exprs[1])
		if math.IsNaN(lval) || math.IsNaN(rval) {
			return &exBool{val: ex.operand == tokenNe, LineInfo: ex.LineInfo}
		}
		order = cmp.Compare(lval, rval)
	}

	var val bool
	switch ex.operand {
	case tokenEq:
		val = order == 0
	case tokenNe:
		val = order != 0
	case tokenLt:
		val = order < 0
	case tokenLe:
		val = order <= 0
	case tokenGt:
		val = order > 0
	case tokenGe:
		val = order >= 0
	}
	return &exBool{val: val, LineInfo: ex.LineInfo}
}

func exIntFitsFloat(i int64) bool {
	const maxExactFloatInt = 1 << 53
	return i >= -maxExactFloatInt && i <= maxExactFloatInt
}

func foldIntArith(ex *exInfixOp) expression {
	lval, rval := exToInt(ex.exprs[0]), exToInt(ex.exprs[1])
	switch tokenToMetaMethod[ex.operand] {
	case MetaAdd:
		return &exInteger{val: lval + rval, LineInfo: ex.LineInfo}
	case MetaSub:
		return &exInteger{val: lval - rval, LineInfo: ex.LineInfo}
	case MetaMul:
		return &exInteger{val: lval * rval, LineInfo: ex.LineInfo}
	case MetaIDiv:
		if rval == 0 {
			return ex // cannot fold div by 0
		}
		q := lval / rval
		if lval%rval != 0 && (lval < 0) != (rval < 0) {
			q--
		}
		return &exInteger{val: q, LineInfo: ex.LineInfo}
	case MetaUNM:
		return &exInteger{val: -lval, LineInfo: ex.LineInfo}
	case MetaMod:
		if rval == 0 {
			return ex // cannot fold div by 0
		}
		r := lval % rval
		if r != 0 && (r < 0) != (rval < 0) {
			r += rval
		}
		return &exInteger{val: r, LineInfo: ex.LineInfo}
	case MetaBAnd:
		return &exInteger{val: lval & rval, LineInfo: ex.LineInfo}
	case MetaBOr:
		return &exInteger{val: lval | rval, LineInfo: ex.LineInfo}
	case MetaBXOr:
		return &exInteger{val: lval ^ rval, LineInfo: ex.LineInfo}
	case MetaShl:
		if rval > 0 {
			return &exInteger{val: lval << rval, LineInfo: ex.LineInfo}
		}
		return &exInteger{val: lval >> int64(math.Abs(float64(rval))), LineInfo: ex.LineInfo}
	case MetaShr:
		// logical shift: fills vacant bits with zeros regardless of sign,
		// per the Lua 5.4 spec, unlike Go's native sign-extending int64 >>.
		if rval > 0 {
			return &exInteger{val: int64(uint64(lval) >> rval), LineInfo: ex.LineInfo}
		}
		return &exInteger{val: lval << int64(math.Abs(float64(rval))), LineInfo: ex.LineInfo}
	case MetaSar:
		// arithmetic shift: sign-extends, matching Go's native int64 >>.
		if rval > 0 {
			return &exInteger{val: lval >> rval, LineInfo: ex.LineInfo}
		}
		return &exInteger{val: lval << int64(math.Abs(float64(rval))), LineInfo: ex.LineInfo}
	case MetaBNot:
		return &exInteger{val: ^lval, LineInfo: ex.LineInfo}
	default:
		panic(fmt.Sprintf("cannot perform float %v op", tokenToMetaMethod[ex.operand]))
	}
}

func foldFloatArith(ex *exInfixOp) expression {
	lval, rval := exToFloat(ex.exprs[0]), exToFloat(ex.exprs[1])
	switch tokenToMetaMethod[ex.operand] {
	case MetaAdd:
		return &exFloat{val: lval + rval, LineInfo: ex.LineInfo}
	case MetaSub:
		return &exFloat{val: lval - rval, LineInfo: ex.LineInfo}
	case MetaMul:
		return &exFloat{val: lval * rval, LineInfo: ex.LineInfo}
	case MetaDiv:
		return &exFloat{val: lval / rval, LineInfo: ex.LineInfo}
	case MetaPow:
		return &exFloat{val: math.Pow(lval, rval), LineInfo: ex.LineInfo}
	case MetaIDiv:
		return &exFloat{val: math.Floor(lval / rval), LineInfo: ex.LineInfo}
	case MetaUNM:
		return &exFloat{val: -lval, LineInfo: ex.LineInfo}
	case MetaMod:
		r := math.Mod(lval, rval)
		if r != 0 && (r < 0) != (rval < 0) {
			r += rval
		}
		return &exFloat{val: r, LineInfo: ex.LineInfo}
	default:
		panic(fmt.Sprintf("cannot perform float %v op", tokenToMetaMethod[ex.operand]))
	}
}

// unaryExpression will process a unary token with a value. If the value can be
// folded then a simple expression is returned. However if it cannot be folded,
// the last expression is discharged and the unary expression is returned for future
// folding as well.
func unaryExpression(tk *token, valDesc expression) expression {
	switch tk.Kind {
	case tokenNot:
		switch tval := valDesc.(type) {
		case *exString, *exInteger, *exFloat:
			return &exBool{val: false, LineInfo: tk.LineInfo}
		case *exBool:
			return &exBool{val: !tval.val, LineInfo: tk.LineInfo}
		case *exNil:
			return &exBool{val: true, LineInfo: tk.LineInfo}
		}
		return &exUnaryOp{op: bytecode.NOT, val: valDesc, LineInfo: tk.LineInfo}
	case tokenMinus:
		switch tval := valDesc.(type) {
		case *exInteger:
			return &exInteger{val: -tval.val, LineInfo: tk.LineInfo}
		case *exFloat:
			return &exFloat{val: -tval.val, LineInfo: tk.LineInfo}
		}
		return &exUnaryOp{op: bytecode.UNM, val: valDesc, LineInfo: tk.LineInfo}
	case tokenLength:
		// if this is simply a string constant, we can just loan an integer instead of calling length
		if str, isStr := valDesc.(*exString); isStr {
			return &exInteger{val: int64(len(str.val)), LineInfo: tk.LineInfo}
		}
		return &exUnaryOp{op: bytecode.LEN, val: valDesc, LineInfo: tk.LineInfo}
	case tokenBitwiseNotOrXOr:
		if ival, ok := exToIntExact(valDesc); ok {
			return &exInteger{val: ^ival, LineInfo: tk.LineInfo}
		}
		return &exUnaryOp{op: bytecode.BNOT, val: valDesc, LineInfo: tk.LineInfo}
	default:
		panic("unknown unary")
	}
}

func exIsConcatFoldable(ex expression) bool {
	if fval, isFloat := ex.(*exFloat); isFloat {
		return !math.IsInf(fval.val, 0) && !math.IsNaN(fval.val)
	}
	return exIsString(ex) || exIsNum(ex)
}

func exIsString(ex expression) bool {
	_, isString := ex.(*exString)
	return isString
}

func exIsNum(ex expression) bool {
	switch ex.(type) {
	case *exInteger, *exFloat:
		return true
	}
	return false
}

func exToString(ex expression) string {
	switch expr := ex.(type) {
	case *exString:
		return expr.val
	case *exFloat:
		return FormatFloat(expr.val)
	case *exInteger:
		return strconv.FormatInt(expr.val, 10)
	default:
		panic("cannot convert to string")
	}
}

// FormatFloat formats a float like Lua's tostring: with 14 significant digits
// and a trailing .0 when it would otherwise read as an integer.
func FormatFloat(val float64) string {
	str := FormatFloatG(val)
	if strings.Trim(str, "-0123456789") == "" {
		str += ".0"
	}
	return str
}

// FormatFloatG formats a float like C's %.14g, which is how Lua writes numbers
// to files.
func FormatFloatG(val float64) string {
	if str, isNonFinite := NonFiniteString(val); isNonFinite {
		return str
	}
	return strconv.FormatFloat(val, 'g', 14, 64)
}

// NonFiniteString returns the C formatting of infinities and NaN.
func NonFiniteString(val float64) (string, bool) {
	switch {
	case math.IsInf(val, 1):
		return "inf", true
	case math.IsInf(val, -1):
		return "-inf", true
	case math.IsNaN(val) && math.Signbit(val):
		return "-nan", true
	case math.IsNaN(val):
		return "nan", true
	default:
		return "", false
	}
}

func exToInt(ex expression) int64 {
	switch tex := ex.(type) {
	case *exInteger:
		return tex.val
	case *exFloat:
		return int64(tex.val)
	default:
		panic("tried to cast non number expression to int")
	}
}

func exToIntExact(ex expression) (int64, bool) {
	switch tex := ex.(type) {
	case *exInteger:
		return tex.val, true
	case *exFloat:
		if math.IsNaN(tex.val) || math.IsInf(tex.val, 0) || tex.val != math.Trunc(tex.val) {
			return 0, false
		}
		if tex.val < -9223372036854775808.0 || tex.val >= 9223372036854775808.0 {
			return 0, false
		}
		return int64(tex.val), true
	default:
		return 0, false
	}
}

func exIsNil(ex expression) bool {
	switch ex.(type) {
	case *exNil:
		return true
	}
	return false
}

func exToFloat(ex expression) float64 {
	switch tex := ex.(type) {
	case *exInteger:
		return float64(tex.val)
	case *exFloat:
		return tex.val
	default:
		panic("tried to cast non number expression to float")
	}
}

func dischargeMaybeConst(p *Parser, fn *FnProto, ex expression, dst uint8) (uint8, bool, error) {
	if k, isK := exIsConst(ex); isK {
		addr, err := fn.addConst(p, k)
		if err != nil {
			return dst, false, err
		}
		if addr <= p.config.MaxInlineConst {
			return uint8(addr), true, nil
		}
	}
	return dst, false, ex.discharge(p, fn, dst)
}

func exIsTruthyConst(expr expression) bool {
	switch ex := expr.(type) {
	case *exNil:
		return false
	case *exBool:
		return ex.val
	default:
		return true
	}
}

// foldConst copies a value that a local constant can be folded into to linfo,
// it returns nil for any other expression.
func foldConst(expr expression, linfo LineInfo) expression {
	switch ex := expr.(type) {
	case *exString:
		return &exString{val: ex.val, LineInfo: linfo}
	case *exFloat:
		return &exFloat{val: ex.val, LineInfo: linfo}
	case *exInteger:
		return &exInteger{val: ex.val, LineInfo: linfo}
	case *exBool:
		return &exBool{val: ex.val, LineInfo: linfo}
	case *exNil:
		if ex.num == 0 {
			return &exNil{LineInfo: linfo}
		}
	}
	return nil
}

func exIsConst(expr expression) (any, bool) {
	switch ex := expr.(type) {
	case *exString:
		return ex.val, true
	case *exFloat:
		return ex.val, true
	case *exInteger:
		return ex.val, true
	default:
		return nil, false
	}
}

func inferTypeArray(exprs []expression) []types.Definition {
	defns := make([]types.Definition, len(exprs))
	for i, ex := range exprs {
		defns[i] = ex.inferType()
	}
	return defns
}
