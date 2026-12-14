package cmd

import (
	"context"
	"os"
	"strings"

	"github.com/spf13/pflag"

	"github.com/tanema/luaf/internal/parse"
	"github.com/tanema/luaf/internal/runtime"
)

var testCommand = Command{
	Name:        "test",
	Usage:       "luaf test [options] <path>",
	Description: "Run automated tests at specified paths",
	Flags: func(flagSet *pflag.FlagSet) {
		flagSet.BoolP("verbose", "v", false, "verbose test output.")
		flagSet.Bool("no-color", false, "disable colored test output, also disabled by setting NO_COLOR.")
	},
	Cmd: runTest,
}

func runTest(flags *pflag.FlagSet, args []string) error {
	cfg, err := systemConf()
	if err != nil {
		return err
	}

	fn, err := parse.Parse("<builtin.testing>", strings.NewReader("__LUAF__BuiltinSupport__.test()"), parse.ModeText, cfg)
	if err != nil {
		return err
	}

	vm, err := runtime.New(context.Background(), cfg, args...)
	if err != nil {
		return err
	}
	defer func() { _ = vm.Close() }()

	if mustFlag(flags.GetBool("verbose")) {
		if err = vm.SetGlobal("verbose", true); err != nil {
			return err
		}
	}
	stat, _ := os.Stdout.Stat()
	stdoutIsTerminal := stat != nil && stat.Mode()&os.ModeCharDevice != 0
	if useColor(mustFlag(flags.GetBool("no-color")), stdoutIsTerminal, os.Getenv("NO_COLOR")) {
		if err = vm.SetGlobal("color", true); err != nil {
			return err
		}
	}
	_, err = vm.Eval(fn)
	return err
}

func useColor(noColorFlag, stdoutIsTerminal bool, noColorEnv string) bool {
	return !noColorFlag && noColorEnv == "" && stdoutIsTerminal
}
