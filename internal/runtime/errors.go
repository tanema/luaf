package runtime

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tanema/luaf/internal/bytecode"
	"github.com/tanema/luaf/internal/lerrors"
	"github.com/tanema/luaf/internal/parse"
)

const (
	kindLocal   = "local"
	kindGlobal  = "global"
	kindField   = "field"
	kindUpvalue = "upvalue"
	kindMethod  = "method"
)

var nameableErrPrefixes = []string{
	"attempt to index a ",
	"attempt to call a ",
	"attempt to perform arithmetic on a ",
	"attempt to perform bitwise operation on a ",
}

func isNameableErr(msg string) bool {
	for _, prefix := range nameableErrPrefixes {
		if strings.HasPrefix(msg, prefix) {
			return true
		}
	}
	return false
}

func constStringInReg(f *frame, pc, reg int64) (string, bool) {
	for i := pc - 1; i >= 0; i-- {
		instruction := f.fn.ByteCodes[i]
		if bytecode.GetA(instruction) != reg {
			continue
		}
		if bytecode.GetOp(instruction) == bytecode.LOADK {
			if s, ok := f.fn.GetConst(bytecode.GetBx(instruction)).(string); ok {
				return s, true
			}
		}
		return "", false
	}
	return "", false
}

func keyName(f *frame, pc, keyReg int64, keyK bool) (string, bool) {
	if keyK {
		name, ok := f.fn.GetConst(keyReg).(string)
		return name, ok
	}
	return constStringInReg(f, pc, keyReg)
}

func describeRegister(f *frame, pc, reg int64) (string, string, bool) {
	if name, ok := f.fn.LocalNameAt(uint8(reg), int(pc)); ok {
		return kindLocal, name, true
	}
	for i := pc - 1; i >= 0; i-- {
		instruction := f.fn.ByteCodes[i]
		if bytecode.GetA(instruction) != reg {
			continue
		}
		switch bytecode.GetOp(instruction) {
		case bytecode.MOVE:
			return describeRegister(f, i, bytecode.GetB(instruction))
		case bytecode.GETUPVAL:
			idx := bytecode.GetB(instruction)
			if int(idx) < len(f.fn.UpIndexes) {
				return kindUpvalue, f.fn.UpIndexes[idx].Name, true
			}
			return "", "", false
		case bytecode.GETTABUP:
			idx := bytecode.GetB(instruction)
			if int(idx) < len(f.fn.UpIndexes) && f.fn.UpIndexes[idx].Name == _ENVName {
				if name, ok := keyName(f, i, bytecode.GetC(instruction), bytecode.GetK(instruction)); ok {
					return kindGlobal, name, true
				}
			}
			return "", "", false
		case bytecode.GETFIELD:
			if name, ok := keyName(f, i, bytecode.GetC(instruction), true); ok {
				if isEnvReg(f, i, bytecode.GetB(instruction)) {
					return kindGlobal, name, true
				}
				return kindField, name, true
			}
			return "", "", false
		case bytecode.GETTABLE:
			if bytecode.GetK(instruction) {
				if _, ok := f.fn.GetConst(bytecode.GetC(instruction)).(int64); ok {
					return kindField, "integer index", true
				}
			}
			if name, ok := keyName(f, i, bytecode.GetC(instruction), bytecode.GetK(instruction)); ok {
				if isEnvReg(f, i, bytecode.GetB(instruction)) {
					return kindGlobal, name, true
				}
				return kindField, name, true
			}
			return "", "", false
		case bytecode.GETI:
			return kindField, "integer index", true
		case bytecode.SELF:
			if name, ok := keyName(f, i, bytecode.GetC(instruction), true); ok {
				return kindMethod, name, true
			}
			return "", "", false
		default:
			return "", "", false
		}
	}
	return "", "", false
}

func isEnvReg(f *frame, pc, reg int64) bool {
	kind, name, ok := describeRegister(f, pc, reg)
	return ok && name == _ENVName && (kind == kindLocal || kind == kindUpvalue)
}

// handleError applies the message handler of the innermost xpcall to an error that
// was just raised, before the stack is unwound, like Lua does.
func (vm *VM) handleError(err error) error {
	n := len(vm.handlers)
	if n == 0 || vm.handlers[n-1] == nil || isHandled(err) {
		return err
	}
	return vm.applyHandler(vm.handlers[n-1], err)
}

// applyHandler calls an xpcall message handler with the error value and returns an
// error carrying its first result. An error raised by the handler becomes the value.
func (vm *VM) applyHandler(handler any, err error) error {
	n := len(vm.handlers)
	vm.handlers = append(vm.handlers, nil) // errors inside the handler are not handled again
	vm.nny++
	vm.inHandler++
	res, handlerErr := vm.call(handler, []any{getErrVal(err)})
	vm.inHandler--
	vm.nny--
	vm.handlers = vm.handlers[:n]

	var val any
	if handlerErr != nil {
		val = getErrVal(handlerErr)
	} else if len(res) > 0 {
		val = res[0]
	}
	handled := &lerrors.Error{Kind: lerrors.UserErr, Err: errors.New(ToString(val)), Value: val, Handled: true}
	if luaErr, ok := errors.AsType[*lerrors.Error](err); ok {
		handled.Filename, handled.Line, handled.Column = luaErr.Filename, luaErr.Line, luaErr.Column
		handled.Traceback = luaErr.Traceback
	}
	return handled
}

