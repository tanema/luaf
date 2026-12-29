package runtime

import (
	"context"
	"errors"
	"fmt"
	"math"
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
		top          int64            // stack index past the frame's last register
		pc           int64
		finish       bool  // frame was called from Go and was linked to prev after a yield
		protected    bool  // finish frame was called by xpcall and should catch errors
		handler      any   // xpcall message handler for a protected frame
		closeErr     error // pending error for the rest of the __close calls when one yielded
		unwinding    bool  // a __close yielded while the frame was unwound by an error
		released     bool  // frame is in the free list, only tracked with luafdebug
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
		framePool  []*frame
		vmargs     []any
		Stack      []any

		callDepth int64
		callStack []callInfo
		top       int64
		stackLock sync.Mutex
		gcOff     bool

		yieldable   bool
		yielding    bool
		yieldVals   []any
		startFn     any
		deadErr     error
		nny         int
		resumeDepth int
		handlers    []any // message handlers of active xpcalls, innermost last
		inHandler   int   // number of running message handlers

		status threadstate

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
	threadStateNormal    threadstate = "normal"
	threadStateDead      threadstate = "dead"
)

// errYield is returned by coroutine.yield to unwind to resume. It carries no state
// so a single value is shared instead of allocating one per yield.
var errYield = &Interrupt{kind: InterruptYield}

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

// forPrep prepares the numeric for loop with its initial value, limit and step at
// base, following Lua: when the initial value and step are integers the loop is an
// integer loop and base+1 is replaced by the number of iterations left, computed
// up front so the loop never overflows. Otherwise all three are floats. It returns
// whether the loop runs at all; when it does base holds the first value.
func (vm *VM) forPrep(base int64) (bool, error) {
	nums := make([]any, 3)
	for i := range nums {
		val := vm.Stack[base+int64(i)]
		if isString(val) {
			val = toNumber(val, 10)
		}
		if !isNumber(val) {
			return false, fmt.Errorf(forNumMsgs[i], nameOfType(vm.Stack[base+int64(i)]))
		}
		nums[i] = val
	}

	init, initIsInt := vm.Stack[base].(int64)
	step, stepIsInt := vm.Stack[base+2].(int64)
	if initIsInt && stepIsInt {
		if step == 0 {
			return false, errors.New("'for' step is zero")
		}
		limit, runs := forLimit(init, nums[1], step)
		if !runs {
			return false, nil
		}
		var count uint64
		if step > 0 {
			count = (uint64(limit) - uint64(init)) / uint64(step)
		} else {
			// -(step+1)+1 avoids overflowing when step is math.mininteger
			count = (uint64(init) - uint64(limit)) / (uint64(-(step + 1)) + 1)
		}
		vm.Stack[base+1] = int64(count)
		return true, nil
	}

	finit, flimit, fstep := toFloat(nums[0]), toFloat(nums[1]), toFloat(nums[2])
	if fstep == 0 {
		return false, errors.New("'for' step is zero")
	} else if (fstep > 0 && flimit < finit) || (fstep < 0 && finit < flimit) {
		return false, nil
	}
	vm.Stack[base], vm.Stack[base+1], vm.Stack[base+2] = finit, flimit, fstep
	return true, nil
}

// forLimit converts the limit of an integer loop to an integer, flooring or
// ceiling a float limit in the direction of the loop and clipping it to the
// integer range. It returns false when the loop does not run.
func forLimit(init int64, limit any, step int64) (int64, bool) {
	ilimit, isInt := limit.(int64)
	if !isInt {
		flimit := toFloat(limit)
		if step > 0 {
			flimit = math.Floor(flimit)
		} else {
			flimit = math.Ceil(flimit)
		}
		switch {
		case flimit >= -math.MinInt64: // too large, also +inf
			if step < 0 {
				return 0, false
			}
			ilimit = math.MaxInt64
		case flimit < math.MinInt64 || math.IsNaN(flimit): // too small, also -inf
			if step > 0 {
				return 0, false
			}
			ilimit = math.MinInt64
		default:
			ilimit = int64(flimit)
		}
	}
	if step > 0 {
		return ilimit, init <= ilimit
	}
	return ilimit, init >= ilimit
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
	vm := buildVM(ctx, createDefaultEnv(true), cfg, argsArr)
	if err := vm.Run("<builtin>", builtinLib); err != nil {
		return nil, err
	} else if err := vm.SetGlobal("_G", vm.env); err != nil {
		return nil, err
	} else if err := vm.SetGlobal("arg", NewTable(argsArr, argsMap)); err != nil {
		return nil, err
	}
	return vm, nil
}

