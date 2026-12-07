package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/tanema/luaf/internal/bytecode"
	"github.com/tanema/luaf/internal/conf"
	"github.com/tanema/luaf/internal/parse"
)

type (
	frame struct {
		prev         *frame // parent frames
		fn           *parse.FnProto
		xargs        []any
		upvals       []*upvalueBroker // upvals passed to the scope
		openBrokers  []*upvalueBroker // upvals created by the scope
		tbcValues    []int64          // values that require closing
		framePointer int64            // stack pointer to 0 of the running frame
		pc           int64
	}
	callInfo struct {
		parse.LineInfo
		filename string
		name     string
	}
	// VM is the interpreter runtime that does everything in memory.
	VM struct {
		ctx        context.Context
		cancel     func()
		env        *Table
		yieldFrame *frame
		vmargs     []any
		Stack      []any

		callDepth int64
		callStack []callInfo
		top       int64
		stackLock sync.Mutex
		gcOff     bool

		yieldable bool
		yielded   bool
		status    threadstate

		Config conf.Config
	}
	// InterruptKind distinguishes Interrupts to change the behaviour when an Interrupt
	// was returned from a function call.
	InterruptKind int
	// Interrupt is an error type that allows the VM to react to the kind. For instance
	// debug, yield, or exit.
	Interrupt struct {
		kind InterruptKind
		code int
		flag bool
	}

	threadstate string
)

const (
	threadStateRunning   threadstate = "running"
	threadStateSuspended threadstate = "suspended"
	threadStateDead      threadstate = "dead"
)

const (
	coreCallstackFilename = "<core>"

	// InterruptExit will interrupt the vm and exit the entire application.
	InterruptExit InterruptKind = iota
	// InterruptYield is only allowed in coroutines and will yield the coroutine to the parent.
	InterruptYield
)

var safeCallNoop = Fn("safe call", func(*VM, []any) ([]any, error) { return nil, nil })

var forNumMsgs = []string{
	"bad 'for' initial value (number expected, got %v)",
	"bad 'for' limit (number expected, got %v)",
	"bad 'for' step (number expected, got %v)",
}

func (interrupt *Interrupt) Error() string {
	return fmt.Sprintf("VM interrupt %v", interrupt.kind)
}

var bytecodeToMetaMethod = map[bytecode.Op]parse.MetaMethod{
	bytecode.ADD:   parse.MetaAdd,
	bytecode.ADDI:  parse.MetaAdd,
	bytecode.ADDK:  parse.MetaAdd,
	bytecode.SUB:   parse.MetaSub,
	bytecode.SUBK:  parse.MetaSub,
	bytecode.MUL:   parse.MetaMul,
	bytecode.MULK:  parse.MetaMul,
	bytecode.DIV:   parse.MetaDiv,
	bytecode.DIVK:  parse.MetaDiv,
	bytecode.MOD:   parse.MetaMod,
	bytecode.MODK:  parse.MetaMod,
	bytecode.POW:   parse.MetaPow,
	bytecode.POWK:  parse.MetaPow,
	bytecode.IDIV:  parse.MetaIDiv,
	bytecode.IDIVK: parse.MetaIDiv,
	bytecode.BAND:  parse.MetaBAnd,
	bytecode.BANDK: parse.MetaBAnd,
	bytecode.BOR:   parse.MetaBOr,
	bytecode.BORK:  parse.MetaBOr,
	bytecode.BXOR:  parse.MetaBXOr,
	bytecode.BXORK: parse.MetaBXOr,
	bytecode.SHL:   parse.MetaShl,
	bytecode.SHLI:  parse.MetaShl,
	bytecode.SHR:   parse.MetaShr,
	bytecode.SHRI:  parse.MetaShr,
	bytecode.SAR:   parse.MetaSar,
	bytecode.UNM:   parse.MetaUNM,
	bytecode.BNOT:  parse.MetaBNot,
	bytecode.EQ:    parse.MetaEq,
	bytecode.EQI:   parse.MetaEq,
	bytecode.EQK:   parse.MetaEq,
	bytecode.LT:    parse.MetaLt,
	bytecode.LE:    parse.MetaLe,
	bytecode.LTI:   parse.MetaLt,
	bytecode.LEI:   parse.MetaLe,
	bytecode.GTI:   parse.MetaLt,
	bytecode.GEI:   parse.MetaLe,
}

// New will create a new vm for evaluating. It will establish the initial stack,
// setup the environment and globals, and make any extra arguments provided available
// as the arg value in luaf.
func New(ctx context.Context, cfg conf.Config, clargs ...string) (*VM, error) {
	argsArr, argsMap := argsToTableValues(clargs)
	vm, err := buildVM(ctx, createDefaultEnv(true), cfg, argsArr)
	if err != nil {
		return nil, err
	} else if err := vm.SetGlobal("_G", vm.env); err != nil {
		return nil, err
	} else if err := vm.SetGlobal("arg", NewTable(argsArr, argsMap)); err != nil {
		return nil, err
	}
	return vm, nil
}

func buildVM(ctx context.Context, env *Table, cfg conf.Config, args []any) (*VM, error) {
	ctx, cancel := context.WithCancel(ctx)
	newVM := &VM{
		ctx:       ctx,
		cancel:    cancel,
		callDepth: -1,
		callStack: make([]callInfo, 100),
		Stack:     make([]any, cfg.InitialStackSize),
		env:       env,
		status:    threadStateRunning,
		vmargs:    args,
		Config:    cfg,
	}
	return newVM, newVM.Run("<builtin>", builtinLib)
}