func isHandled(err error) bool {
	luaErr, ok := errors.AsType[*lerrors.Error](err)
	return ok && luaErr.Handled
}

// isLuaErr is true for errors raised by a nested lua call. They already carry their
// position so they are not annotated with the register of the calling instruction.
func isLuaErr(err error) bool {
	_, ok := errors.AsType[*lerrors.Error](err)
	return ok
}

func (vm *VM) annotate(f *frame, reg int64, err error) error {
	if err == nil || isLuaErr(err) {
		return err
	}
	msg := err.Error()
	if strings.HasSuffix(msg, "')") {
		return err
	}
	kind, name, ok := describeRegister(f, f.pc, reg)
	if !ok {
		return err
	}
	suffix := fmt.Sprintf("%s '%s'", kind, name)
	if msg == "number has no integer representation" {
		return fmt.Errorf("number (%s) has no integer representation", suffix)
	}
	if !isNameableErr(msg) {
		return err
	}
	return fmt.Errorf("%s (%s)", msg, suffix)
}

func annotateMetamethodErr(op parse.MetaMethod, err error) error {
	if err == nil {
		return nil
	}
	var luaErr *lerrors.Error
	if !errors.As(err, &luaErr) {
		return err
	}
	msg := luaErr.Err.Error()
	if !strings.HasPrefix(msg, "attempt to call a ") || strings.HasSuffix(msg, "')") {
		return err
	}
	luaErr.Err = fmt.Errorf("%s (metamethod '%s')", msg, strings.TrimPrefix(string(op), "__"))
	return luaErr
}

func (vm *VM) annotateUpvalue(f *frame, upIdx int64, err error) error {
	if err == nil || isLuaErr(err) {
		return err
	}
	msg := err.Error()
	if strings.HasSuffix(msg, "')") || !isNameableErr(msg) || int(upIdx) >= len(f.fn.UpIndexes) {
		return err
	}
	name := f.fn.UpIndexes[upIdx].Name
	if name == _ENVName {
		return err
	}
	return fmt.Errorf("%s (upvalue '%s')", msg, name)
}

func (vm *VM) annotateArithErr(f *frame, op parse.MetaMethod, bVal any, bReg, cReg int64, err error) error {
	if err == nil || isLuaErr(err) {
		return err
	}
	msg := err.Error()
	reg := bReg
	switch {
	case strings.Contains(msg, "has no integer representation"):
		if _, ok := toIntExact(bVal); ok {
			reg = cReg
		}
	case op == parse.MetaUNM || op == parse.MetaBNot:
		reg = bReg
	default:
		if isNumber(bVal) {
			reg = cReg
		}
	}
	return vm.annotate(f, reg, err)
}

func newUserErr(vm *VM, level int, val any) error {
	var ci callInfo
	csl := int(vm.callDepth) + 1
	idx := csl - 1
	if level > 0 && level < csl {
		idx = csl - level
	}
	if idx >= 0 {
		// each entry holds the line it was called from, the caller's entry holds its file.
		ci = vm.callStack[idx]
		if idx > 0 {
			ci.filename = vm.callStack[idx-1].filename
		}
	}

	var err error
	if str, isStr := val.(string); isStr {
		if level > 0 && ci.filename != coreCallstackFilename {
			str = fmt.Sprintf("%s:%d: %s", ci.filename, ci.Line, str)
		}
		err = errors.New(str)
		val = str
	} else {
		err = fmt.Errorf("(error object is a %v value)", nameOfType(val))
	}

	return &lerrors.Error{
		Kind:      lerrors.UserErr,
		Filename:  ci.filename,
		Line:      ci.Line,
		Column:    ci.Column,
		Err:       err,
		Traceback: vm.formatCallstack(1, 0),
		Value:     val,
	}
}

func newRuntimeErr(vm *VM, li parse.LineInfo, err error) error {
	var luaErr *lerrors.Error
	if errors.As(err, &luaErr) {
		if luaErr.Line != 0 {
			return luaErr
		}
		luaErr.Line = li.Line
		luaErr.Column = li.Column
		if len(vm.callStack) > 0 {
			luaErr.Filename = vm.callStack[vm.callDepth].filename
		}
		return luaErr
	}
	ci := callInfo{LineInfo: li}
	if len(vm.callStack) > 0 {
		ci.filename = vm.callStack[vm.callDepth].filename
	}
	return &lerrors.Error{
		Kind:      lerrors.RuntimeErr,
		Filename:  ci.filename,
		Line:      ci.Line,
		Column:    ci.Column,
		Err:       err,
		Traceback: vm.formatCallstack(0, li.Line),
	}
}

func (vm *VM) formatCallstack(level, topLine int64) []string {
	parts := []string{}
	for i := vm.callDepth - max(level, 0); i >= 0; i-- {
		line := topLine
		if i < vm.callDepth {
			line = vm.callStack[i+1].Line
		}
		if info := vm.callStack[i]; strings.HasPrefix(info.filename, "<") && strings.HasSuffix(info.filename, ">") {
			parts = append(parts, fmt.Sprintf("\t%v %v", info.filename, info.name))
		} else if strings.HasPrefix(info.name, "<") && strings.HasSuffix(info.name, ">") {
			parts = append(parts, fmt.Sprintf("\t%v %v", info.filename, info.name))
		} else {
			parts = append(parts, fmt.Sprintf("\t%v:%v: in %v", info.filename, line, info.name))
		}
	}

	return parts
}
