package runtime

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
)

// File is a lua file handle. It follows the C stdio streams Lua uses: reads go
// through a buffered reader and writes are unbuffered unless setvbuf asks for
// full or line buffering.
type File struct {
	Path   string
	Closed bool

	file          *os.File      // set when the file is backed by an os file and can seek
	reader        *bufio.Reader // nil when the file cannot be read
	writer        io.Writer     // nil when the file cannot be written
	wbuf          *bufio.Writer // set when writes are buffered
	lineBuffered  bool          // flush the write buffer on newlines
	closer        io.Closer
	cmd           *exec.Cmd // process of a popen file, waited for on close
	std           bool      // standard streams cannot be closed
	removeOnClose bool      // tmpfiles are removed when closed
}

var (
	// Stdin is a file wrapper around stdin so that it can easily be read from.
	Stdin = &File{Path: "<stdin>", file: os.Stdin, reader: bufio.NewReader(os.Stdin), std: true}
	// Stdout is a file wrapper around stdout so that it can easily be written to.
	Stdout = &File{Path: "<stdout>", file: os.Stdout, writer: os.Stdout, std: true}
	// Stderr is a file wrapper around stderr to easily write to.
	Stderr = &File{Path: "<stderr>", file: os.Stderr, writer: os.Stderr, std: true}

	errClosedFile = errors.New("attempt to use a closed file")
)

const (
	opRead  = "read"
	opWrite = "write"
	seekCur = "cur"
)

// PopenCommand creates a platform independent exec.Cmd.
func PopenCommand(arg string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("C:\\Windows\\system32\\cmd.exe", append([]string{"/c"}, arg)...)
	}
	return exec.Command("/bin/sh", append([]string{"-c"}, arg)...)
}