// SystemConfig loads the luaf system config file.
func SystemConfig(cfg *conf.Config) error {
	file, err := conf.SystemConfigFile()
	if err != nil {
		return err
	}
	filename := file.Name()
	if err := file.Close(); err != nil {
		return err
	}
	return ConfigFile(filename, cfg)
}

// ConfigFile is a shortcut to use lua as a configuration language. It will set
// the struct passed to this method as a global `config` that fields can then be
// set on and retrieved from.
func ConfigFile(filename string, dst any) error {
	src, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	cfg := conf.New()

	if fn, err := parse.Parse(filename, src, parse.ModeText, cfg); err != nil {
		return err
	} else if vm, err := New(context.Background(), cfg); err != nil {
		return err
	} else if err = vm.SetGlobal("config", dst); err != nil {
		return err
	} else if _, err = vm.Eval(fn); err != nil {
		return err
	} else if err = vm.GetGlobal("config", dst); err != nil {
		return err
	} else if err = vm.Close(); err != nil {
		return err
	}

	return nil
}

func (vm *VM) String() string {
	return fmt.Sprintf("thread %p", vm)
}

// Run allows executing small lua source directly. Great for calling a method
// already loaded into the environment.
func (vm *VM) Run(label, src string) error {
	fn, err := parse.Parse(label, strings.NewReader(src), parse.ModeText, vm.Config)
	if err != nil {
		vm.cancel()
		return err
	} else if _, err = vm.Eval(fn); err != nil {
		vm.cancel()
		return err
	}
	return nil
}

func (vm *VM) newYieldable(fn any) (*VM, error) {
	if typeName(fn) != typeNameFunction {
		return nil, fmt.Errorf("cannot create a thread from a %s", typeName(fn))
	}
	newVM, err := buildVM(vm.ctx, vm.env, vm.Config, vm.vmargs)
	if err != nil {
		return nil, err
	}
	newVM.yieldable = true
	newVM.yielded = true
	newVM.status = threadStateSuspended
	f, err := newVM.callFrame(fn, []any{})
	if err != nil {
		return nil, err
	}
	newVM.yieldFrame = f
	return newVM, newVM.pushCallstack(f.fn.Name, f.fn.Filename, f.fn.LineInfo)
}

// Eval will take in the parsed fnproto returned from parse and evaluate it.
func (vm *VM) Eval(fn *parse.FnProto) ([]any, error) {
	// push the fn because the vm always expects that the fn value is at framePointer-1
	ifn, err := vm.push(&Closure{val: fn})
	if err != nil {
		return nil, err
	}
	res, err := vm.eval(vm.newEnvFrame(fn, ifn+1, vm.vmargs), true)
	return res, err
}

func (vm *VM) pushCallstack(name, filename string, li parse.LineInfo) error {
	if vm.callDepth+1 >= conf.MAXCALLDEPTH {
		return errors.New("stack overflow")
	}
	ensureSize(&vm.callStack, int(vm.callDepth+1))
	vm.callDepth++
	vm.callStack[vm.callDepth].LineInfo = li
	vm.callStack[vm.callDepth].name = name
	vm.callStack[vm.callDepth].filename = filename
	return nil
}

func (vm *VM) popCallstack() {
	vm.callDepth--
}

func (vm *VM) newEnvFrame(fn *parse.FnProto, fp int64, xargs []any) *frame {
	return vm.newFrame(fn, fp, 0, []*upvalueBroker{{name: _ENVName, val: vm.env}}, xargs...)
}

func (vm *VM) newFrame(fn *parse.FnProto, fp, pc int64, upvals []*upvalueBroker, xargs ...any) *frame {
	return &frame{
		fn:           fn,
		framePointer: fp,
		pc:           pc,
		xargs:        xargs,
		upvals:       upvals,
	}
}

func (vm *VM) resume(params []any) ([]any, error) {
	if !vm.yielded {
		return []any{false, errors.New("vm was not yielded and has no state to resume")}, nil
	}
	vm.yielded = false
	f := vm.yieldFrame
	vm.yieldFrame = nil
	if _, err := vm.push(params...); err != nil {
		return []any{false, err}, nil //nolint:nilerr
	}
	res, err := vm.eval(f, false)
	if err != nil {
		if intr, ok := errors.AsType[*Interrupt](err); ok && intr.kind == InterruptYield {
			return res, nil
		}
		return []any{false, err}, nil
	}
	return append([]any{true}, res...), nil
}

