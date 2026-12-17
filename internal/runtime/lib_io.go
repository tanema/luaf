package runtime

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chzyer/readline"

	"github.com/tanema/luaf/internal/parse"
)

var (
	defaultInput  = Stdin
	defaultOutput = Stdout
	lineReader    *readline.Instance
)

var fileMetatable *Table

// maxLinesFormats is the most read formats io.lines accepts, like Lua's MAXARGLINE.
const maxLinesFormats = 250

func createIOLib() *Table {
	fileMetatable = &Table{
		hashtable: map[any]any{
			string(parse.MetaName):     "FILE*",
			string(parse.MetaToString): Fn("file:__tostring", stdIOFileString),
			string(parse.MetaClose):    Fn("file:__close", stdIOFileGC),
			string(parse.MetaGC):       Fn("file:__gc", stdIOFileGC),
			string(parse.MetaIndex): &Table{
				hashtable: map[any]any{
					"close":   Fn("file:close", stdIOFileClose),
					"flush":   Fn("file:flush", stdIOFileFlush),
					opRead:    Fn("file:read", stdIOFileRead),
					opWrite:   Fn("file:write", stdIOFileWrite),
					"lines":   Fn("file:lines", stdIOFileLines),
					"seek":    Fn("file:seek", stdIOFileSeek),
					"setvbuf": Fn("file:setvbuf", stdIOFileSetvbuf),
				},
			},
		},
	}

	return &Table{
		hashtable: map[any]any{
			"stderr":   Stderr,
			"stdin":    Stdin,
			"stdout":   Stdout,
			"input":    Fn("io.input", stdIOInput),
			"output":   Fn("io.output", stdIOOutput),
			"stat":     Fn("io.stat", stdIOStat),
			"touch":    Fn("io.touch", stdIOTouch),
			"dir":      Fn("io.dir", stdIODir), //nolint:goconst
			"walk":     Fn("io.walk", stdIOWalk),
			"open":     Fn("io.open", stdIOOpen),
			"close":    Fn("io.close", stdIOClose),
			"flush":    Fn("io.flush", stdIOFlush),
			"tmpfile":  Fn("io.tmpfile", stdIOTmpfile),
			"type":     Fn("io.type", stdIOType),
			opRead:     Fn("io.read", stdIORead),
			"readline": Fn("io.readline", stdIOReadline),
			opWrite:    Fn("io.write", stdIOWrite),
			"lines":    Fn("io.lines", stdIOLines),
			"popen":    Fn("io.popen", stdIOPOpen),
		},
	}
}

// openFileArg returns the file argument of a file method, which must be open.
func openFileArg(args []any, method string) (*File, error) {
	if err := assertArguments(args, method, "FILE*"); err != nil {
		return nil, err
	}
	file := args[0].(*File)
	if file.Closed {
		return nil, errClosedFile
	}
	return file, nil
}

// defaultFile returns the default input or output, which must be open.
func defaultFile(file *File, kind string) (*File, error) {
	if file.Closed {
		return nil, fmt.Errorf("default %s file is closed", kind)
	}
	return file, nil
}

func stdIOClose(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.close", "~FILE*"); err != nil {
		return nil, err
	} else if len(args) == 0 || args[0] == nil {
		return defaultOutput.Close(), nil
	}
	file, err := openFileArg(args, "io.close")
	if err != nil {
		return nil, err
	}
	return file.Close(), nil
}

func stdIOFileClose(_ *VM, args []any) ([]any, error) {
	file, err := openFileArg(args, "file:close")
	if err != nil {
		return nil, err
	}
	return file.Close(), nil
}

// stdIOFileGC closes a file going out of scope, ignoring files already closed.
func stdIOFileGC(_ *VM, args []any) ([]any, error) {
	if file, ok := args[0].(*File); ok && !file.Closed {
		file.Close()
	}
	return []any{}, nil
}

func stdIOFileString(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "file:__tostring", "FILE*"); err != nil {
		return nil, err
	}
	return []any{args[0].(*File).String()}, nil
}

func flushResult(file *File) []any {
	if err := file.Flush(); err != nil {
		return fileResult(err)
	}
	return []any{true}
}

func stdIOFlush(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.flush", "~file"); err != nil {
		return nil, err
	}
	file, err := defaultFile(defaultOutput, "output")
	if err != nil {
		return nil, err
	}
	return flushResult(file), nil
}

func stdIOFileFlush(_ *VM, args []any) ([]any, error) {
	file, err := openFileArg(args, "file:flush")
	if err != nil {
		return nil, err
	}
	return flushResult(file), nil
}