// POpen starts the command with its output readable from the file in mode "r", or
// its input written by the file in mode "w". Closing the file waits for it.
func POpen(cmdSrc, mode string) (*File, error) {
	cmd := PopenCommand(cmdSrc)
	cmd.Stderr = os.Stderr
	newFile := &File{Path: cmdSrc, cmd: cmd}
	switch mode {
	case "r":
		cmd.Stdin = os.Stdin
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		newFile.reader = bufio.NewReader(stdout)
		newFile.closer = stdout
	case "w":
		cmd.Stdout = os.Stdout
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		newFile.writer = stdin
		newFile.closer = stdin
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return newFile, nil
}

// validFileMode checks a mode for io.open like Lua: one of r, w or a, an optional
// '+' and then only 'b's.
func validFileMode(mode string) bool {
	if mode == "" || !strings.ContainsRune("rwa", rune(mode[0])) {
		return false
	}
	rest := strings.TrimPrefix(mode[1:], "+")
	return strings.Trim(rest, "b") == ""
}

// OpenFile opens a file with a mode accepted by validFileMode.
func OpenFile(path, mode string) (*File, error) {
	plus := strings.Contains(mode, "+")
	var flags int
	switch mode[0] {
	case 'r':
		flags = os.O_RDONLY
	case 'w':
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	case 'a':
		flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}
	if plus {
		flags = flags&^os.O_WRONLY | os.O_RDWR
	}
	file, err := os.OpenFile(path, flags, 0o666)
	if err != nil {
		return nil, err
	}
	return newFile(file, mode[0] == 'r' || plus, mode[0] != 'r' || plus), nil
}

// ToLuaFile converts a *os.File to a *runtime.File to use in the runtime.
func ToLuaFile(file *os.File) *File {
	return newFile(file, true, true)
}

func newFile(file *os.File, readable, writable bool) *File {
	lfile := &File{Path: file.Name(), file: file, closer: file}
	if readable {
		lfile.reader = bufio.NewReader(file)
	}
	if writable {
		lfile.writer = file
	}
	return lfile
}

// CreateTmpFile creates a temporary file that is removed when it is closed.
func CreateTmpFile() (*File, error) {
	file, err := os.CreateTemp("", "")
	if err != nil {
		return nil, err
	}
	lfile := ToLuaFile(file)
	lfile.removeOnClose = true
	return lfile, nil
}

func (f *File) String() string {
	if f.Closed {
		return "file (closed)"
	}
	return fmt.Sprintf("file (%p)", f)
}

// Close closes the file and returns the results of Lua's file:close. Standard
// streams are not closed and a popen file returns the exit status of its command.
func (f *File) Close() []any {
	if f.std {
		return []any{nil, "cannot close standard file"}
	}
	f.Closed = true
	err := f.Flush()
	if f.closer != nil {
		if closeErr := f.closer.Close(); err == nil {
			err = closeErr
		}
	}
	if f.cmd != nil {
		return execResult(f.cmd.Wait())
	} else if f.removeOnClose {
		_ = os.Remove(f.Path)
	}
	if err != nil {
		return fileResult(err)
	}
	return []any{true}
}

// Write writes data, through the write buffer when setvbuf enabled one.
func (f *File) Write(data string) error {
	if f.writer == nil {
		return &fs.PathError{Op: opWrite, Path: f.Path, Err: syscall.EBADF}
	} else if err := f.dropReadBuffer(); err != nil {
		return err
	} else if f.wbuf == nil {
		_, err := io.WriteString(f.writer, data)
		return err
	} else if _, err := f.wbuf.WriteString(data); err != nil {
		return err
	} else if f.lineBuffered && strings.Contains(data, "\n") {
		return f.wbuf.Flush()
	}
	return nil
}

// dropReadBuffer moves the file position back over data read ahead by the reader,
// so a write after a read lands where the reads stopped.
func (f *File) dropReadBuffer() error {
	if f.reader == nil || f.file == nil || f.reader.Buffered() == 0 {
		return nil
	} else if _, err := f.file.Seek(-int64(f.reader.Buffered()), io.SeekCurrent); err != nil {
		return err
	}
	f.reader.Reset(f.file)
	return nil
}

// Flush writes buffered data to the file.
func (f *File) Flush() error {
	if f.wbuf == nil {
		return nil
	}
	return f.wbuf.Flush()
}

// SetVBuf sets the buffering mode of writes: "no", "full" or "line".
func (f *File) SetVBuf(mode string, size int) error {
	if err := f.Flush(); err != nil {
		return err
	}
	f.wbuf, f.lineBuffered = nil, false
	if mode != "no" && f.writer != nil {
		f.wbuf = bufio.NewWriterSize(f.writer, size)
		f.lineBuffered = mode == "line"
	}
	return nil
}

// Seek sets the file position from "set", "cur" or "end" and returns it.
func (f *File) Seek(whence string, offset int64) (int64, error) {
	if err := f.Flush(); err != nil {
		return 0, err
	} else if f.file == nil || f.cmd != nil {
		return 0, &fs.PathError{Op: "seek", Path: f.Path, Err: syscall.ESPIPE}
	}
	from := map[string]int{"set": io.SeekStart, seekCur: io.SeekCurrent, "end": io.SeekEnd}[whence]
	if from == io.SeekCurrent && f.reader != nil {
		offset -= int64(f.reader.Buffered()) // the reader is ahead of the position
	}
	pos, err := f.file.Seek(offset, from)
	if err != nil {
		return 0, err
	}
	if f.reader != nil {
		f.reader.Reset(f.file)
	}
	return pos, nil
}

// Read reads values for the formats like Lua's file:read. Formats are validated
// already: byte counts as int64, or "n", "l", "L" and "a". Reading stops at the
// first format that finds no data, which returns nil.
func (f *File) Read(formats []any) ([]any, error) {
	if f.reader == nil {
		return nil, &fs.PathError{Op: opRead, Path: f.Path, Err: syscall.EBADF}
	} else if err := f.Flush(); err != nil {
		return nil, err
	}
	results := make([]any, 0, len(formats))
	for _, format := range formats {
		val, ok, err := f.readFormat(format)
		if err != nil {
			return nil, err
		} else if !ok {
			return append(results, nil), nil
		}
		results = append(results, val)
	}
	return results, nil
}

func (f *File) readFormat(format any) (any, bool, error) {
	if count, isCount := format.(int64); isCount {
		if count == 0 { // test for end of file
			if _, err := f.reader.Peek(1); errors.Is(err, io.EOF) {
				return nil, false, nil
			} else if err != nil {
				return nil, false, err
			}
			return "", true, nil
		}
		buf := make([]byte, count)
		n, err := io.ReadFull(f.reader, buf)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, false, err
		}
		return string(buf[:n]), n > 0, nil
	}
	switch format.(string) {
	case "n":
		return f.readNumber()
	case "a":
		data, err := io.ReadAll(f.reader)
		return string(data), err == nil, err
	default: // "l" or "L"
		line, err := f.reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, false, err
		} else if line == "" {
			return nil, false, nil
		} else if format == "l" {
			line = strings.TrimSuffix(line, "\n")
		}
		return line, true, nil
	}
}