func (vm *VM) eval(f *frame, pushFrame bool) ([]any, error) {
	if pushFrame {
		if err := vm.pushCallstack(f.fn.Name, f.fn.Filename, f.fn.LineInfo); err != nil {
			return nil, err
		}
	}
	vm.status = threadStateRunning

	for {
		if err := vm.ctx.Err(); err != nil { // cancelled context
			vm.status = threadStateDead
			return nil, errors.New("vm interrupted")
		}

		var err error
		if int64(len(f.fn.ByteCodes)) <= f.pc {
			vm.status = threadStateDead
			return nil, nil
		}

		instruction := f.fn.ByteCodes[f.pc]
		var li parse.LineInfo
		// guard here really only so that line traces are not required for tests
		if f.pc < int64(len(f.fn.LineTrace)) {
			li = f.fn.LineTrace[f.pc]
		}
		op := bytecode.GetOp(instruction)
		switch op {
		case bytecode.MOVE:
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), vm.get(f, bytecode.GetB(instruction), false))
		case bytecode.LOADK:
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), f.fn.GetConst(bytecode.GetBx(instruction)))
		case bytecode.LOADI:
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), bytecode.GetsBx(instruction))
		case bytecode.LOADF:
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), float64(bytecode.GetsBx(instruction)))
		case bytecode.LOADFALSE:
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), false)
		case bytecode.LFALSESKIP:
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), false)
			f.pc++
		case bytecode.LOADTRUE:
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), true)
		case bytecode.LOADNIL:
			a := bytecode.GetA(instruction)
			b := bytecode.GetBx(instruction)
			for i := a; i <= a+b; i++ {
				if err = vm.setStack(f.framePointer+i, nil); err != nil {
					goto VM_ERROR
				}
			}
		case bytecode.NEWTABLE:
			dst := f.framePointer + bytecode.GetA(instruction)
			nvals := int(bytecode.GetvB(instruction))
			nkeyed := int(bytecode.GetvC(instruction))
			if hasExtraArgs := bytecode.GetK(instruction); hasExtraArgs {
				f.pc++
				extraARg := f.fn.ByteCodes[f.pc]
				if argop := bytecode.GetOp(extraARg); argop != bytecode.EXARG {
					err = fmt.Errorf("expected EXARG instruction but found %s", op.ToString())
					goto VM_ERROR
				}
				nvals = int(bytecode.GetAx(extraARg)) - 1
			}

			err = vm.setStack(dst, newSizedTable(nvals, nkeyed))
		case bytecode.ADD, bytecode.SUB, bytecode.MUL, bytecode.DIV, bytecode.MOD, bytecode.POW, bytecode.IDIV,
			bytecode.BAND, bytecode.BOR, bytecode.BXOR, bytecode.SHL, bytecode.SHR, bytecode.SAR, bytecode.UNM, bytecode.BNOT:
			bReg, cReg := bytecode.GetB(instruction), bytecode.GetC(instruction)
			bVal := vm.get(f, bReg, false)
			cVal := vm.get(f, cReg, false)
			var val any
			if val, err = arith(vm, bytecodeToMetaMethod[op], bVal, cVal); err != nil {
				err = vm.annotateArithErr(f, bytecodeToMetaMethod[op], bVal, bReg, cReg, err)
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val); err != nil {
				goto VM_ERROR
			}
		case bytecode.ADDI, bytecode.SHLI, bytecode.SHRI:
			bReg := bytecode.GetB(instruction)
			bVal := vm.get(f, bReg, false)
			cVal := bytecode.GetsC(instruction)
			mmethod := bytecodeToMetaMethod[op]
			if ival, isInt := bVal.(int64); isInt {
				err = vm.setStack(f.framePointer+bytecode.GetA(instruction), intArith(mmethod, ival, cVal))
			} else {
				var val any
				if val, err = arith(vm, mmethod, bVal, cVal); err != nil {
					err = vm.annotate(f, bReg, err)
					goto VM_ERROR
				}
				err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val)
			}
		case bytecode.ADDK, bytecode.SUBK, bytecode.MULK, bytecode.DIVK, bytecode.MODK, bytecode.POWK,
			bytecode.IDIVK, bytecode.BANDK, bytecode.BORK, bytecode.BXORK:
			bReg := bytecode.GetB(instruction)
			bVal := vm.get(f, bReg, false)
			cVal := f.fn.GetConst(bytecode.GetC(instruction))
			var val any
			if val, err = arith(vm, bytecodeToMetaMethod[op], bVal, cVal); err != nil {
				err = vm.annotate(f, bReg, err)
				goto VM_ERROR
			}
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val)
		case bytecode.NOT:
			val := !toBool(vm.get(f, bytecode.GetB(instruction), bytecode.GetK(instruction)))
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val)
		case bytecode.CONCAT:
			b := bytecode.GetB(instruction)
			c := bytecode.GetC(instruction)
			if c < b {
				c = b + 1
			}
			result := vm.get(f, b, false)
			for i := b + 1; i <= c; i++ {
				next := vm.get(f, i, false)
				aCoercable := isString(result) || isNumber(result)
				bCoercable := isString(next) || isNumber(next)
				var didDelegate bool
				var res []any
				if aCoercable && bCoercable {
					result = ToString(result) + ToString(next)
				} else if didDelegate, res, err = vm.delegateMetamethodBinop(parse.MetaConcat, result, next); err != nil {
					goto VM_ERROR
				} else if didDelegate && len(res) > 0 {
					result = res[0]
				} else {
					bad := result
					if aCoercable {
						bad = next
					}
					err = fmt.Errorf("attempt to concatenate a %v value", nameOfType(bad))
					goto VM_ERROR
				}
			}
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), result)
		case bytecode.TBC:
			f.tbcValues = append(f.tbcValues, f.framePointer+bytecode.GetA(instruction))
		case bytecode.JMP:
			f.pc += bytecode.GetJump(instruction)
		case bytecode.CLOSE:
			vm.closeRange(f, bytecode.GetA(instruction))
		case bytecode.EQ:
			expected := bytecode.GetA(instruction) != 0
			lVal := vm.get(f, bytecode.GetB(instruction), false)
			rVal := vm.get(f, bytecode.GetC(instruction), false)
			var isEq bool
			if isEq, err = eq(vm, lVal, rVal); err != nil {
				goto VM_ERROR
			} else if isEq != expected {
				f.pc++
			}
		case bytecode.EQI:
			expected := bytecode.GetA(instruction) != 0
			lVal := vm.get(f, bytecode.GetB(instruction), false)
			rVal := bytecode.GetsC(instruction)
			var isEq bool
			if isEq, err = eq(vm, lVal, rVal); err != nil {
				goto VM_ERROR
			} else if isEq != expected {
				f.pc++
			}
		case bytecode.EQK:
			expected := bytecode.GetA(instruction) != 0
			lVal := vm.get(f, bytecode.GetB(instruction), false)
			rVal := f.fn.GetConst(bytecode.GetC(instruction))
			var isEq bool
			if isEq, err = eq(vm, lVal, rVal); err != nil {
				goto VM_ERROR
			} else if isEq != expected {
				f.pc++
			}
		case bytecode.LT, bytecode.LTI, bytecode.LE, bytecode.LEI, bytecode.GTI, bytecode.GEI:
			expected := bytecode.GetA(instruction) != 0
			lVal := vm.get(f, bytecode.GetB(instruction), false)
			var rVal any
			if op == bytecode.LT || op == bytecode.LE {
				rVal = vm.get(f, bytecode.GetC(instruction), false)
			} else {
				rVal = bytecode.GetsC(instruction)
			}
			if op == bytecode.GTI || op == bytecode.GEI {
				lVal, rVal = rVal, lVal
			}
			var isMatch bool
			if isMatch, err = lessThan(vm, bytecodeToMetaMethod[op], lVal, rVal); err != nil {
				goto VM_ERROR
			} else if isMatch != expected {
				f.pc++
			}
		case bytecode.TEST:
			expected := bytecode.GetK(instruction)
			actual := toBool(vm.get(f, bytecode.GetA(instruction), false))
			if expected != actual {
				f.pc++
			}
		case bytecode.TESTSET:
			dst := f.framePointer + bytecode.GetA(instruction)
			bVal := vm.get(f, bytecode.GetB(instruction), false)
			expected := bytecode.GetK(instruction)
			if expected != toBool(bVal) {
				f.pc++
			} else {
				err = vm.setStack(dst, bVal)
			}
		case bytecode.LEN:
			val := vm.get(f, bytecode.GetB(instruction), bytecode.GetK(instruction))
			dst := f.framePointer + bytecode.GetA(instruction)
			if isString(val) {
				err = vm.setStack(dst, int64(len(val.(string))))
			} else if tbl, isTbl := val.(*Table); isTbl {
				if method := findMetavalue(parse.MetaLen, tbl); method != nil {
					var res []any
					res, err = vm.call(method, []any{tbl})
					if err != nil {
						goto VM_ERROR
					} else if len(res) > 0 {
						if err = vm.setStack(dst, res[0]); err != nil {
							goto VM_ERROR
						}
					} else if err = vm.setStack(dst, nil); err != nil {
						goto VM_ERROR
					}
				} else {
					if err = vm.setStack(dst, int64(len(tbl.val))); err != nil {
						goto VM_ERROR
					}
				}
			} else {
				err = fmt.Errorf("attempt to get length of a %v value", nameOfType(val))
				goto VM_ERROR
			}
		case bytecode.GETTABLE:
			keyIdx := bytecode.GetC(instruction)
			keyK := bytecode.GetK(instruction)
			tblReg := bytecode.GetB(instruction)
			tbl := vm.get(f, tblReg, false)
			var val any
			if val, err = vm.index(tbl, nil, vm.get(f, keyIdx, keyK)); err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val); err != nil {
				goto VM_ERROR
			}
		case bytecode.GETI:
			tblReg := bytecode.GetB(instruction)
			tbl := vm.get(f, tblReg, false)
			var val any
			if val, err = vm.index(tbl, nil, bytecode.GetC(instruction)); err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val); err != nil {
				goto VM_ERROR
			}
		case bytecode.GETFIELD:
			tblReg := bytecode.GetB(instruction)
			tbl := vm.get(f, tblReg, false)
			var val any
			if val, err = vm.index(tbl, nil, f.fn.GetConst(bytecode.GetC(instruction))); err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val); err != nil {
				goto VM_ERROR
			}
		case bytecode.SETTABLE:
			tblReg := bytecode.GetA(instruction)
			keyIdx := bytecode.GetB(instruction)
			valueIdx := bytecode.GetC(instruction)
			konst := bytecode.GetK(instruction)
			err = vm.newIndex(
				vm.get(f, tblReg, false),
				vm.get(f, keyIdx, false),
				vm.get(f, valueIdx, konst),
			)
			if err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			}
			vm.Stack[f.framePointer+keyIdx] = nil
			if !konst {
				vm.Stack[f.framePointer+valueIdx] = nil
			}
		case bytecode.SETI:
			tblReg := bytecode.GetA(instruction)
			valueIdx := bytecode.GetC(instruction)
			konst := bytecode.GetK(instruction)
			err = vm.newIndex(
				vm.get(f, tblReg, false),
				bytecode.GetB(instruction),
				vm.get(f, valueIdx, konst),
			)
			if err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			}
			if !konst {
				vm.Stack[f.framePointer+valueIdx] = nil
			}
		case bytecode.SETFIELD:
			tblReg := bytecode.GetA(instruction)
			valueIdx := bytecode.GetC(instruction)
			konst := bytecode.GetK(instruction)
			err = vm.newIndex(
				vm.get(f, tblReg, false),
				f.fn.GetConst(bytecode.GetB(instruction)),
				vm.get(f, valueIdx, konst),
			)
			if err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			}
			if !konst {
				vm.Stack[f.framePointer+valueIdx] = nil
			}
		case bytecode.SETLIST:
			itbl := bytecode.GetA(instruction)
			tbl, ok := vm.get(f, itbl, false).(*Table)
			if !ok {
				err = fmt.Errorf("attempt to index a %v value", nameOfType(vm.get(f, bytecode.GetA(instruction), false)))
				goto VM_ERROR
			}
			start := itbl + 1
			nvals := (bytecode.GetvB(instruction) - 1)
			if nvals < 0 {
				nvals = vm.top - f.framePointer - start
			}
			index := bytecode.GetvC(instruction) - 1
			if hasExtraArgs := bytecode.GetK(instruction); hasExtraArgs {
				f.pc++
				extraARg := f.fn.ByteCodes[f.pc]
				if op := bytecode.GetOp(extraARg); op != bytecode.EXARG {
					err = fmt.Errorf("expected EXARG instruction but found %s", op.ToString())
					goto VM_ERROR
				}
				index = int64(bytecode.GetAx(extraARg)) - 1
			}
			ensureSize(&tbl.val, int(index+nvals)-1)
			for i := range nvals {
				tbl.val[i+index] = vm.get(f, start+i, false)
			}
			vm.top = f.framePointer + itbl + 1
		case bytecode.GETUPVAL:
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), f.upvals[bytecode.GetB(instruction)].Get())
		case bytecode.SETUPVAL:
			f.upvals[bytecode.GetB(instruction)].Set(vm.get(f, bytecode.GetA(instruction), false))
		case bytecode.GETTABUP:
			keyIdx := bytecode.GetC(instruction)
			keyK := bytecode.GetK(instruction)
			upIdx := bytecode.GetB(instruction)
			tbl := f.upvals[upIdx].Get()
			var val any
			if val, err = vm.index(tbl, nil, vm.get(f, keyIdx, keyK)); err != nil {
				err = vm.annotateUpvalue(f, upIdx, err)
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val); err != nil {
				goto VM_ERROR
			}
		case bytecode.SETTABUP:
			upIdx := bytecode.GetA(instruction)
			valueIdx := bytecode.GetC(instruction)
			valueK := bytecode.GetK(instruction)
			err = vm.newIndex(
				f.upvals[upIdx].Get(),
				vm.get(f, bytecode.GetB(instruction), false),
				vm.get(f, valueIdx, valueK),
			)
			if err != nil {
				err = vm.annotateUpvalue(f, upIdx, err)
				goto VM_ERROR
			}
		case bytecode.SELF:
			tblReg := bytecode.GetB(instruction)
			tbl := vm.get(f, tblReg, false)
			var fn any
			if fn, err = vm.index(tbl, nil, f.fn.GetConst(bytecode.GetC(instruction))); err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction), fn); err != nil {
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction)+1, tbl); err != nil {
				goto VM_ERROR
			}
		case bytecode.CALL, bytecode.TAILCALL:
			callerFrame := f
			fnReg := bytecode.GetA(instruction)
			ifn := f.framePointer + fnReg
			nargs := bytecode.GetB(instruction) - 1
			nret := bytecode.GetC(instruction) - 1
			fnVal := vm.get(f, fnReg, false)

			rootTailCall := bytecode.GetOp(instruction) == bytecode.TAILCALL && f.prev == nil
			if bytecode.GetOp(instruction) == bytecode.TAILCALL {
				vm.popCallstack()
				vm.closeUpvalues(f)
				copy(vm.Stack[f.framePointer-1:], vm.Stack[ifn:])
				newTop := vm.top - (ifn - f.framePointer + 1)
				for i := min(vm.top, int64(len(vm.Stack))-1); i > newTop; i-- {
					vm.Stack[i] = nil
				}
				vm.top = newTop
				ifn = f.framePointer - 1
				f = f.prev
			}

			// resolve callable value. Tables can have a __call meta function, __call
			// can also return a table which might also have a meta value
			callChain := 0
		RESOLVE_FN_LOOP:
			for {
				switch tval := fnVal.(type) {
				case *Closure, *GoFunc:
					break RESOLVE_FN_LOOP
				case *Table:
					callChain++
					if callChain > conf.MAXCALLCHAIN {
						err = errors.New("'__call' chain too long; possible loop")
						goto VM_ERROR
					}
					metaFn := findMetavalue(parse.MetaCall, tval)
					if metaFn == nil {
						err = vm.annotate(callerFrame, fnReg, fmt.Errorf("attempt to call a %s value", nameOfType(tval)))
						goto VM_ERROR
					}
					fnVal = metaFn
					for i := nargs; i >= 1; i-- {
						if err = vm.setStack(ifn+i+1, vm.Stack[ifn+i]); err != nil {
							goto VM_ERROR
						}
					}
					if err = vm.setStack(ifn+1, tval); err != nil {
						goto VM_ERROR
					}
					nargs++
				case nil:
					if bytecode.GetK(instruction) {
						fnVal = safeCallNoop
						break RESOLVE_FN_LOOP
					}
					err = vm.annotate(callerFrame, fnReg, fmt.Errorf("attempt to call a %s value", nameOfType(fnVal)))
					goto VM_ERROR
				default:
					err = vm.annotate(callerFrame, fnReg, fmt.Errorf("attempt to call a %s value", nameOfType(fnVal)))
					goto VM_ERROR
				}
			}

			// Clamp top for fixed-arg calls so a vararg callee doesn't see stale
			// registers. -1 is the multiret sentinel, leave top untouched then.
			if nargs >= 0 {
				vm.top = ifn + 1 + nargs
			}

			switch tfn := fnVal.(type) {
			case *Closure:
				var xargs []any
				arity := tfn.val.Arity
				framePointer := ifn + 1

				// All vars after non-vararg params are extracted into xargs
				if framePointer+arity < vm.top {
					xargs = make([]any, max(vm.top-(ifn+arity)-1, 0))
					copy(xargs, vm.Stack[framePointer+arity:vm.top])
				}

				if tfn.val.HasNamedVararg {
					if err = vm.setStack(framePointer+arity, NewTable(xargs, nil)); err != nil {
						goto VM_ERROR
					}
					arity++
				}

				f = &frame{
					prev:         f,
					fn:           tfn.val,
					framePointer: framePointer,
					pc:           -1, // because at the end of this instruction it will be incremented
					xargs:        xargs,
					upvals:       tfn.upvalues,
					openBrokers:  []*upvalueBroker{},
					tbcValues:    []int64{},
				}
				// If the stack is smaller than parameters, pad it out
				if argc := vm.top - framePointer; argc < arity {
					for i := argc; i < arity; i++ {
						if err = vm.setStack(framePointer+i, nil); err != nil {
							goto VM_ERROR
						}
					}
				}
				if err = vm.pushCallstack(tfn.val.Name, tfn.val.Filename, li); err != nil {
					goto VM_ERROR
				}
			case *GoFunc:
				if err = vm.pushCallstack(tfn.name, coreCallstackFilename, li); err != nil {
					goto VM_ERROR
				}
				var retVals []any
				retVals, err = tfn.val(vm, vm.argsFromStack(ifn+1, nargs))
				if err != nil {
					if inrp, ok := errors.AsType[*Interrupt](err); ok {
						switch inrp.kind {
						case InterruptExit:
							if inrp.flag {
								vm.cleanShutdown(f)
							}
							os.Exit(inrp.code)
						case InterruptYield:
							if !vm.yieldable {
								err = errors.New("cannot yield from outside a coroutine")
								goto VM_ERROR
							}
							f.pc++
							vm.yieldFrame = f
							vm.yielded = true
							vm.status = threadStateSuspended
							vm.popCallstack()
							return retVals, inrp
						}
					} else {
						vm.popCallstack()
						goto VM_ERROR
					}
				}
				vm.popCallstack()
				vm.top = ifn
				if nret > 0 && len(retVals) > int(nret) {
					retVals = retVals[:nret]
				} else if len(retVals) < int(nret) {
					retVals = ensureLenNil(retVals, int(nret))
				}
				if _, err = vm.push(retVals...); err != nil {
					goto VM_ERROR
				}
				if rootTailCall {
					vm.status = threadStateDead
					return retVals, nil
				}
			}
		case bytecode.RETURN:
			addr := f.framePointer + bytecode.GetA(instruction)
			nret := (bytecode.GetB(instruction) - 1)
			if nret == -1 {
				nret = vm.top - (f.framePointer + bytecode.GetA(instruction))
			}
			if f.prev == nil {
				retVals := make([]any, nret)
				copy(retVals, vm.Stack[addr:addr+nret])
				for i, val := range retVals {
					if val == nil {
						retVals[i] = nil
					}
				}
				vm.cleanup(f, f.framePointer-1)
				vm.status = threadStateDead
				return retVals, nil
			}

			copy(vm.Stack[f.framePointer-1:], vm.Stack[addr:addr+nret])
			vm.cleanup(f, f.framePointer-1+nret)

			retVals := (vm.top - (f.framePointer - 1))
			// if we don't have enough values, insert nils to pad the amount out.
			if retVals < nret {
				for range nret - retVals {
					if _, err = vm.push(nil); err != nil {
						goto VM_ERROR
					}
				}
			}
			f = f.prev
		case bytecode.RETURN0:
			vm.cleanup(f, f.framePointer-1)
			if f.prev == nil {
				vm.status = threadStateDead
				return []any{}, nil
			}
			f = f.prev
		case bytecode.RETURN1:
			addr := f.framePointer + bytecode.GetA(instruction)
			returnVal := vm.Stack[addr]
			vm.cleanup(f, f.framePointer-1)
			if f.prev == nil {
				vm.status = threadStateDead
				return []any{returnVal}, nil
			}
			_, err = vm.push(returnVal)
			f = f.prev
		case bytecode.VARARG:
			vm.top = f.framePointer + bytecode.GetA(instruction)
			_, err = vm.push(ensureLenNil(f.xargs, int(bytecode.GetB(instruction)-1))...)
		case bytecode.CLOSURE:
			cls := f.fn.FnTable[bytecode.GetBx(instruction)]
			closureUpvals := make([]*upvalueBroker, len(cls.UpIndexes))
			for i, idx := range cls.UpIndexes {
				if idx.FromStack {
					if j, ok := search(f.openBrokers, uint64(f.framePointer)+uint64(idx.Index), findBroker); ok {
						closureUpvals[i] = f.openBrokers[j]
					} else {
						newBroker := vm.newUpValueBroker(
							idx.Name,
							vm.get(f, int64(idx.Index), false),
							uint64(f.framePointer)+uint64(idx.Index),
						)
						f.openBrokers = append(f.openBrokers, newBroker)
						closureUpvals[i] = newBroker
					}
				} else {
					closureUpvals[i] = f.upvals[idx.Index]
				}
			}
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), &Closure{val: cls, upvalues: closureUpvals})
		case bytecode.FORPREP:
			ivar := bytecode.GetA(instruction)
			hasFloat := false
			for i := ivar; i <= ivar+2; i++ {
				val := vm.get(f, i, false)
				switch val.(type) {
				case int64:
				case float64:
					hasFloat = true
				default:
					err = fmt.Errorf(forNumMsgs[i-ivar], nameOfType(val))
					goto VM_ERROR
				}
			}

			if hasFloat {
				for i := ivar; i <= ivar+2; i++ {
					if _, ok := vm.get(f, i, false).(int64); !ok {
						fVal := toFloat(vm.get(f, i, false))
						if err = vm.setStack(f.framePointer+i, fVal); err != nil {
							goto VM_ERROR
						}
					}
				}
			}

			if step := vm.get(f, ivar+2, false); toInt(step) == 0 {
				err = errors.New("0 step in numerical for")
				goto VM_ERROR
			}

			i := vm.get(f, ivar, false)
			step := vm.get(f, ivar+2, false)
			if iVal, isInt := i.(int64); isInt {
				stepVal := step.(int64)
				err = vm.setStack(f.framePointer+ivar, iVal-stepVal)
			} else {
				iVal := i.(float64)
				stepVal := step.(float64)
				err = vm.setStack(f.framePointer+ivar, iVal-stepVal)
			}

			f.pc += bytecode.GetBx(instruction)
		case bytecode.FORLOOP:
			ivar := bytecode.GetA(instruction)
			i := vm.get(f, ivar, false)
			limit := vm.get(f, ivar+1, false)
			step := vm.get(f, ivar+2, false)
			if iVal, isInt := i.(int64); isInt {
				stepVal := step.(int64)
				err = vm.setStack(f.framePointer+ivar, iVal+stepVal)
			} else {
				iVal := i.(float64)
				stepVal := step.(float64)
				err = vm.setStack(f.framePointer+ivar, iVal+stepVal)
			}
			i = vm.get(f, ivar, false)

			check := (toFloat(step) > 0 && toFloat(i) <= toFloat(limit)) ||
				(toFloat(step) < 0 && toFloat(i) >= toFloat(limit))

			if check {
				f.pc -= bytecode.GetBx(instruction)
			}
		case bytecode.TFORCALL:
			idx := bytecode.GetA(instruction)
			fn := vm.get(f, idx, false)
			var values []any
			values, err = vm.call(fn, vm.argsFromStack(f.framePointer+idx+1, 2))
			if err != nil {
				goto VM_ERROR
			}
			var ctrl any
			if len(values) > 0 {
				ctrl = values[0]
			}
			if err = vm.setStack(f.framePointer+idx+2, ctrl); err != nil {
				goto VM_ERROR
			}
			// TODO set range instead of iteration
			for i := range bytecode.GetsBx(instruction) {
				var val any
				if i < int64(len(values)) {
					val = values[i]
				}
				if err = vm.setStack(f.framePointer+idx+i+3, val); err != nil {
					goto VM_ERROR
				}
			}
		case bytecode.TFORLOOP:
			idx := bytecode.GetA(instruction)
			control := vm.get(f, idx+1, false)
			if control != nil {
				f.pc -= bytecode.GetBx(instruction)
			}
		default:
			panic(fmt.Sprintf("unhandled opcode %s. this should never happen", bytecode.ToString(instruction)))
		}
	VM_ERROR:
		// centralized eval error handling for frame cleanup and everything
		if err != nil {
			// format error before cleanup to capture callstack
			err = newRuntimeErr(vm, li, err)
			for f != nil {
				vm.cleanup(f, f.framePointer-1)
				f = f.prev
			}
			vm.status = threadStateDead
			return nil, err
		}

		// next instruction
		f.pc++
	}
}