func stdIOOpen(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.open", "string", "~string"); err != nil {
		return nil, err
	}
	mode := "r"
	if len(args) > 1 && args[1] != nil {
		mode = args[1].(string)
	}
	if !validFileMode(mode) {
		return nil, argumentErr(2, "io.open", errors.New("invalid mode"))
	}
	file, err := OpenFile(args[0].(string), mode)
	if err != nil {
		return fileResult(err), nil
	}
	return []any{file}, nil
}

func stdIOTmpfile(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.tmpfile"); err != nil {
		return nil, err
	}
	newFile, err := CreateTmpFile()
	if err != nil {
		return fileResult(err), nil
	}
	return []any{newFile}, nil
}

func stdIOType(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.type", "value"); err != nil {
		return nil, err
	}
	if f, isFile := args[0].(*File); isFile {
		if f.Closed {
			return []any{"closed file"}, nil
		}
		return []any{"file"}, nil
	}
	return []any{nil}, nil
}

// setDefaultFile implements io.input and io.output: a file name is opened with
// mode, a file is used as is and either way the current default is returned.
func setDefaultFile(args []any, name, mode string, current **File) ([]any, error) {
	if err := assertArguments(args, name, "~FILE*|string"); err != nil {
		return nil, err
	}
	if len(args) > 0 {
		switch farg := args[0].(type) {
		case *File:
			if farg.Closed {
				return nil, errClosedFile
			}
			*current = farg
		case string:
			file, err := OpenFile(farg, mode)
			if err != nil {
				return nil, fmt.Errorf("cannot open file '%s' (%v)", farg, fileResult(err)[1])
			}
			*current = file
		}
	}
	return []any{*current}, nil
}

func stdIOInput(_ *VM, args []any) ([]any, error) {
	return setDefaultFile(args, "io.input", "r", &defaultInput)
}

func stdIOOutput(_ *VM, args []any) ([]any, error) {
	return setDefaultFile(args, "io.output", "w", &defaultOutput)
}

// writeValues writes strings and numbers to the file and returns the file, or the
// failure results when writing fails.
func writeValues(file *File, values []any, method string, firstArg int) ([]any, error) {
	var sb strings.Builder
	for i, val := range values {
		if !isString(val) && !isNumber(val) {
			return nil, argumentErr(firstArg+i, method, fmt.Errorf("string expected, got %s", nameOfType(val)))
		}
		if fval, isFloat := val.(float64); isFloat {
			sb.WriteString(parse.FormatFloatG(fval))
		} else {
			sb.WriteString(ToString(val))
		}
	}
	if err := file.Write(sb.String()); err != nil {
		return fileResult(err), nil
	}
	return []any{file}, nil
}

func stdIOWrite(_ *VM, args []any) ([]any, error) {
	file, err := defaultFile(defaultOutput, "output")
	if err != nil {
		return nil, err
	}
	return writeValues(file, args, "io.write", 1)
}

func stdIOFileWrite(_ *VM, args []any) ([]any, error) {
	file, err := openFileArg(args, "file:write")
	if err != nil {
		return nil, err
	}
	return writeValues(file, args[1:], "file:write", 1)
}

// readFormats validates the read formats starting at argument firstArg, turning
// counts into int64 and string formats into "n", "l", "L" or "a". No formats
// means reading a line.
func readFormats(formats []any, method string, firstArg int) ([]any, error) {
	if len(formats) == 0 {
		return []any{"l"}, nil
	}
	valid := make([]any, len(formats))
	for i, format := range formats {
		if isNumber(format) {
			count, ok := toIntExact(format)
			if !ok {
				return nil, argumentErr(firstArg+i, method, errors.New("number has no integer representation"))
			}
			valid[i] = max(count, 0)
			continue
		}
		str, isStr := format.(string)
		str = strings.TrimPrefix(str, "*")
		if !isStr || str == "" || !strings.ContainsRune("nlLa", rune(str[0])) {
			return nil, argumentErr(firstArg+i, method, errors.New("invalid format"))
		}
		valid[i] = str[:1]
	}
	return valid, nil
}

// readResults reads the formats from the file and returns the values, or the
// failure results when reading fails.
func readResults(file *File, formats []any) []any {
	vals, err := file.Read(formats)
	if err != nil {
		return fileResult(err)
	}
	return vals
}

func stdIORead(_ *VM, args []any) ([]any, error) {
	file, err := defaultFile(defaultInput, "input")
	if err != nil {
		return nil, err
	}
	formats, err := readFormats(args, "io.read", 1)
	if err != nil {
		return nil, err
	}
	return readResults(file, formats), nil
}