// readNumber reads a numeral following Lua's l_getn: optional spaces, sign, hex
// prefix, digits, decimal point and exponent, at most 200 characters. It consumes
// the longest prefix that looks like a numeral even when that is not a valid one.
func (f *File) readNumber() (any, bool, error) {
	const maxLen = 200
	var buf []byte
	var readErr error
	invalid := false
	getc := func() int {
		b, err := f.reader.ReadByte()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				readErr = err
			}
			return -1
		}
		return int(b)
	}
	c := getc()
	for c >= 0 && strings.ContainsRune(" \t\n\v\f\r", rune(c)) {
		c = getc()
	}
	next := func() bool {
		if len(buf) >= maxLen {
			invalid = true
			return false
		}
		buf = append(buf, byte(c))
		c = getc()
		return true
	}
	test2 := func(set string) bool {
		return c >= 0 && (byte(c) == set[0] || byte(c) == set[1]) && next()
	}
	readDigits := func(hex bool) int {
		count := 0
		for c >= 0 && isDigitByte(byte(c), hex) && next() {
			count++
		}
		return count
	}

	test2("-+")
	count, hex := 0, false
	if test2("00") {
		if test2("xX") {
			hex = true
		} else {
			count = 1
		}
	}
	count += readDigits(hex)
	if test2("..") {
		count += readDigits(hex)
	}
	if count > 0 && test2(map[bool]string{true: "pP", false: "eE"}[hex]) {
		test2("-+")
		readDigits(false)
	}
	if c >= 0 {
		_ = f.reader.UnreadByte() // give back the look-ahead character
	}
	if readErr != nil {
		return nil, false, readErr
	} else if invalid {
		return nil, false, nil
	}
	num := toNumber(string(buf), 10)
	return num, num != nil, nil
}

func isDigitByte(c byte, hex bool) bool {
	if c >= '0' && c <= '9' {
		return true
	}
	return hex && (c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F')
}

// fileResult returns the failure results of Lua's io functions: nil, a message
// and an error number.
func fileResult(err error) []any {
	msg := err.Error()
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		msg = fmt.Sprintf("%s: %s", pathErr.Path, pathErr.Err.Error())
	} else if linkErr, ok := errors.AsType[*os.LinkError](err); ok {
		msg = fmt.Sprintf("%s: %s", linkErr.Old, linkErr.Err.Error())
	}
	var errno int64
	if sysErr, ok := errors.AsType[syscall.Errno](err); ok {
		errno = int64(sysErr)
	}
	return []any{nil, msg, errno}
}

// execResult returns the results of os.execute and closing a popen file: true or
// nil, then "exit" or "signal", and the exit code or signal number.
func execResult(err error) []any {
	if err == nil {
		return []any{true, "exit", int64(0)}
	}
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		return []any{nil, "exit", int64(1)}
	}
	if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return []any{nil, "signal", int64(status.Signal())}
	}
	return []any{nil, "exit", int64(exitErr.ExitCode())}
}