func (vm *VM) argsFromStack(offset, nargs int64) []any {
	args := []any{}
	if nargs < 0 {
		nargs = vm.top - offset
	}
	for _, val := range vm.Stack[offset : offset+nargs] {
		if val != nil {
			args = append(args, val)
		} else {
			args = append(args, nil)
		}
	}
	if diff := int(nargs) - len(args); diff > 0 {
		for range diff {
			args = append(args, nil)
		}
	}
	return args
}

func (vm *VM) get(f *frame, id int64, isConst bool) any {
	if isConst {
		return f.fn.GetConst(id)
	}

	gID := f.framePointer + id
	if gID >= vm.top || gID < 0 || vm.Stack[gID] == nil {
		return nil
	}
	return vm.Stack[gID]
}

func (vm *VM) setStack(dst int64, val any) error {
	if dst < 0 {
		return errors.New("cannot address negatively in the stack")
	} else if err := vm.ensureStackSize(dst); err != nil {
		return err
	}
	vm.Stack[dst] = val
	if dst+1 > vm.top {
		vm.top = dst + 1
	}
	return nil
}

func (vm *VM) push(vals ...any) (int64, error) {
	if len(vals) == 0 {
		return vm.top, nil
	}
	addr := vm.top
	if err := vm.ensureStackSize(vm.top + int64(len(vals))); err != nil {
		return -1, err
	}
	for _, val := range vals {
		vm.Stack[vm.top] = val
		vm.top++
	}
	return addr, nil
}