func stdIOFileRead(_ *VM, args []any) ([]any, error) {
	file, err := openFileArg(args, "file:read")
	if err != nil {
		return nil, err
	}
	formats, err := readFormats(args[1:], "file:read", 2)
	if err != nil {
		return nil, err
	}
	return readResults(file, formats), nil
}

// linesIterator returns the iterator of io.lines and file:lines. It reads the
// formats on every call and closes the file at the end when closeAtEOF is set.
func linesIterator(file *File, formats []any, closeAtEOF bool) *GoFunc {
	return Fn("lines iterator", func(*VM, []any) ([]any, error) {
		if file.Closed {
			return nil, errors.New("file is already closed")
		}
		vals, err := file.Read(formats)
		if err != nil {
			return nil, errors.New(fileResult(err)[1].(string))
		} else if len(vals) > 0 && vals[0] != nil {
			return vals, nil
		} else if closeAtEOF {
			file.Close()
		}
		return []any{nil}, nil
	})
}

func stdIOLines(_ *VM, args []any) ([]any, error) {
	if len(args) == 0 || args[0] == nil {
		file, err := defaultFile(defaultInput, "input")
		if err != nil {
			return nil, err
		}
		formats, err := linesFormats(args, "io.lines")
		if err != nil {
			return nil, err
		}
		return []any{linesIterator(file, formats, false)}, nil
	} else if err := assertArguments(args, "io.lines", "string"); err != nil {
		return nil, err
	}
	formats, err := linesFormats(args, "io.lines")
	if err != nil {
		return nil, err
	}
	file, err := OpenFile(args[0].(string), "r")
	if err != nil {
		return nil, errors.New(fileResult(err)[1].(string))
	}
	// the file is also the closing value, so leaving a for loop early closes it
	return []any{linesIterator(file, formats, true), nil, nil, file}, nil
}

func stdIOFileLines(_ *VM, args []any) ([]any, error) {
	file, err := openFileArg(args, "file:lines")
	if err != nil {
		return nil, err
	}
	formats, err := linesFormats(args, "file:lines")
	if err != nil {
		return nil, err
	}
	return []any{linesIterator(file, formats, false)}, nil
}

// linesFormats validates the formats after the first argument of io.lines and
// file:lines.
func linesFormats(args []any, method string) ([]any, error) {
	if len(args) > 1+maxLinesFormats {
		return nil, argumentErr(maxLinesFormats+2, method, errors.New("too many arguments"))
	} else if len(args) < 2 {
		return []any{"l"}, nil
	}
	return readFormats(args[1:], method, 2)
}

func stdIOFileSeek(_ *VM, args []any) ([]any, error) {
	file, err := openFileArg(args, "file:seek")
	if err != nil {
		return nil, err
	} else if err := assertArguments(args, "file:seek", "FILE*", "~string", "~number"); err != nil {
		return nil, err
	}
	whence := seekCur
	if len(args) > 1 && args[1] != nil {
		whence = args[1].(string)
	}
	if whence != "set" && whence != seekCur && whence != "end" {
		return nil, argumentErr(2, "file:seek", fmt.Errorf("invalid option '%s'", whence))
	}
	offset := int64(0)
	if len(args) > 2 && args[2] != nil {
		offset = toInt(args[2])
	}
	pos, err := file.Seek(whence, offset)
	if err != nil {
		return fileResult(err), nil
	}
	return []any{pos}, nil
}

func stdIOFileSetvbuf(_ *VM, args []any) ([]any, error) {
	file, err := openFileArg(args, "file:setvbuf")
	if err != nil {
		return nil, err
	} else if err := assertArguments(args, "file:setvbuf", "FILE*", "string", "~number"); err != nil {
		return nil, err
	}
	mode := args[1].(string)
	if mode != "no" && mode != "full" && mode != "line" {
		return nil, argumentErr(2, "file:setvbuf", fmt.Errorf("invalid option '%s'", mode))
	}
	size := 4096
	if len(args) > 2 && args[2] != nil {
		size = max(int(toInt(args[2])), 1)
	}
	if err := file.SetVBuf(mode, size); err != nil {
		return fileResult(err), nil
	}
	return []any{true}, nil
}

func stdIOPOpen(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.popen", "string", "~string"); err != nil {
		return nil, err
	}
	mode := "r"
	if len(args) > 1 && args[1] != nil {
		mode = args[1].(string)
	}
	if mode != "r" && mode != "w" {
		return nil, argumentErr(2, "io.popen", errors.New("invalid mode"))
	}
	newFile, err := POpen(args[0].(string), mode)
	if err != nil {
		return fileResult(err), nil
	}
	return []any{newFile}, nil
}

