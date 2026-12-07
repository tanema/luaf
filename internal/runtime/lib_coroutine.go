package runtime

import (
	"errors"

	"github.com/tanema/luaf/internal/parse"
)

var threadMetatable *Table

func createCoroutineLib() *Table {
	threadMetatable = &Table{
		hashtable: map[any]any{
			string(parse.MetaName):     "THREAD",
			string(parse.MetaClose):    Fn("coroutine.close", stdThreadClose),
			string(parse.MetaToString): Fn("thread:__tostring", stdThreadToString),
			"RUNNING":                  threadStateRunning,
			"SUSPENDED":                threadStateSuspended,
			"DEAD":                     threadStateDead,
			string(parse.MetaIndex): &Table{
				hashtable: map[any]any{
					"close":   Fn("coroutine.close", stdThreadClose),
					"running": Fn("coroutine.running", stdThreadRunning),
					"status":  Fn("coroutine.status", stdThreadStatus),
				},
			},
		},
	}

	return &Table{
		hashtable: map[any]any{
			"close":       Fn("coroutine.close", stdThreadClose),
			"create":      Fn("coroutine.create", stdThreadCreate),
			"isyieldable": yieldableFn("coroutine.isyieldable", stdThreadIsYieldable),
			"running":     Fn("coroutine.running", stdThreadRunning),
			"status":      Fn("coroutine.status", stdThreadStatus),
			"resume":      Fn("coroutine.resume", stdThreadResume),
			"yield":       yieldableFn("coroutine.yield", stdThreadYield),
			"wrap":        Fn("coroutine.wrap", stdThreadWrap),
		},
	}
}

func stdThreadCreate(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "coroutine.create", "function"); err != nil {
		return nil, err
	}
	newVM, err := vm.newYieldable(args[0])
	if err != nil {
		return nil, err
	}
	return []any{newVM}, err
}

func stdThreadIsYieldable(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "coroutine.isyieldable", "~thread"); err != nil {
		return nil, err
	}
	thread := vm
	if len(args) > 0 {
		thread = args[0].(*VM)
	}
	return []any{thread.yieldable && thread.nny == 0}, nil
}

func stdThreadRunning(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "coroutine.running", "~thread"); err != nil {
		return nil, err
	}
	return []any{vm, !vm.yieldable}, nil
}

func stdThreadStatus(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "coroutine.status", "thread"); err != nil {
		return nil, err
	}
	return []any{string(args[0].(*VM).status)}, nil
}

func stdThreadClose(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "coroutine.close", "thread"); err != nil {
		return nil, err
	}
	thread := args[0].(*VM)
	switch thread.status {
	case threadStateRunning:
		return nil, errors.New("cannot close a running coroutine")
	case threadStateNormal:
		return nil, errors.New("cannot close a normal coroutine")
	case threadStateDead:
		if err := thread.deadErr; err != nil {
			thread.deadErr = nil
			return []any{false, getErrVal(err)}, nil
		}
		return []any{true}, nil
	default:
		if err := thread.closeSuspended(); err != nil {
			return []any{false, getErrVal(err)}, nil
		}
		return []any{true}, nil
	}
}

func stdThreadResume(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "coroutine.resume", "thread"); err != nil {
		return nil, err
	}
	res, err := args[0].(*VM).resume(vm, args[1:])
	if err != nil {
		return []any{false, getErrVal(err)}, nil
	}
	return append([]any{true}, res...), nil
}

func stdThreadYield(vm *VM, args []any) ([]any, error) {
	if !vm.yieldable {
		return nil, errors.New("attempt to yield from outside a coroutine")
	} else if vm.nny > 0 {
		return nil, errors.New("attempt to yield across a C-call boundary")
	}
	vm.yielding = true
	vm.yieldVals = args
	return nil, &Interrupt{kind: InterruptYield}
}

func stdThreadWrap(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "coroutine.wrap", "function"); err != nil {
		return nil, err
	}
	newVM, err := vm.newYieldable(args[0])
	if err != nil {
		return nil, err
	}
	resume := func(caller *VM, args []any) ([]any, error) {
		return newVM.resume(caller, args)
	}
	return []any{Fn("coroutine.resume", resume)}, nil
}

func stdThreadToString(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "thread:__tostring", "thread"); err != nil {
		return nil, err
	}
	return []any{ToString(args[0])}, nil
}
