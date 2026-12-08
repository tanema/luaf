package runtime

import "strings"

func createDebugLib() *Table {
	return &Table{
		hashtable: map[any]any{
			// debug is defined in builtin
			"traceback": Fn("debug.traceback", stdDebugTraceback),
			"getinfo":   Fn("debug.getinfo", stdDebugGetInfo),
		},
	}
}

// stdDebugTraceback implements debug.traceback([thread,] [message [, level]]). Like
// Lua a message that is not a string or number is returned unchanged, so it can be
// used as an xpcall message handler for error objects. The level is accepted but
// the whole callstack is always included.
func stdDebugTraceback(vm *VM, args []any) ([]any, error) {
	thread := vm
	if len(args) > 0 {
		if th, isThread := args[0].(*VM); isThread {
			thread, args = th, args[1:]
		}
	}
	var msg any
	if len(args) > 0 {
		msg = args[0]
	}
	if msg != nil && !isString(msg) && !isNumber(msg) {
		return []any{msg}, nil
	}
	var sb strings.Builder
	if msg != nil {
		sb.WriteString(ToString(msg))
		sb.WriteString("\n")
	}
	sb.WriteString("stack traceback:")
	for _, line := range thread.formatCallstack() {
		sb.WriteString("\n")
		sb.WriteString(line)
	}
	return []any{sb.String()}, nil
}

// stdDebugGetInfo implements a reduced debug.getinfo(level): only the level form
// is supported (not debug.getinfo(fn, ...)), and only the fields the callstack
// actually tracks are populated (currentline, source, short_src, name) - there's
// no record of where a function was originally *defined*.
func stdDebugGetInfo(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "debug.getinfo", "number"); err != nil {
		return nil, err
	}
	level := toInt(args[0])
	idIdx := vm.callDepth - level
	lineIdx := idIdx + 1
	if level < 1 || idIdx < 0 || lineIdx > vm.callDepth {
		return []any{nil}, nil
	}
	id := vm.callStack[idIdx]
	line := vm.callStack[lineIdx]
	return []any{NewTable(nil, map[any]any{
		"currentline": line.Line,
		"source":      "@" + id.filename,
		"short_src":   id.filename,
		"name":        id.name,
	})}, nil
}