func buildVM(ctx context.Context, env *Table, cfg conf.Config, args []any) *VM {
	ctx, cancel := context.WithCancel(ctx)
	return &VM{
		ctx:       ctx,
		cancel:    cancel,
		callDepth: -1,
		callStack: make([]callInfo, conf.INITIALCALLSTACKSIZE),
		Stack:     make([]any, cfg.InitialStackSize),
		env:       env,
		status:    threadStateRunning,
		vmargs:    args,
		Config:    cfg,
	}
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

func (info *callInfo) String() string {
	return fmt.Sprintf("%v:%v:%v %v", info.filename, info.Line, info.Column, info.name)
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
	return &VM{
		ctx:       vm.ctx,
		cancel:    vm.cancel,
		callDepth: -1,
		callStack: make([]callInfo, 0, conf.INITIALCOROUTINECALLSTACKSIZE),
		Stack:     make([]any, conf.COROUTINEINITIALSTACKSIZE),
		env:       vm.env,
		vmargs:    vm.vmargs,
		Config:    vm.Config,
		yieldable: true,
		startFn:   fn,
		status:    threadStateSuspended,
	}, nil
}

// Eval will take in the parsed fnproto returned from parse and evaluate it.
func (vm *VM) Eval(fn *parse.FnProto) ([]any, error) {
	// push the fn because the vm always expects that the fn value is at framePointer-1
	ifn, err := vm.push(&Closure{val: fn})
	if err != nil {
		return nil, err
	}
	f := vm.newEnvFrame(fn, ifn+1, vm.vmargs)
	if err := vm.setTop(f.top); err != nil {
		vm.truncate(ifn)
		return nil, err
	}
	return vm.eval(f, true)
}

func (vm *VM) pushCallstack(name, filename string, li parse.LineInfo) error {
	limit := int64(conf.MAXCALLDEPTH)
	if vm.inHandler > 0 {
		// like Lua, error handlers get 10% extra room so they can handle a stack overflow
		limit = limit / 10 * 11
	}
	if vm.callDepth+1 >= limit {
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
		top:          fp + fn.MaxStackSize,
		pc:           pc,
		xargs:        xargs,
		upvals:       upvals,
	}
}

// resume continues a suspended coroutine and returns either the values it yielded
// or the values it returned. A non nil error means the coroutine failed and is dead.
func (vm *VM) resume(caller *VM, params []any) ([]any, error) {
	switch {
	case vm.status == threadStateDead:
		return nil, errors.New("cannot resume dead coroutine")
	case vm.status != threadStateSuspended:
		return nil, errors.New("cannot resume non-suspended coroutine")
	case caller.resumeDepth >= conf.MAXRESUMEDEPTH:
		return nil, errors.New("C stack overflow") //nolint:staticcheck // lua error message
	}

	vm.resumeDepth = caller.resumeDepth + 1
	callerStatus := caller.status
	caller.status = threadStateNormal
	vm.status = threadStateRunning
	defer func() { caller.status = callerStatus }()

	var res []any
	var err error
	if fn := vm.startFn; fn != nil {
		vm.startFn = nil
		res, err = vm.call(fn, params)
	} else {
		f := vm.yieldFrame
		vm.yieldFrame = nil
		vm.yielding = false
		vm.yieldVals = nil
		vm.handlers = protectedHandlers(f)
		f, res, err = vm.finishOp(f, params)
		if err != nil && f != nil && !vm.yielding {
			// an error finishing the instruction is raised in f like any other
			f, res, err = vm.unwind(f, vm.handleError(newRuntimeErr(vm, f.lineInfo(), err)))
		}
		if err == nil && f != nil {
			f.pc++
			res, err = vm.eval(f, false)
		}
	}

	switch {
	case vm.yielding:
		vm.status = threadStateSuspended
		return vm.yieldVals, nil
	case err != nil:
		vm.status = threadStateDead
		vm.deadErr = err
		return nil, err
	default:
		vm.status = threadStateDead
		return res, nil
	}
}

// closeSuspended kills a suspended coroutine, calling its pending __close
// metamethods from the innermost outwards. An error raised by one is passed to the
// next and the last one is returned.
func (vm *VM) closeSuspended() error {
	vm.status = threadStateRunning
	vm.nny++
	defer func() {
		vm.nny--
		vm.status = threadStateDead
	}()

	// clear the state of the last yield first, closing the values runs code that
	// must not see it as a new yield.
	frames := vm.yieldFrame
	vm.startFn, vm.yieldFrame, vm.yielding, vm.yieldVals = nil, nil, false, nil
	var err error
	for f := frames; f != nil; f = f.prev {
		err = vm.closeTBC(f, 0, err)
		vm.closeUpvalues(f)
	}
	return err
}

func (vm *VM) eval(f *frame, pushFrame bool) ([]any, error) {
	if pushFrame {
		if err := vm.pushCallstack(f.fn.Name, f.fn.Filename, f.fn.LineInfo); err != nil {
			vm.truncate(f.framePointer - 1)
			return nil, err
		}
	}

	// checking for cancellation every instruction is measurable, every 1024 still
	// stops a runaway loop promptly.
	var steps uint
	for {
		if steps&1023 == 0 {
			if err := vm.ctx.Err(); err != nil { // cancelled context
				return nil, errors.New("vm interrupted")
			}
		}
		steps++

		var err error
		if int64(len(f.fn.ByteCodes)) <= f.pc {
			return nil, nil
		}

		instruction := f.fn.ByteCodes[f.pc]
		startFrame := f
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
			if op == bytecode.UNM || op == bytecode.BNOT {
				cVal = bVal // unary metamethods receive the operand twice, like Lua
			}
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
			if ival, isInt := bVal.(int64); isInt && bytecode.GetK(instruction) {
				err = vm.setStack(f.framePointer+bytecode.GetA(instruction), intArith(mmethod, cVal, ival))
			} else if isInt {
				err = vm.setStack(f.framePointer+bytecode.GetA(instruction), intArith(mmethod, ival, cVal))
			} else {
				var val any
				lval, rval := bVal, any(cVal)
				if bytecode.GetK(instruction) {
					lval, rval = rval, lval
				}
				if val, err = arith(vm, mmethod, lval, rval); err != nil {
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
			if bytecode.GetK(instruction) {
				bVal, cVal = cVal, bVal
			}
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
			first := f.framePointer + bytecode.GetB(instruction)
			if err = vm.setTop(f.framePointer + bytecode.GetC(instruction) + 1); err != nil {
				goto VM_ERROR
			} else if err = vm.concat(first); err != nil {
				goto VM_ERROR
			}
			err = vm.setStack(f.framePointer+bytecode.GetA(instruction), vm.Stack[first])
		case bytecode.TBC:
			reg := bytecode.GetA(instruction)
			if val := vm.get(f, reg, false); val != nil && val != false && findMetavalue(parse.MetaClose, val) == nil {
				name, ok := f.fn.LocalNameAt(uint8(reg), int(f.pc))
				if !ok {
					name = "?"
				}
				err = fmt.Errorf("variable '%s' got a non-closable value", name)
				goto VM_ERROR
			}
			f.tbcValues = append(f.tbcValues, f.framePointer+reg)
		case bytecode.JMP:
			f.pc += bytecode.GetJump(instruction)
		case bytecode.CLOSE:
			err = vm.closeTBC(f, f.framePointer+bytecode.GetA(instruction), f.closeErr)
			if vm.yielding { // CLOSE runs again once the __close returns
				goto VM_ERROR
			}
			f.closeErr = nil
			if err != nil {
				goto VM_ERROR
			}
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
					res, err = vm.call(method, []any{tbl, tbl})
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
			if val, err = vm.index(tbl, vm.get(f, keyIdx, keyK)); err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val); err != nil {
				goto VM_ERROR
			}
		case bytecode.GETI:
			tblReg := bytecode.GetB(instruction)
			tbl := vm.get(f, tblReg, false)
			var val any
			if val, err = vm.index(tbl, bytecode.GetC(instruction)); err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction), val); err != nil {
				goto VM_ERROR
			}
		case bytecode.GETFIELD:
			tblReg := bytecode.GetB(instruction)
			tbl := vm.get(f, tblReg, false)
			var val any
			if val, err = vm.index(tbl, f.fn.GetConst(bytecode.GetC(instruction))); err != nil {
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
			tbl.ensureArray(int(index + nvals))
			for i := range nvals {
				tbl.val[i+index] = vm.get(f, start+i, false)
			}
			tbl.trimArray()
			vm.truncate(f.framePointer + itbl + 1)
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
			if val, err = vm.index(tbl, vm.get(f, keyIdx, keyK)); err != nil {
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
			if err = vm.setStack(f.framePointer+bytecode.GetA(instruction)+1, tbl); err != nil {
				goto VM_ERROR
			} else if fn, err = vm.index(tbl, f.fn.GetConst(bytecode.GetC(instruction))); err != nil {
				err = vm.annotate(f, tblReg, err)
				goto VM_ERROR
			} else if err = vm.setStack(f.framePointer+bytecode.GetA(instruction), fn); err != nil {
				goto VM_ERROR
			}
		case bytecode.CALL, bytecode.TAILCALL:
			callerFrame := f
			fnReg := bytecode.GetA(instruction)
			ifn := f.framePointer + fnReg
			nargs := bytecode.GetB(instruction) - 1
			nret := bytecode.GetC(instruction) - 1
			fnVal := vm.get(f, fnReg, false)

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
					if nargs < 0 { // arguments run up to top, count them before shifting
						nargs = vm.top - ifn - 1
					}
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
				if err = vm.setTop(ifn + 1 + nargs); err != nil {
					goto VM_ERROR
				}
			}

			switch tfn := fnVal.(type) {
			case *Closure:
				var tailCaller *frame
				if bytecode.GetOp(instruction) == bytecode.TAILCALL {
					vm.popCallstack()
					vm.closeUpvalues(f)
					n := vm.top - ifn
					copy(vm.Stack[f.framePointer-1:], vm.Stack[ifn:vm.top])
					vm.truncate(f.framePointer - 1 + n)
					ifn = f.framePointer - 1
					tailCaller = f
					f = f.prev
				}
				var newFrame *frame
				if newFrame, err = vm.closureFrame(f, tfn, ifn); err != nil {
					goto VM_ERROR
				}
				if tailCaller != nil {
					newFrame.finish, newFrame.protected, newFrame.handler = tailCaller.finish, tailCaller.protected, tailCaller.handler
					vm.releaseFrame(tailCaller)
				}
				f = newFrame
				f.pc = -1 // because at the end of this instruction it will be incremented
				if err = vm.pushCallstack(tfn.val.Name, tfn.val.Filename, li); err != nil {
					goto VM_ERROR
				}
			case *GoFunc:
				if err = vm.pushCallstack(tfn.name, coreCallstackFilename, li); err != nil {
					goto VM_ERROR
				}
				if !tfn.yieldable {
					vm.nny++
				}
				var retVals []any
				retVals, err = tfn.val(vm, vm.argsFromStack(ifn+1, nargs))
				if !tfn.yieldable {
					vm.nny--
				}
				if vm.yielding {
					if vm.yieldFrame == nil {
						vm.yieldFrame = f
						return nil, err
					}
					goto VM_ERROR
				} else if err != nil {
					if inrp, ok := errors.AsType[*Interrupt](err); ok && inrp.kind == InterruptExit {
						if inrp.flag {
							vm.cleanShutdown(f)
						}
						os.Exit(inrp.code)
					}
					vm.popCallstack()
					goto VM_ERROR
				}
				vm.popCallstack()
				vm.truncate(ifn)
				retVals = adjustResults(retVals, nret)
				if _, err = vm.push(retVals...); err != nil {
					goto VM_ERROR
				}
				if bytecode.GetOp(instruction) == bytecode.TAILCALL {
					if f, retVals, err = vm.ret(f, ifn, int64(len(retVals))); err != nil {
						goto VM_ERROR
					} else if f == nil {
						return retVals, nil
					}
				}
			}
		case bytecode.RETURN:
			addr := f.framePointer + bytecode.GetA(instruction)
			nret := (bytecode.GetB(instruction) - 1)
			if nret == -1 {
				nret = vm.top - (f.framePointer + bytecode.GetA(instruction))
			}
			var retVals []any
			if f, retVals, err = vm.ret(f, addr, nret); err != nil {
				goto VM_ERROR
			} else if f == nil {
				return retVals, nil
			}
		case bytecode.RETURN0:
			if f.prev == nil || f.finish || len(f.tbcValues) > 0 {
				var retVals []any
				if f, retVals, err = vm.ret(f, 0, 0); err != nil {
					goto VM_ERROR
				} else if f == nil {
					return retVals, nil
				}
				break
			}
			vm.cleanup(f, f.framePointer-1)
			callee := f
			f = f.prev
			vm.releaseFrame(callee)
			vm.settle(f, f.fn.ByteCodes[f.pc])
		case bytecode.RETURN1:
			addr := f.framePointer + bytecode.GetA(instruction)
			if f.prev == nil || f.finish || len(f.tbcValues) > 0 {
				var retVals []any
				if f, retVals, err = vm.ret(f, addr, 1); err != nil {
					goto VM_ERROR
				} else if f == nil {
					return retVals, nil
				}
				break
			}
			returnVal := vm.Stack[addr]
			vm.cleanup(f, f.framePointer-1)
			callee := f
			f = f.prev
			vm.releaseFrame(callee)
			if _, err = vm.push(returnVal); err != nil {
				goto VM_ERROR
			}
			vm.settle(f, f.fn.ByteCodes[f.pc])
		case bytecode.VARARG:
			if err = vm.setTop(f.framePointer + bytecode.GetA(instruction)); err != nil {
				goto VM_ERROR
			}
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
			base := f.framePointer + bytecode.GetA(instruction)
			var runs bool
			if runs, err = vm.forPrep(base); err != nil {
				goto VM_ERROR
			} else if !runs {
				f.pc += bytecode.GetBx(instruction) + 1 // skip the loop including FORLOOP
			}
		case bytecode.FORLOOP:
			base := f.framePointer + bytecode.GetA(instruction)
			if idx, isInt := vm.Stack[base].(int64); isInt {
				// integer loop, base+1 holds the remaining iterations
				if count := uint64(vm.Stack[base+1].(int64)); count > 0 {
					vm.Stack[base+1] = int64(count - 1)
					vm.Stack[base] = idx + vm.Stack[base+2].(int64)
					f.pc -= bytecode.GetBx(instruction)
				}
			} else {
				step := vm.Stack[base+2].(float64)
				limit := vm.Stack[base+1].(float64)
				if idx := vm.Stack[base].(float64) + step; (step > 0 && idx <= limit) || (step < 0 && limit <= idx) {
					vm.Stack[base] = idx
					f.pc -= bytecode.GetBx(instruction)
				}
			}
		case bytecode.TFORCALL:
			idx := bytecode.GetA(instruction)
			fn := vm.get(f, idx, false)
			var values []any
			if values, err = vm.call(fn, vm.argsFromStack(f.framePointer+idx+1, 2)); err != nil {
				goto VM_ERROR
			}
			err = vm.setForValues(f, instruction, values)
		case bytecode.TFORLOOP:
			idx := bytecode.GetA(instruction)
			control := vm.get(f, idx+1, false)
			if control != nil {
				f.pc -= bytecode.GetBx(instruction)
			}
		// case bytecode.MMBIN:
		// case bytecode.MMBINI:
		// case bytecode.MMBINK:
		default:
			panic(fmt.Sprintf("unhandled opcode %s. this should never happen", bytecode.ToString(instruction)))
		}
		if err == nil && f == startFrame && vm.top != f.top {
			vm.settle(f, instruction)
		}
	VM_ERROR:
		// centralized eval error handling for frame cleanup and everything
		if err != nil {
			if vm.yielding {
				vm.linkYieldedFrames(f)
				return nil, err
			}
			// format error before cleanup to capture callstack
			err = newRuntimeErr(vm, li, err)
			// errors in the go call trampoline get their position from the caller first
			if f.fn.Filename != coreCallstackFilename {
				err = vm.handleError(err)
			}
			var retVals []any
			if f, retVals, err = vm.unwind(f, err); err != nil {
				return nil, err
			} else if f == nil {
				return retVals, nil
			}
		}

		// next instruction
		f.pc++
	}
}