// readFileChunk reads a file for loadfile like Lua: a UTF-8 BOM is skipped and so
// is a first line starting with '#', keeping its newline for text so line numbers
// stay right.
func readFileChunk(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	src := strings.TrimPrefix(string(data), "\xEF\xBB\xBF")
	if strings.HasPrefix(src, "#") {
		if idx := strings.IndexByte(src, '\n'); idx >= 0 {
			src = src[idx+1:]
			if !strings.HasPrefix(src, "\x1b") { // binary chunks do not get the newline
				src = "\n" + src
			}
		} else {
			src = ""
		}
	}
	return src, nil
}

func stdIOStat(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.stat", "string"); err != nil {
		return nil, err
	}
	filename := args[0].(string)
	info, err := os.Stat(filename)
	if err != nil {
		return []any{nil, toLuaError(err)}, nil
	}
	linfo := map[any]any{
		"dir":   info.IsDir(),
		"mtime": info.ModTime(),
		"mode":  info.Mode().String(),
		"bytes": info.Size(),
		"perm":  info.Mode().Perm().String(),
	}
	return []any{NewTable(nil, linfo), nil}, nil
}

func stdIOTouch(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.touch", "string", "~number", "~number"); err != nil {
		return nil, err
	}
	filename := args[0].(string)
	atime := time.Now().Local()
	mtime := time.Now().Local()
	if len(args) > 1 {
		atime = time.UnixMilli(toInt(args[1]))
	}
	if len(args) > 2 {
		mtime = time.UnixMilli(toInt(args[2]))
	}
	if err := os.Chtimes(filename, mtime, atime); err != nil {
		return []any{nil, toLuaError(fmt.Errorf("error while touching file: %w", err))}, nil
	}
	return []any{true, nil}, nil
}

func stdIODir(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.dir", "string"); err != nil {
		return nil, err
	}
	dirName := args[0].(string)
	absDirPath, err := filepath.Abs(dirName)
	if err != nil {
		return []any{nil, toLuaError(err)}, nil
	} else if info, err := os.Stat(absDirPath); err != nil {
		return []any{nil, toLuaError(fmt.Errorf("problem stating dir: %w", err))}, nil
	} else if !info.IsDir() {
		return []any{nil, toLuaError(fmt.Errorf("file at path %s is not a directory", absDirPath))}, nil
	}

	dirEntries, err := os.ReadDir(absDirPath)
	if err != nil {
		return []any{nil, toLuaError(err)}, nil
	}

	entries := make([]any, len(dirEntries))
	for i, entry := range dirEntries {
		entries[i] = NewTable(nil, map[any]any{
			"path": entry.Name(),
			"dir":  entry.IsDir(),
		})
	}

	return []any{NewTable(entries, nil)}, nil
}

func stdIOWalk(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.dir", "string", "function"); err != nil {
		return nil, err
	}
	dirName := args[0].(string)
	fn := args[1]
	absDirPath, err := filepath.Abs(dirName)
	if err != nil {
		return []any{toLuaError(err)}, nil
	} else if info, err := os.Stat(absDirPath); err != nil {
		return []any{toLuaError(fmt.Errorf("problem stating dir: %w", err))}, nil
	} else if !info.IsDir() {
		return []any{toLuaError(fmt.Errorf("file at path %s is not a directory", absDirPath))}, nil
	}

	err = filepath.WalkDir(absDirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		info := NewTable(nil, map[any]any{
			"name": d.Name(),
			"dir":  d.IsDir(),
		})

		_, err = vm.call(fn, []any{path, info})
		return err
	})
	if err != nil {
		return []any{toLuaError(err)}, nil
	}
	return []any{}, nil
}

func stdIOReadline(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "io.readline", "~string"); err != nil {
		return nil, err
	}
	if lineReader == nil {
		rl, err := readline.New("")
		if err != nil {
			return nil, err
		}
		lineReader = rl
	}
	prompt := ""
	if len(args) > 0 {
		prompt = args[0].(string)
	}
	lineReader.SetPrompt(prompt)
	line, err := lineReader.Readline()
	switch {
	case errors.Is(err, readline.ErrInterrupt):
		return []any{nil, "interrupt"}, nil
	case errors.Is(err, io.EOF):
		return []any{nil, "eof"}, nil
	case err != nil:
		return []any{nil, err.Error()}, nil //nolint:nilerr
	}
	return []any{line}, nil
}