func (vm *VM) ensureStackSize(index int64) error {
	sliceLen := int64(len(vm.Stack))
	if index < sliceLen {
		return nil
	}
	growthAmount := (index - (sliceLen - 1)) * 2
	if growthAmount+sliceLen > conf.MAXSTACKSIZE {
		growthAmount = conf.MAXSTACKSIZE - sliceLen
	}
	if growthAmount <= 0 {
		return fmt.Errorf("stack overflow %v", index)
	}
	newSlice := make([]any, sliceLen+growthAmount)
	copy(newSlice, vm.Stack)
	vm.Stack = newSlice
	return nil
}

func (vm *VM) index(source, table, key any) (any, error) {
	if table == nil {
		table = source
	}
	tbl, isTable := table.(*Table)
	if isTable {
		res, err := tbl.Get(key)
		if err != nil {
			return nil, err
		} else if res != nil {
			return res, nil
		}
	}
	metatable := getMetatable(table)
	mIndex := string(parse.MetaIndex)
	if metatable != nil && metatable.hashtable[mIndex] != nil {
		switch metaVal := metatable.hashtable[mIndex].(type) {
		case *GoFunc, *Closure:
			if res, err := vm.call(metaVal, []any{source, key}); err != nil {
				return nil, err
			} else if len(res) > 0 {
				return res[0], nil
			}
			return nil, nil
		default:
			return vm.index(source, metaVal, key)
		}
	}
	if isTable {
		return nil, nil
	}
	return nil, fmt.Errorf("attempt to index a %v value", nameOfType(table))
}