func (vm *VM) argsFromStack(offset, nargs int64) []any {
	if nargs < 0 {
		nargs = vm.top - offset
	}
	args := make([]any, nargs)
	copy(args, vm.Stack[offset:offset+nargs])
	return args
}

func (vm *VM) get(f *frame, id int64, isConst bool) any {
	if isConst {
		return f.fn.GetConst(id)
	}

	gID := f.framePointer + id
	if checkStack && gID >= vm.top {
		li := f.lineInfo()
		panic(fmt.Sprintf("read of register %d at stack index %d above top %d in %s %s:%d:%d",
			id, gID, vm.top, f.fn.Name, f.fn.Filename, li.Line, li.Column))
	}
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
	// grow geometrically so a deep recursion does not copy the stack on every push
	growthAmount := max((index-(sliceLen-1))*2, sliceLen)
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

// setTop moves top to newTop, growing the stack when raising it and clearing the
// released slots when lowering it.
func (vm *VM) setTop(newTop int64) error {
	if newTop <= vm.top {
		vm.truncate(newTop)
		return nil
	} else if err := vm.ensureStackSize(newTop); err != nil {
		return err
	}
	vm.top = newTop
	return nil
}

// truncate lowers top to newTop and clears the released slots, keeping every slot
// at or above top nil so the stack never holds stale values. It never raises top.
func (vm *VM) truncate(newTop int64) {
	if newTop < vm.top {
		clear(vm.Stack[newTop:vm.top])
		vm.top = newTop
	}
}

// settle runs once instruction has completed in f. It trims the results of a CALL
// to the count it asked for and resets top to the end of f's registers, so calls
// made by the next instruction start above every live register. Top is left alone
// after a CALL or VARARG with a variable result count, as the next instruction
// reads those values up to top. The stack never shrinks and already grew to f.top
// when f started, so raising top needs no growth.
func (vm *VM) settle(f *frame, instruction uint32) {
	switch bytecode.GetOp(instruction) {
	case bytecode.CALL:
		if bytecode.GetC(instruction) == 0 {
			return
		}
		vm.truncate(f.framePointer + bytecode.GetA(instruction) + bytecode.GetC(instruction) - 1)
	case bytecode.VARARG:
		if bytecode.GetB(instruction) == 0 {
			return
		}
	}
	if checkStack && f.top > int64(len(vm.Stack)) {
		panic(fmt.Sprintf("frame top %d is past the stack length %d", f.top, len(vm.Stack)))
	}
	vm.truncate(f.top)
	vm.top = f.top
}

// assertCleanAbove panics when a slot from top up to end holds a value, meaning
// something wrote above top without raising it. It only runs with luafdebug.
func (vm *VM) assertCleanAbove(end int64) {
	if !checkStack {
		return
	}
	for i := vm.top; i < min(end, int64(len(vm.Stack))); i++ {
		if vm.Stack[i] != nil {
			panic(fmt.Sprintf("stack index %d above top %d holds %v", i, vm.top, vm.Stack[i]))
		}
	}
}

func (vm *VM) index(source, key any) (any, error) {
	table := source
	for range conf.MAXTAGLOOP {
		tbl, isTable := table.(*Table)
		if isTable {
			res, err := tbl.Get(key)
			if err != nil {
				return nil, err
			} else if res != nil {
				return res, nil
			}
		}
		var handler any
		if metatable := getMetatable(table); metatable != nil {
			handler = metatable.rawGetStr(string(parse.MetaIndex))
		}
		if handler == nil {
			if isTable {
				return nil, nil
			}
			return nil, fmt.Errorf("attempt to index a %v value", nameOfType(table))
		}
		switch metaVal := handler.(type) {
		case *GoFunc, *Closure:
			if res, err := vm.call(metaVal, []any{source, key}); err != nil {
				return nil, err
			} else if len(res) > 0 {
				return res[0], nil
			}
			return nil, nil
		default:
			table = metaVal
		}
	}
	return nil, errors.New("'__index' chain too long; possible loop")
}

func (vm *VM) newIndex(table, key, value any) error {
	for range conf.MAXTAGLOOP {
		tbl, isTbl := table.(*Table)
		if isTbl {
			res, err := tbl.Get(key)
			if err != nil {
				return err
			} else if res != nil {
				return tbl.Set(key, value)
			}
		}
		var handler any
		if metatable := getMetatable(table); metatable != nil {
			handler = metatable.rawGetStr(string(parse.MetaNewIndex))
		}
		if handler == nil {
			if isTbl {
				return tbl.Set(key, value)
			}
			return fmt.Errorf("attempt to index a %v value", nameOfType(table))
		}
		switch metaVal := handler.(type) {
		case *GoFunc, *Closure:
			_, err := vm.call(metaVal, []any{table, key, value})
			return err
		default:
			table = metaVal
		}
	}
	return errors.New("'__newindex' chain too long; possible loop")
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
		ifn, err := vm.push(tfn)
		if err != nil {
			return nil, err
		} else if _, err := vm.push(params...); err != nil {
			return nil, err
		}
		return vm.closureFrame(nil, tfn, ifn)
	default:
		ifn, err := vm.push(goCallTrampoline, tfn)
		if err != nil {
			return nil, err
		} else if _, err := vm.push(params...); err != nil {
			return nil, err
		}
		f := vm.allocFrame()
		f.fn = goCallTrampoline
		f.framePointer = ifn + 1
		f.top = ifn + 1 + goCallTrampoline.MaxStackSize
		return f, nil
	}
}

