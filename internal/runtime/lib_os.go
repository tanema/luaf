package runtime

import (
	"errors"
	"os"
	"time"

	"github.com/tanema/luaf/internal/i18n"
)

var startTime time.Time

func init() {
	startTime = time.Now()
}

func createOSLib() *Table {
	return &Table{
		hashtable: map[any]any{
			"clock":      Fn("os.clock", stdOSClock),
			"execute":    Fn("os.execute", stdOSExecute),
			"exit":       Fn("os.exit", stdOSExit),
			"getenv":     Fn("os.getenv", stdOSGetenv),
			"chdir":      Fn("os.chdir", stdOSChdir),
			"currentdir": Fn("os.currentdir", stdOSCurrentDir),
			"link":       Fn("os.link", stdOSLink),
			"mkdir":      Fn("os.mkdir", stdOSMkDir),
			"rmdir":      Fn("os.rmdir", stdOSRmDir),
			"remove":     Fn("os.remove", stdOSRemove),
			"rename":     Fn("os.rename", stdOSRename),
			"setlocale":  Fn("os.setlocale", stdOSSetlocale),
			"tmpname":    Fn("os.tmpname", stdOSTmpname),
			"time":       Fn("os.time", stdOSTime),
			"date":       Fn("os.date", stdOSDate),
			"difftime":   Fn("os.difftime", stdOSDifftime),
		},
	}
}

func stdOSClock(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.clock"); err != nil {
		return nil, err
	}
	return []any{time.Since(startTime).Seconds()}, nil
}

func stdOSExecute(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.execute", "~string"); err != nil {
		return nil, err
	} else if len(args) == 0 || args[0] == nil {
		return []any{true}, nil // a shell is available
	}
	return execResult(PopenCommand(args[0].(string)).Run()), nil
}

func stdOSExit(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.exit", "~nil|boolean|number", "~boolean"); err != nil {
		return nil, err
	}
	code := 0
	closeAll := false
	if len(args) > 0 {
		switch args[0].(type) {
		case int64, float64:
			code = int(toInt(args[0]))
		case nil:
		default:
			if !toBool(args[0]) {
				code = 1
			}
		}
	}
	if len(args) > 1 {
		closeAll = toBool(args[1])
	}
	return nil, &Interrupt{kind: InterruptExit, code: code, flag: closeAll}
}

func stdOSGetenv(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.getenv", "string"); err != nil {
		return nil, err
	}
	envVar := os.Getenv(args[0].(string))
	if envVar == "" {
		return []any{nil}, nil
	}
	return []any{envVar}, nil
}

func stdOSChdir(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.chdir", "string"); err != nil {
		return nil, err
	}
	newDir := args[0].(string)
	if err := os.Chdir(newDir); err != nil {
		return []any{nil, toLuaError(err)}, nil
	}
	return []any{true, nil}, nil
}

func stdOSCurrentDir(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.currentdir"); err != nil {
		return nil, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return []any{nil, toLuaError(err)}, nil
	}
	return []any{dir, nil}, nil
}

func stdOSLink(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.mkdir", "string", "string", "~boolean"); err != nil {
		return nil, err
	}
	oldname := args[0].(string)
	newname := args[1].(string)
	symlink := false
	if len(args) > 2 {
		symlink = args[2].(bool)
	}

	if symlink {
		if err := os.Symlink(oldname, newname); err != nil {
			return []any{nil, toLuaError(err)}, nil
		}
	} else if err := os.Link(oldname, newname); err != nil {
		return []any{nil, toLuaError(err)}, nil
	}
	return []any{true, nil}, nil
}

func stdOSMkDir(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.mkdir", "string"); err != nil {
		return nil, err
	}

	dirName := args[0].(string)
	if err := os.MkdirAll(dirName, os.ModeDir); err != nil {
		return []any{nil, toLuaError(err)}, nil
	}

	return []any{true, nil}, nil
}

func stdOSRmDir(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.rmdir", "string"); err != nil {
		return nil, err
	}
	dirName := args[0].(string)
	if err := os.RemoveAll(dirName); err != nil {
		return []any{nil, toLuaError(err)}, nil
	}
	return []any{true, nil}, nil
}

func stdOSRemove(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.remove", "string"); err != nil {
		return nil, err
	} else if err := os.Remove(args[0].(string)); err != nil {
		return fileResult(err), nil
	}
	return []any{true}, nil
}

func stdOSRename(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.rename", "string", "string"); err != nil {
		return nil, err
	} else if err := os.Rename(args[0].(string), args[1].(string)); err != nil {
		return fileResult(err), nil
	}
	return []any{true}, nil
}

func stdOSSetlocale(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "os.setlocale", "~string", "~string"); err != nil {
		return nil, err
	} else if len(args) == 0 {
		return []any{i18n.GetLocale(i18n.CategoryALL).String()}, nil
	}
	locale, err := i18n.ParseLocale(args[0].(string))
	if err != nil {
		return nil, err
	}
	category := i18n.CategoryALL
	if len(args) > 1 {
		category, err = i18n.ParseCategory(args[1].(string))
		if err != nil {
			return nil, err
		}
	}
	i18n.SetLocale(locale, category)
	return []any{locale.String()}, nil
}

// stdOSTmpname returns the name of a new empty temporary file, like Lua's mkstemp.
func stdOSTmpname(_ *VM, _ []any) ([]any, error) {
	file, err := os.CreateTemp("", "lua_")
	if err != nil {
		return nil, errors.New("unable to generate a unique filename")
	}
	_ = file.Close()
	return []any{file.Name()}, nil
}