func (vm *VM) newIndex(table, key, value any) error {
	tbl, isTbl := table.(*Table)
	if isTbl {
		res, err := tbl.Get(key)
		if err != nil {
			return err
		} else if res != nil {
			return tbl.Set(key, value)
		}
	}
	metatable := getMetatable(table)
	mNewIndex := string(parse.MetaNewIndex)
	if metatable != nil && metatable.hashtable[mNewIndex] != nil {
		switch metaVal := metatable.hashtable[mNewIndex].(type) {
		case *GoFunc, *Closure:
			_, err := vm.call(metaVal, []any{table, key})
			return err
		default:
			return vm.newIndex(metaVal, key, value)
		}
	}
	if isTbl {
		return tbl.Set(key, value)
	}
	return fmt.Errorf("attempt to index a %v value", nameOfType(table))
}

func (vm *VM) delegateMetamethodBinop(op parse.MetaMethod, lval, rval any) (bool, []any, error) {
	if method := findMetavalue(op, lval); method != nil {
		ret, err := vm.call(method, []any{lval, rval})
		return true, ret, annotateMetamethodErr(op, err)
	} else if method := findMetavalue(op, rval); method != nil {
		ret, err := vm.call(method, []any{lval, rval})
		return true, ret, annotateMetamethodErr(op, err)
	}
	return false, nil, nil
}