// goCallTrampoline is the function used to run a call of a non lua value made from
// Go as a frame of eval. It is never modified so all calls share it.
var goCallTrampoline = &parse.FnProto{
	Filename:     coreCallstackFilename,
	MaxStackSize: 1,
	ByteCodes: []uint32{
		bytecode.IABC(bytecode.CALL, 0, 0, 0, false),
		bytecode.IAB(bytecode.RETURN, 0, 0),
	},
}

func (vm *VM) call(fn any, params []any) ([]any, error) {
	top := vm.top
	frame, err := vm.callFrame(fn, params)
	if err != nil {
		vm.truncate(top)
		return nil, err
	}
	res, err := vm.eval(frame, true)
	if checkStack && !vm.yielding && vm.top != top {
		panic(fmt.Sprintf("call left top at %d instead of %d", vm.top, top))
	}
	return res, err
}

// closureFrame creates the frame for calling cls, whose arguments are on the stack
// from ifn+1 up to top. Extra arguments become varargs and missing ones are nil.
func (vm *VM) closureFrame(prev *frame, cls *Closure, ifn int64) (*frame, error) {
	var xargs []any
	arity := cls.val.Arity
	framePointer := ifn + 1
	if framePointer+arity < vm.top {
		xargs = make([]any, vm.top-framePointer-arity)
		copy(xargs, vm.Stack[framePointer+arity:vm.top])
		vm.truncate(framePointer + arity)
	}
	if cls.val.HasNamedVararg {
		if err := vm.setStack(framePointer+arity, NewTable(xargs, nil)); err != nil {
			return nil, err
		}
	}
	top := framePointer + cls.val.MaxStackSize
	if err := vm.setTop(top); err != nil {
		return nil, err
	}
	f := vm.allocFrame()
	f.prev = prev
	f.fn = cls.val
	f.framePointer = framePointer
	f.top = top
	f.xargs = xargs
	f.upvals = cls.upvalues
	return f, nil
}

