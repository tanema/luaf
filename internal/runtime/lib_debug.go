package runtime

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tanema/luaf/internal/parse"
)

func createDebugLib() *Table {
	return &Table{
		hashtable: map[any]any{
			// debug is defined in builtin
			"traceback":    Fn("debug.traceback", stdDebugTraceback),
			"getinfo":      Fn("debug.getinfo", stdDebugGetInfo),
			"getmetatable": Fn("getmetatable", stdDebugGetMetatable),
			"setmetatable": Fn("setmetatable", stdDebugSetMetatable),
			"getlocal":     Fn("debug.getlocal", unsupportedFeature("debug.getlocal")),
			"setlocal":     Fn("debug.setlocal", unsupportedFeature("debug.setlocal")),
			"getupvalue":   Fn("debug.getupvalue", unsupportedFeature("debug.getupvalue")),
			"setupvalue":   Fn("debug.setupvalue", unsupportedFeature("debug.setupvalue")),
			"upvalueid":    Fn("debug.upvalueid", unsupportedFeature("debug.upvalueid")),
			"upvaluejoin":  Fn("debug.upvaluejoin", unsupportedFeature("debug.upvaluejoin")),
			"gethook":      Fn("debug.gethook", unsupportedFeature("hooks")),
			"sethook":      Fn("debug.sethook", unsupportedFeature("hooks")),
			"getregistry":  Fn("debug.getregistry", unsupportedFeature("registry")),
			"getuservalue": Fn("debug.getuservalue", unsupportedFeature("userdata")),
			"setuservalue": Fn("debug.setuservalue", unsupportedFeature("userdata")),
		},
	}
}

// stdDebugTraceback implements debug.traceback([thread,] [message [, level]]). Like
// Lua a message that is not a string or number is returned unchanged, so it can be
// used as an xpcall message handler for error objects. The level is where the
// traceback starts: 1 (the default) is the function that called traceback.
func stdDebugTraceback(vm *VM, args []any) ([]any, error) {
	thread := vm
	if len(args) > 0 {
		if th, isThread := args[0].(*VM); isThread {
			thread, args = th, args[1:]
		}
	}

	level := int64(1)
	if thread != vm {
		level = 0
	}
	var msg any
	if len(args) > 0 {
		msg = args[0]
	}

	if len(args) > 1 {
		level = toInt(args[1])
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
	for _, line := range thread.formatCallstack(level, 0) {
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

func stdDebugSetMetatable(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "setmetatable", "table", "~table"); err != nil {
		return []any{nil}, err
	}
	if mt := getMetatable(args[0]); mt != nil && mt.hashtable[string(parse.MetaMeta)] != nil {
		return []any{nil}, errors.New("cannot set a metatable on a table with the __metatable metamethod defined")
	}
	table := args[0].(*Table)
	table.metatable = nil
	if len(args) > 1 {
		table.metatable, _ = args[1].(*Table) // nil removes the metatable
	}
	return []any{table}, nil
}

func stdDebugGetMetatable(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "getmetatable", "value"); err != nil {
		return []any{nil}, err
	}
	metatable := getMetatable(args[0])
	if metatable != nil && metatable.hashtable[string(parse.MetaMeta)] != nil {
		return []any{metatable.hashtable[string(parse.MetaMeta)]}, nil
	} else if metatable == nil {
		return []any{nil}, nil
	}
	return []any{metatable}, nil
}

func unsupportedFeature(featureName string) func(*VM, []any) ([]any, error) {
	return func(*VM, []any) ([]any, error) {
		return []any{nil}, fmt.Errorf("%v unsupported by luaf", featureName)
	}
}