func (vm *VM) callFrame(fn any, params []any) (*frame, error) {
	switch tfn := fn.(type) {
	case *Closure:
		ifn, err := vm.push(append([]any{tfn}, params...)...)
		return &frame{
			fn:           tfn.val,
			framePointer: ifn + 1,
			upvals:       tfn.upvalues,
		}, err
	default:
		fn := &parse.FnProto{
			Filename: coreCallstackFilename,
			LineInfo: parse.LineInfo{},
			ByteCodes: []uint32{
				bytecode.IABC(bytecode.CALL, 0, 0, 0, false),
				bytecode.IAB(bytecode.RETURN, 0, 0),
			},
		}
		ifn, err := vm.push(append([]any{fn, tfn}, params...)...)
		return &frame{framePointer: ifn + 1, fn: fn}, err
	}
}

func (vm *VM) call(fn any, params []any) ([]any, error) {
	frame, err := vm.callFrame(fn, params)
	if err != nil {
		return nil, err
	}
	return vm.eval(frame, true)
}

func (vm *VM) toString(val any) (string, error) {
	switch tin := val.(type) {
	case *Table:
		if mt := getMetatable(val); mt != nil {
			if mt.hashtable[string(parse.MetaToString)] != nil {
				res, err := vm.call(mt.hashtable[string(parse.MetaToString)], []any{val})
				if err != nil {
					return "", err
				} else if len(res) == 0 || !isString(res[0]) {
					return "", errors.New("'__tostring' must return a string")
				}
				return res[0].(string), nil
			} else if name := mt.hashtable[string(parse.MetaName)]; name != nil {
				return vm.toString(name)
			}
		}

		return fmt.Sprintf("table: %p", tin), nil
	default:
		return ToString(val), nil
	}
}