func (vm *VM) allocFrame() *frame {
	n := len(vm.framePool)
	if n == 0 {
		return &frame{}
	}
	f := vm.framePool[n-1]
	vm.framePool = vm.framePool[:n-1]
	f.released, f.pc = false, 0
	return f
}

// releaseFrame resets f and adds it to the free list. f must not be used after.
func (vm *VM) releaseFrame(f *frame) {
	if checkStack && f.released {
		panic("frame released twice")
	}
	clear(f.openBrokers)
	*f = frame{
		openBrokers: f.openBrokers[:0],
		tbcValues:   f.tbcValues[:0],
		released:    checkStack,
		pc:          -2,
	}
	vm.framePool = append(vm.framePool, f)
}

// ret returns nret values at addr from frame f. It returns the frame to continue
// executing or, when there is none, the values that eval should return.
func (vm *VM) ret(f *frame, addr, nret int64) (*frame, []any, error) {
	if len(f.tbcValues) > 0 {
		vm.top = max(vm.top, addr+nret) // keep return values below calls to __close
		err := vm.closeTBC(f, 0, f.closeErr)
		if vm.yielding { // the return runs again once the __close returns
			return f, nil, err
		}
		f.closeErr = nil
		if err != nil {
			return f, nil, err
		}
	}
	// copied out before cleanup so upvalues close over the frame's values, not over
	// return values moved into its registers.
	retVals := make([]any, nret)
	copy(retVals, vm.Stack[addr:addr+nret])
	vm.cleanup(f, f.framePointer-1)
	prev, finish, protected := f.prev, f.finish, f.protected
	vm.releaseFrame(f)
	switch {
	case prev == nil:
		return nil, retVals, nil
	case finish:
		if protected {
			vm.handlers = vm.handlers[:len(vm.handlers)-1]
			retVals = append([]any{true}, retVals...)
		}
		return vm.finishOp(prev, retVals)
	default:
		if _, err := vm.push(retVals...); err != nil {
			return prev, nil, err
		}
		vm.settle(prev, prev.fn.ByteCodes[prev.pc])
		return prev, nil, nil
	}
}

// finishOp completes the instruction at f.pc with the results of a call that
// yielded before it could return them. The pc is left on the instruction so that
// the caller advances it.
func (vm *VM) finishOp(f *frame, vals []any) (*frame, []any, error) {
	if f.unwinding { // a __close yielded during an error, raise it again to keep unwinding
		err := f.closeErr
		f.unwinding, f.closeErr = false, nil
		return f, nil, err
	}
	instruction := f.fn.ByteCodes[f.pc]
	dst := f.framePointer + bytecode.GetA(instruction)
	var first any
	if len(vals) > 0 {
		first = vals[0]
	}
	var err error
	switch op := bytecode.GetOp(instruction); op {
	case bytecode.RETURN, bytecode.RETURN0, bytecode.RETURN1, bytecode.CLOSE:
		f.pc-- // a __close yielded, run the instruction again to close the rest
		return f, nil, nil
	case bytecode.CALL, bytecode.TAILCALL:
		vm.popCallstack()
		if err := vm.setTop(dst); err != nil {
			return f, nil, err
		}
		if op == bytecode.TAILCALL {
			if _, err := vm.push(vals...); err != nil {
				return f, nil, err
			}
			return vm.ret(f, dst, int64(len(vals)))
		}
		_, err = vm.push(adjustResults(vals, bytecode.GetC(instruction)-1)...)
	case bytecode.EQ, bytecode.EQI, bytecode.EQK, bytecode.LT, bytecode.LE,
		bytecode.LTI, bytecode.LEI, bytecode.GTI, bytecode.GEI:
		if toBool(first) != (bytecode.GetA(instruction) != 0) {
			f.pc++
		}
	case bytecode.CONCAT:
		start := f.framePointer + bytecode.GetB(instruction)
		top := vm.top // restored to its value when __concat was called
		if top-2 < start || top > f.framePointer+bytecode.GetC(instruction)+1 {
			return f, nil, fmt.Errorf("invalid concat state after yield: top %d outside operands", top)
		}
		vm.Stack[top-2] = first
		vm.truncate(top - 1)
		if err := vm.concat(start); err != nil {
			if vm.yielding {
				vm.linkYieldedFrames(f)
			}
			return f, nil, err
		}
		err = vm.setStack(dst, vm.Stack[start])
	case bytecode.TFORCALL:
		err = vm.setForValues(f, instruction, vals)
	case bytecode.SETTABLE, bytecode.SETI, bytecode.SETFIELD, bytecode.SETTABUP:
	case bytecode.GETTABLE, bytecode.GETI, bytecode.GETFIELD, bytecode.GETTABUP, bytecode.SELF, bytecode.LEN:
		err = vm.setStack(dst, first)
	default:
		if _, isArith := bytecodeToMetaMethod[op]; !isArith {
			return f, nil, fmt.Errorf("cannot resume yield inside %s", op.ToString())
		}
		err = vm.setStack(dst, first)
	}
	if err != nil {
		return f, nil, err
	}
	vm.settle(f, instruction)
	return f, nil, nil
}