func (vm *VM) cleanShutdown(f *frame) {
	for f != nil {
		vm.cleanup(f, f.framePointer-1)
		f = f.prev
	}
	for i := range vm.Stack[:vm.top] {
		vm.Stack[i] = nil
	}
	vm.top = 0
	_ = vm.Close()
}

// Close shuts down the vm cleanly and ensures all open files are closed.
func (vm *VM) Close() error {
	if lineReader != nil {
		_ = lineReader.Close()
		lineReader = nil
	}
	_, err := stdIOClose(vm, nil)
	return err
}

func (vm *VM) closeUpvalues(f *frame) {
	for _, broker := range f.openBrokers {
		broker.Close()
	}
	for _, idx := range f.tbcValues {
		val := vm.get(&frame{}, idx, false)
		if method := findMetavalue(parse.MetaClose, val); method != nil {
			if _, err := vm.call(method, []any{val}); err != nil {
				_, _ = warn(vm, err)
			}
		} else {
			_, _ = warn(vm, "__close not defined on closable table")
		}
	}
}

func (vm *VM) cleanup(f *frame, newTop int64) {
	vm.popCallstack()
	vm.closeUpvalues(f)

	for i := min(vm.top, int64(len(vm.Stack))-1); i >= newTop; i-- {
		vm.Stack[i] = nil
	}

	vm.top = newTop
}

func (vm *VM) closeRange(f *frame, newTop int64) {
	for i := newTop; i < vm.top && i < int64(len(vm.Stack)); i++ {
		if j, ok := search(f.openBrokers, uint64(f.framePointer+i), findBroker); ok {
			f.openBrokers[j].Close()
			f.openBrokers = append(f.openBrokers[:j], f.openBrokers[j+1:]...) // remove broker
		}
	}
	vm.top = f.framePointer + newTop
}

func ensureLenNil(values []any, want int) []any {
	if want <= 0 {
		return values
	} else if len(values) > want {
		values = values[:want:want]
	} else if len(values) < want {
		for range want - len(values) {
			values = append(values, nil)
		}
	}
	return values
}

// ensures that we can safely use an index if required.
func ensureSize[T any](slice *[]T, index int) {
	sliceLen := len(*slice)
	if index < sliceLen {
		return
	}
	newSlice := make([]T, index+1)
	copy(newSlice, *slice)
	*slice = newSlice
}

// this is good for slices of non-simple datatypes.
func search[S ~[]E, E, T any](x S, target T, cmp func(E, T) bool) (int, bool) {
	for i := range x {
		if cmp(x[i], target) {
			return i, true
		}
	}
	return -1, false
}

func findBroker(b *upvalueBroker, idx uint64) bool { return idx == b.index }