// linkYieldedFrames attaches the frames of a call that yielded inside a metamethod,
// iterator or xpcall to the frame f that made the call, so that resuming continues
// them and finishOp completes the instruction in f.
// It does nothing when finishOp already linked the frames to f.
func (vm *VM) linkYieldedFrames(f *frame) {
	bottom := vm.yieldFrame
	for ; bottom.prev != nil; bottom = bottom.prev {
		if bottom == f {
			return
		}
	}
	if bottom != f {
		bottom.prev, bottom.finish = f, true
	}
}

// concat joins the values from the stack index first up to vm.top from right to
// left, leaving the result at first. Like PUC Lua, vm.top always marks the end of
// the values left to join, so it is the progress of a concat interrupted by a yield
// in __concat and finishOp can continue it.
func (vm *VM) concat(first int64) error {
	for vm.top-first > 1 {
		top := vm.top
		lhs, rhs := vm.Stack[top-2], vm.Stack[top-1]
		if isConcatable(lhs) && isConcatable(rhs) {
			n := int64(2)
			for top-n-1 >= first && isConcatable(vm.Stack[top-n-1]) {
				n++
			}
			var sb strings.Builder
			for _, val := range vm.Stack[top-n : top] {
				sb.WriteString(ToString(val))
			}
			vm.Stack[top-n] = sb.String()
			vm.truncate(top - n + 1)
			continue
		}
		didDelegate, res, err := vm.delegateMetamethodBinop(parse.MetaConcat, lhs, rhs)
		if err != nil {
			return err
		} else if !didDelegate {
			bad := lhs
			if isConcatable(lhs) {
				bad = rhs
			}
			return fmt.Errorf("attempt to concatenate a %v value", nameOfType(bad))
		}
		var val any
		if len(res) > 0 {
			val = res[0]
		}
		vm.Stack[top-2] = val
		vm.truncate(top - 1)
	}
	return nil
}

func isConcatable(val any) bool { return isString(val) || isNumber(val) }

// yieldedCallFrame returns the first frame of the most recent call that yielded.
func (vm *VM) yieldedCallFrame() *frame {
	bottom := vm.yieldFrame
	for bottom.prev != nil {
		bottom = bottom.prev
	}
	return bottom
}

// unwind cleans up frames after an error until it finds a frame called by xpcall
// that was linked after a yield. That xpcall then returns false and the error.
func (vm *VM) unwind(f *frame, err error) (*frame, []any, error) {
	for f != nil {
		err = vm.closeTBC(f, 0, err)
		if vm.yielding { // unwinding continues from f once the __close returns
			f.unwinding = true
			vm.linkYieldedFrames(f)
			return nil, nil, err
		}
		vm.cleanup(f, f.framePointer-1)
		prev, catches, handler := f.prev, f.protected && f.finish, f.handler
		vm.releaseFrame(f)
		if !catches {
			f = prev
			continue
		}
		vm.handlers = vm.handlers[:len(vm.handlers)-1]
		if !isHandled(err) {
			err = vm.applyHandler(handler, err)
		}
		return vm.finishOp(prev, []any{false, getErrVal(err)})
	}
	return nil, nil, err
}

// lineInfo returns the position of the instruction the frame is at.
func (f *frame) lineInfo() parse.LineInfo {
	if f.pc >= 0 && f.pc < int64(len(f.fn.LineTrace)) {
		return f.fn.LineTrace[f.pc]
	}
	return parse.LineInfo{}
}

// protectedHandlers returns the message handlers of the xpcalls that yielded with
// the frames from f, outermost first, to restore them when the coroutine resumes.
func protectedHandlers(f *frame) []any {
	var handlers []any
	for ; f != nil; f = f.prev {
		if f.protected && f.finish {
			handlers = append([]any{f.handler}, handlers...)
		}
	}
	return handlers
}

func (vm *VM) setForValues(f *frame, instruction uint32, values []any) error {
	idx := bytecode.GetA(instruction)
	var ctrl any
	if len(values) > 0 {
		ctrl = values[0]
	}
	if err := vm.setStack(f.framePointer+idx+2, ctrl); err != nil {
		return err
	}
	for i := range bytecode.GetsBx(instruction) {
		var val any
		if i < int64(len(values)) {
			val = values[i]
		}
		// loop variables follow the iterator, state, control and closing value
		if err := vm.setStack(f.framePointer+idx+i+4, val); err != nil {
			return err
		}
	}
	return nil
}

func adjustResults(vals []any, nret int64) []any {
	if nret < 0 {
		return vals
	} else if int64(len(vals)) > nret {
		return vals[:nret]
	}
	return ensureLenNil(vals, int(nret))
}

func (vm *VM) toString(val any) (string, error) {
	switch tin := val.(type) {
	case *Table:
		if mt := getMetatable(val); mt != nil {
			if mt.rawGetStr(string(parse.MetaToString)) != nil {
				res, err := vm.call(mt.rawGetStr(string(parse.MetaToString)), []any{val})
				if err != nil {
					return "", err
				} else if len(res) == 0 || !isString(res[0]) {
					return "", errors.New("'__tostring' must return a string")
				}
				return res[0].(string), nil
			} else if name := mt.rawGetStr(string(parse.MetaName)); name != nil {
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
		vm.nny++ // exiting, __close cannot yield
		_ = vm.closeTBC(f, 0, nil)
		vm.nny--
		vm.cleanup(f, f.framePointer-1)
		f = f.prev
	}
	vm.truncate(0)
	_ = vm.Close()
}

// Close shuts down the vm cleanly and ensures all open files are closed.
func (vm *VM) Close() error {
	if lineReader != nil {
		_ = lineReader.Close()
		lineReader = nil
	}
	// like Lua the standard streams stay open, pending buffered output is written
	if err := defaultOutput.Flush(); err != nil {
		return err
	}
	return Stdout.Flush()
}

func (vm *VM) closeUpvalues(f *frame) {
	for _, broker := range f.openBrokers {
		broker.Close()
	}
}

// closeTBC calls __close on the to-be-closed values of f stored at or above the
// stack index from, latest first. Each receives err as its error argument and an
// error raised by one replaces err for the rest. The resulting error is returned.
func (vm *VM) closeTBC(f *frame, from int64, err error) error {
	for n := len(f.tbcValues); n > 0 && f.tbcValues[n-1] >= from; n = len(f.tbcValues) {
		idx := f.tbcValues[n-1]
		f.tbcValues = f.tbcValues[:n-1]
		val := vm.Stack[idx]
		if val == nil || val == false {
			continue
		}
		method := findMetavalue(parse.MetaClose, val)
		if method == nil { // __close was removed after the variable was declared
			err = vm.handleError(errors.New("attempt to call a nil value (metamethod 'close')"))
			continue
		}
		var errVal any
		if err != nil {
			errVal = getErrVal(err)
		}
		vm.top = max(vm.top, idx+1) // keep the call from overwriting live values
		_, closeErr := vm.call(method, []any{val, errVal})
		if vm.yielding {
			// the value was already removed, the rest is closed with the pending
			// error once the coroutine resumes and the instruction runs again.
			f.closeErr = err
			return closeErr
		} else if closeErr != nil {
			err = closeErr
		}
	}
	return err
}

func (vm *VM) cleanup(f *frame, newTop int64) {
	vm.popCallstack()
	vm.closeUpvalues(f)
	vm.assertCleanAbove(f.top)
	vm.truncate(newTop)
}

func (vm *VM) closeRange(f *frame, newTop int64) {
	for i := newTop; i < vm.top && i < int64(len(vm.Stack)); i++ {
		if j, ok := search(f.openBrokers, uint64(f.framePointer+i), findBroker); ok {
			f.openBrokers[j].Close()
			f.openBrokers = append(f.openBrokers[:j], f.openBrokers[j+1:]...) // remove broker
		}
	}
	vm.truncate(f.framePointer + newTop)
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
// ensureSize grows slice so index is valid. Growth uses append so capacity grows
// geometrically and repeated appends stay amortized O(1).
func ensureSize[T any](slice *[]T, index int) {
	if index < len(*slice) {
		return
	}
	*slice = append(*slice, make([]T, index+1-len(*slice))...)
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
