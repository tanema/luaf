package parse

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/tanema/luaf/internal/bytecode"
	"github.com/tanema/luaf/internal/conf"
	"github.com/tanema/luaf/internal/types"
)

const _ENVName = "_ENV"

const (
	breakLabel    = string(tokenBreak)
	continueLabel = string(tokenContinue)
)

type (
	// Upindex captures an upvalue position for fetching them during runtime.
	Upindex struct {
		Name      string
		FromStack bool
		typeDefn  types.Definition
		Index     uint8
		attrConst bool
		attrClose bool
		lvar      *Local
	}
	// Local is a local variable refence.
	Local struct {
		name      string
		upvalRef  bool
		attrConst bool
		attrClose bool
		typeDefn  types.Definition
		register  uint8
		startPC   int
		endPC     int
		vararg    bool
		LineInfo
	}
	labelEntry struct {
		token  *token
		label  string
		pc     int
		locals uint8 // len(fn.Locals) when the label was defined
	}
	blockScope struct {
		labels map[string]labelEntry
		locals uint8 // len(fn.Locals) when the block was entered
		decls  int   // len(fn.decls) when the block was entered
		isLoop bool
	}
	// varDecl is a declaration without a register that only changes how names
	// resolve. It is either a global declaration, where an empty name is the
	// collective declaration global *, or a local constant folded at compile time.
	varDecl struct {
		value     expression // the folded value of a local constant, nil for globals
		name      string
		locals    uint8 // len(fn.Locals) when declared, later locals shadow it
		attrConst bool
	}
	// globalDefault tracks how a name that has no declaration resolves. The
	// innermost global declaration decides it: a collective declaration makes
	// it global, a named declaration makes it an error.
	globalDefault struct {
		decl    *varDecl
		decided bool
	}
	gotoEntry struct {
		token  *token
		label  string
		pc     int
		level  int
		locals uint8 // len(fn.Locals) when the goto was defined
		close  bool  // the goto leaves a block with captured locals
	}
	// LineInfo is a shared struct that is used for tracking where the behviour
	// originated from in the sourcecode.
	LineInfo struct {
		Line   int64
		Column int64
	}
	// Reference is a code usage reference to keep track of usages to give insights
	// with the lsp, a formatter, or a linter.
	Reference struct {
		Name string
		LineInfo
		Local *Local
	}
	// FnProto is a construct that captures a function scope that can be called.
	// it is not always a function, even the main scope of a file outside of a function
	// is a FnProto.
	FnProto struct {
		prev  *FnProto // parent FnProto or scope
		gotos map[string][]gotoEntry

		Name           string
		Filename       string
		Locals         []*Local // name mapped to stack index of where the local was loaded
		AllLocals      []*Local // every local ever declared, including ones whose scope has closed
		blocks         []blockScope
		decls          []varDecl
		Constants      []any      // constant values to be loaded into the stack
		UpIndexes      []Upindex  // name mapped to upindex
		ByteCodes      []uint32   // bytecode for this function
		FnTable        []*FnProto // indexes of functions in constants
		LineTrace      []LineInfo
		References     []Reference
		HasNamedVararg bool

		defn     *types.Function
		typeDefs map[string]types.Definition

		LineInfo
		Arity        int64 // parameter count
		MaxStackSize int64
		// parsing only data
		stackPointer uint8 // stack pointer
	}
)

const fnProtoTemplate = `{{.Name}} <{{.Filename}}:{{.Line}}> ({{.ByteCodes | len}} instructions)
{{.Arity}} params, {{.UpIndexes | len}} upvalues,
{{- .Locals}} locals,
{{- .Constants | len}} constants, {{.FnTable | len}} functions
{{- range $i, $code := .ByteCodes}}
	{{$i}}	[{{with $li := index $.LineTrace $i}}{{$li.Line}}{{end}}]	{{$code | bctostr}}; {{$code | codeMeta -}}
{{end}}
{{range .FnTable}}
{{. -}}
{{end}}`

// NewFnProto creates a new FnProto for parsing. It is the result from parsing that
// contains the bytecode and debugging information for if an error happens.
func NewFnProto(
	filename, name string, prev *FnProto, params []*Local, linfo LineInfo,
) *FnProto {
	paramTypes := make([]types.NamedPair, len(params))
	for i, param := range params {
		paramTypes[i] = types.NamedPair{
			Name: param.name,
			Defn: param.typeDefn,
		}
	}
	defn := &types.Function{Params: paramTypes}
	hasNamedVararg := len(params) > 0 && params[len(params)-1].vararg
	arity := int64(len(params))
	if hasNamedVararg {
		arity--
	}
	for i, p := range params {
		p.register = uint8(i)
		p.startPC = 0
		p.endPC = -1
	}
	return &FnProto{
		Filename:       filename,
		Name:           name,
		LineInfo:       linfo,
		prev:           prev,
		Arity:          arity,
		stackPointer:   uint8(len(params)),
		Locals:         params,
		AllLocals:      append([]*Local{}, params...),
		HasNamedVararg: hasNamedVararg,
		gotos:          map[string][]gotoEntry{},
		defn:           defn,
		typeDefs:       map[string]types.Definition{},
	}
}

func newRootFn() *FnProto {
	params := []*Local{{name: _ENVName, typeDefn: types.NewTable()}}
	typeDefs := map[string]types.Definition{}
	maps.Copy(typeDefs, types.DefaultDefns)
	return &FnProto{
		Name:         "env",
		Arity:        int64(len(params)),
		stackPointer: uint8(len(params)),
		Locals:       params,
		defn: &types.Function{
			Params: []types.NamedPair{{Name: _ENVName, Defn: types.NewTable()}},
			Return: []types.Definition{types.Any},
		},
		typeDefs: typeDefs,
	}
}

// NewEmptyFnProto creates a new fnproto without any parsing. This is mainly used
// by the runtime package for running a repl.
func NewEmptyFnProto(name string, rootFn *FnProto) *FnProto {
	if rootFn == nil {
		rootFn = newRootFn()
	}
	return NewFnProto(
		name,
		"main",
		rootFn,
		[]*Local{},
		LineInfo{},
	)
}

// NewFnProtoFrom creates a new FnProto from another, used for repl.
func NewFnProtoFrom(fn *FnProto) *FnProto {
	return &FnProto{
		Filename:     fn.Filename,
		Name:         fn.Name,
		LineInfo:     fn.LineInfo,
		prev:         fn.prev,
		Arity:        fn.Arity,
		Locals:       fn.Locals,
		Constants:    fn.Constants,
		FnTable:      fn.FnTable,
		UpIndexes:    fn.UpIndexes,
		stackPointer: fn.stackPointer,
		defn:         fn.defn,
		typeDefs:     map[string]types.Definition{},
	}
}

// Name returns the local's name.
func (l *Local) Name() string { return l.name }

// needsClose is true when leaving the local's scope requires a CLOSE, either to
// close upvalues that captured it or to call its __close metamethod.
func (l *Local) needsClose() bool { return l.upvalRef || l.attrClose }

func (fn *FnProto) addFn(newfn *FnProto) uint16 {
	fn.FnTable = append(fn.FnTable, newfn)
	return uint16(len(fn.FnTable) - 1)
}

func (fn *FnProto) addLocal(p *Parser, lcl *Local) error {
	if len(fn.Locals) == p.config.MaxLocals {
		return errors.New("too many local variables")
	}
	lcl.register = uint8(len(fn.Locals))
	lcl.startPC = len(fn.ByteCodes)
	lcl.endPC = -1
	fn.Locals = append(fn.Locals, lcl)
	fn.AllLocals = append(fn.AllLocals, lcl)
	fn.stackPointer = uint8(len(fn.Locals))
	return nil
}

func (fn *FnProto) addConst(p *Parser, val any) (uint16, error) {
	if idx := slices.IndexFunc(fn.Constants, func(k any) bool { return sameConst(k, val) }); idx >= 0 {
		return uint16(idx), nil
	}
	if len(fn.Constants) == p.config.MaxConst {
		return 0, fmt.Errorf("constant overflow while adding %v", val)
	}
	if s, ok := val.(string); ok {
		if p.strings == nil {
			p.strings = map[string]string{}
		}
		if interned, found := p.strings[s]; found {
			val = interned
		} else {
			p.strings[s] = s
		}
	}
	fn.Constants = append(fn.Constants, val)
	return uint16(len(fn.Constants) - 1), nil
}

// sameConst compares floats by their bits so that 0.0 and -0.0 stay separate
// constants.
func sameConst(a, b any) bool {
	af, aIsFloat := a.(float64)
	bf, bIsFloat := b.(float64)
	if aIsFloat && bIsFloat {
		return math.Float64bits(af) == math.Float64bits(bf)
	}
	return a == b
}

func (fn *FnProto) addType(name string, defn types.Definition, local bool) error {
	if _, found := fn.typeDefs[name]; found {
		return fmt.Errorf("type %s already defined", name)
	} else if !local && fn.prev != nil {
		return fn.prev.addType(name, defn, local)
	}
	fn.typeDefs[name] = defn
	return nil
}

func (fn *FnProto) resolveType(name string) (types.Definition, error) {
	if defn, found := fn.typeDefs[name]; found {
		return defn, nil
	} else if fn.prev != nil {
		return fn.prev.resolveType(name)
	}
	return nil, fmt.Errorf("unknown type definition %s", name)
}

// LocalNameAt returns the name of the local variable occupying the given
// register at the given bytecode pc, if any.
func (fn *FnProto) LocalNameAt(register uint8, pc int) (string, bool) {
	for _, lcl := range fn.AllLocals {
		if lcl.register != register || lcl.name == "" || pc < lcl.startPC {
			continue
		}
		if lcl.endPC != -1 && pc >= lcl.endPC {
			continue
		}
		return lcl.name, true
	}
	return "", false
}

// GetConst gets a constant from predefined constants in the fn.
func (fn *FnProto) GetConst(idx int64) any {
	if idx < 0 || int(idx) >= len(fn.Constants) {
		return nil
	}
	return fn.Constants[idx]
}

func (fn *FnProto) addUpindex(
	p *Parser, name string, index uint8, stack bool, defn types.Definition, attrConst, attrClose bool, lvar *Local,
) error {
	if len(fn.UpIndexes) == p.config.MaxUpvalues {
		return errors.New("too many upvalues")
	}
	fn.UpIndexes = append(fn.UpIndexes, Upindex{
		FromStack: stack,
		Name:      name,
		Index:     index,
		typeDefn:  defn,
		attrConst: attrConst,
		lvar:      lvar,
		attrClose: attrClose,
	})
	return nil
}

func (fn *FnProto) enterBlock(isLoop bool) {
	fn.blocks = append(fn.blocks, blockScope{
		labels: map[string]labelEntry{},
		locals: uint8(len(fn.Locals)),
		decls:  len(fn.decls),
		isLoop: isLoop,
	})
}

func (fn *FnProto) declareGlobal(name string, attrConst bool) {
	fn.decls = append(fn.decls, varDecl{name: name, locals: uint8(len(fn.Locals)), attrConst: attrConst})
}

func (fn *FnProto) declareConst(name string, value expression) {
	fn.decls = append(fn.decls, varDecl{name: name, locals: uint8(len(fn.Locals)), attrConst: true, value: value})
}

// searchDecl looks for a declaration of name that is not shadowed by the local
// at index lcl (-1 when there is none), and records the innermost global
// declaration that decides how undeclared names resolve in dflt.
func (fn *FnProto) searchDecl(name string, lcl int, dflt *globalDefault) *varDecl {
	for i := len(fn.decls) - 1; i >= 0; i-- {
		decl := &fn.decls[i]
		if lcl >= int(decl.locals) {
			return nil
		} else if decl.name == name {
			return decl
		} else if decl.value == nil && !dflt.decided {
			dflt.decided = true
			if decl.name == "" {
				dflt.decl = decl
			}
		}
	}
	return nil
}

func (fn *FnProto) leaveblock(p *Parser) {
	from := fn.block().locals
	hasUpvalRef := false
	for _, local := range fn.Locals[from:] {
		local.endPC = len(fn.ByteCodes)
		if local.needsClose() {
			hasUpvalRef = true
		}
	}

	if hasUpvalRef {
		fn.code(bytecode.IAB(bytecode.CLOSE, from, 0), p.lastTokenInfo)
	}

	fn.Locals = fn.Locals[:from:from]
	fn.stackPointer = from
	fn.decls = fn.decls[:fn.block().decls]
	level := len(fn.blocks) - 1
	fn.blocks = fn.blocks[:level]
	for name, gotos := range fn.gotos {
		for i := range gotos {
			if gotos[i].level == level {
				gotos[i].level--
				gotos[i].locals = min(gotos[i].locals, from)
				gotos[i].close = gotos[i].close || hasUpvalRef
			}
		}
		fn.gotos[name] = gotos
	}
}

func (fn *FnProto) block() *blockScope {
	return &fn.blocks[len(fn.blocks)-1]
}

func (fn *FnProto) inLoop() bool {
	return slices.ContainsFunc(fn.blocks, func(b blockScope) bool { return b.isLoop })
}

func (fn *FnProto) findLabel(label string) *labelEntry {
	for _, blk := range slices.Backward(fn.blocks) {
		if entry, found := blk.labels[label]; found {
			return &entry
		}
	}
	return nil
}

func (fn *FnProto) checkGotos(p *Parser) error {
	if len(fn.gotos) > 0 {
		for label := range fn.gotos {
			for _, entry := range fn.gotos[label] {
				return p.parseErr(entry.token, fmt.Errorf("no visible label '%s' for <goto>", entry.label))
			}
		}
	}
	return nil
}

// finalize is the final step that does the following:
// - ensures that the function ends with a return statement (simplifies VM).
// - validates that all gotos have a destination.
// future:
// - optimizes the generated bytecode.
//   - JMP threading: unconditional jumps are folded.
//   - Null op: usesless loads and/or math operations that do nothing like multiplication by 1
//   - Specialize Ops Add -> AddI
//   - Duplicate load values, LoadI 0, 1, LOADI 1, 1, ADD 0, 0, 1 => LoadI 0, 1, ADD 0, 0, 0
func (fn *FnProto) finalize(p *Parser) error {
	// always emitted, even after a return, because jumps can target the end of the function.
	p.code(fn, bytecode.Return(0, 0))

	for _, lcl := range fn.AllLocals {
		if lcl.endPC == -1 {
			lcl.endPC = len(fn.ByteCodes)
		}
	}

	params := fn.Arity
	if fn.HasNamedVararg {
		params++
	}
	fn.MaxStackSize = max(bytecode.StackSize(fn.ByteCodes), params)

	return fn.checkGotos(p)
}

func (fn *FnProto) code(op uint32, linfo LineInfo) int {
	fn.ByteCodes = append(fn.ByteCodes, op)
	fn.LineTrace = append(fn.LineTrace, linfo)
	return len(fn.ByteCodes) - 1
}

func (fn *FnProto) String() string {
	var buf bytes.Buffer
	tmpl := template.New("fnproto")
	tmpl.Funcs(map[string]any{
		"bctostr": func(op uint32) string {
			return bytecode.ToString(op)
		},
		"codeMeta": func(op uint32) string {
			switch bytecode.GetOp(op) {
			case bytecode.NEWTABLE:
				return fmt.Sprintf("\tindexed: %d, keyed: %d", bytecode.GetvB(op), bytecode.GetvC(op))
			case bytecode.LOADK, bytecode.LOADKX:
				return fmt.Sprintf("\tconstant: %q", toString(fn.GetConst(bytecode.GetBx(op))))
			case bytecode.LOADI:
				return fmt.Sprintf("\tconstant: %v", bytecode.GetsBx(op))
			case bytecode.LOADF:
				return fmt.Sprintf("\tconstant: %v.0", bytecode.GetsBx(op))
			case bytecode.CALL:
				return fmt.Sprintf("\t%s params, %s returns", optionVariable(bytecode.GetB(op)), optionVariable(bytecode.GetC(op)))
			case bytecode.CLOSURE:
				return "\t" + fn.FnTable[bytecode.GetBx(op)].Name
			case bytecode.TAILCALL:
				return fmt.Sprintf("\t%s params, variable returns", optionVariable(bytecode.GetB(op)))
			case bytecode.RETURN:
				return fmt.Sprintf("\t%s return values", optionVariable(bytecode.GetB(op)))
			case bytecode.VARARG:
				return fmt.Sprintf("\t%s values", optionVariable(bytecode.GetB(op)))
			case bytecode.SETLIST:
				return fmt.Sprintf("\t%s values in from stack index %v", optionVariable(bytecode.GetvB(op)), bytecode.GetvC(op))
			}
			if bytecode.Kind(op) == bytecode.TypeABC {
				b := bytecode.GetB(op)
				c := bytecode.GetC(op)
				out := []string{}
				if inst := bytecode.GetOp(op); (inst == bytecode.GETTABUP || inst == bytecode.SETTABUP) && b == 0 {
					out = append(out, _ENVName)
				}
				if bytecode.GetK(op) {
					switch bytecode.GetOp(op) {
					case bytecode.SELF, bytecode.GETTABLE, bytecode.GETTABUP, bytecode.SETTABLE,
						bytecode.SETTABUP, bytecode.SETI, bytecode.SETFIELD:
						out = append(out, fmt.Sprintf(`"%v"`, toString(fn.GetConst(c))))
					case bytecode.NOT, bytecode.LEN:
						out = append(out, fmt.Sprintf(`"%v"`, toString(fn.GetConst(b))))
					}
				}
				return "\t" + strings.Join(out, " ")
			}
			return ""
		},
	})
	tmpl = template.Must(tmpl.Parse(fnProtoTemplate))
	data := struct {
		*FnProto
		Locals int
	}{
		FnProto: fn,
		Locals:  len(fn.Locals),
	}

	if err := tmpl.Execute(&buf, data); err != nil {
		panic(err)
	}
	return buf.String()
}

func optionVariable(param int64) string {
	narg := (param - 1)
	if narg < 0 {
		return "all"
	}
	return strconv.FormatInt(narg, 10)
}

// Dump will serialize fnproto data into a byte array for writing out to a file.
func (fn *FnProto) Dump(_ bool) ([]byte, error) {
	var end binary.ByteOrder = binary.NativeEndian
	buf := []byte{}
	return buf, anyerr([]error{
		dumpHeader(&buf, end),
		dumpFn(&buf, end, fn, map[string]int64{}),
	})
}

func hasLuaBinPrefix(src io.ReadSeeker) bool {
	prefix := make([]byte, 256)
	n, err := src.Read(prefix)
	if _, seekErr := src.Seek(0, io.SeekStart); seekErr != nil {
		return false
	} else if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	return strings.HasPrefix(string(prefix[:n]), conf.LUASIGNATURE)
}

// UndumpFnProto will deserialize fnproto data into a new fnproto ready for interpreting.
func UndumpFnProto(buf io.Reader) (*FnProto, error) {
	var end binary.ByteOrder = binary.NativeEndian
	fn := &FnProto{}
	return fn, anyerr([]error{
		undumpHeader(buf, end),
		undumpFn(buf, end, fn, &[]string{}),
	})
}

func dumpHeader(buf *[]byte, end binary.ByteOrder) error {
	return anyerr([]error{
		dump(buf, end, []byte(conf.LUASIGNATURE)), // raw so a chunk starts with it
		dump(buf, end, conf.LUAVERSION),
		dump(buf, end, int8(conf.LUAFORMAT)),
	})
}

func undumpHeader(buf io.Reader, end binary.ByteOrder) error {
	var version string
	var format int8
	signature := make([]byte, len(conf.LUASIGNATURE))
	if err := anyerr([]error{
		undump(buf, end, signature),
		undump(buf, end, &version),
		undump(buf, end, &format),
	}); err != nil {
		return err
	}
	if string(signature) != conf.LUASIGNATURE {
		return errors.New("invalid signature")
	} else if version != conf.LUAVERSION {
		return fmt.Errorf("unsupported version, current %v, found %v", conf.LUAVERSION, version)
	} else if format != conf.LUAFORMAT {
		return fmt.Errorf("unsupported format, current %v, found %v", conf.LUAFORMAT, format)
	}
	return nil
}

// dumpFn writes a function and its nested functions. strs holds the index of
// every string constant written so far so that a repeated string is written as
// a reference to the first one instead of again.
func dumpFn(buf *[]byte, end binary.ByteOrder, fn *FnProto, strs map[string]int64) error {
	return anyerr([]error{
		dump(buf, end, fn.Line),
		dump(buf, end, fn.Arity),
		dump(buf, end, fn.MaxStackSize),
		dump(buf, end, fn.HasNamedVararg),
		dumpByteCodes(buf, end, fn),
		dumpConstants(buf, end, fn, strs),
		dumpUpvals(buf, end, fn),
		dumpFnTable(buf, end, fn, strs),
	})
}

func undumpFn(buf io.Reader, end binary.ByteOrder, fn *FnProto, strs *[]string) error {
	return anyerr([]error{
		undump(buf, end, &fn.Line),
		undump(buf, end, &fn.Arity),
		undump(buf, end, &fn.MaxStackSize),
		undump(buf, end, &fn.HasNamedVararg),
		undumpByteCodes(buf, end, fn),
		undumpConstants(buf, end, fn, strs),
		undumpUpvals(buf, end, fn),
		undumpFnTable(buf, end, fn, strs),
	})
}

func dumpByteCodes(buf *[]byte, end binary.ByteOrder, fn *FnProto) error {
	if err := dump(buf, end, int64(len(fn.ByteCodes))); err != nil {
		return fmt.Errorf("dumpByteCodes: %w", err)
	}
	for _, code := range fn.ByteCodes {
		if err := dump(buf, end, code); err != nil {
			return err
		}
	}
	return nil
}

func undumpByteCodes(buf io.Reader, end binary.ByteOrder, fn *FnProto) error {
	size, err := undumpSize(buf, end)
	if err != nil {
		return fmt.Errorf("undumpByteCodes: %w", err)
	}
	fn.ByteCodes = make([]uint32, size)
	for i := range size {
		var code uint32
		if err := undump(buf, end, &code); err != nil {
			return err
		}
		fn.ByteCodes[i] = code
	}
	return nil
}

func dumpConstants(buf *[]byte, end binary.ByteOrder, fn *FnProto, strs map[string]int64) error {
	if err := dump(buf, end, int64(len(fn.Constants))); err != nil {
		return fmt.Errorf("dumpConstants: %w", err)
	}
	for _, konst := range fn.Constants {
		switch tkonst := konst.(type) {
		case string:
			if idx, saved := strs[tkonst]; saved {
				if err := anyerr([]error{dump(buf, end, 'r'), dump(buf, end, idx)}); err != nil {
					return err
				}
				continue
			}
			strs[tkonst] = int64(len(strs))
			if err := dump(buf, end, 's'); err != nil {
				return err
			}
		case float64:
			if err := dump(buf, end, 'f'); err != nil {
				return err
			}
		case int64:
			if err := dump(buf, end, 'i'); err != nil {
				return err
			}
		}
		if err := dump(buf, end, konst); err != nil {
			return err
		}
	}
	return nil
}

func undumpConstants(buf io.Reader, end binary.ByteOrder, fn *FnProto, strs *[]string) error {
	size, err := undumpSize(buf, end)
	if err != nil {
		return fmt.Errorf("undumpConstants: %w", err)
	}
	fn.Constants = make([]any, size)
	for i := range size {
		var kind rune
		if err := undump(buf, end, &kind); err != nil {
			return err
		}
		switch kind {
		case 's':
			var val string
			if err := undump(buf, end, &val); err != nil {
				return err
			}
			*strs = append(*strs, val)
			fn.Constants[i] = val
		case 'r':
			var idx int64
			if err := undump(buf, end, &idx); err != nil {
				return err
			} else if idx < 0 || idx >= int64(len(*strs)) {
				return errors.New("malformed binary chunk")
			}
			fn.Constants[i] = (*strs)[idx]
		case 'f':
			var val float64
			if err := undump(buf, end, &val); err != nil {
				return err
			}
			fn.Constants[i] = val
		case 'i':
			var val int64
			if err := undump(buf, end, &val); err != nil {
				return err
			}
			fn.Constants[i] = val
		}
	}
	return nil
}

func dumpUpvals(buf *[]byte, end binary.ByteOrder, fn *FnProto) error {
	if err := dump(buf, end, int64(len(fn.UpIndexes))); err != nil {
		return fmt.Errorf("dumpUpvals: %w", err)
	}
	for _, index := range fn.UpIndexes {
		if err := anyerr([]error{
			dump(buf, end, index.FromStack),
			dump(buf, end, index.Index),
			dump(buf, end, index.Name),
		}); err != nil {
			return err
		}
	}
	return nil
}

func undumpUpvals(buf io.Reader, end binary.ByteOrder, fn *FnProto) error {
	size, err := undumpSize(buf, end)
	if err != nil {
		return fmt.Errorf("undumpUpvals: %w", err)
	}
	fn.UpIndexes = make([]Upindex, size)
	for i := range size {
		index := Upindex{}
		if err := anyerr([]error{
			undump(buf, end, &index.FromStack),
			undump(buf, end, &index.Index),
			undump(buf, end, &index.Name),
		}); err != nil {
			return err
		}
		fn.UpIndexes[i] = index
	}
	return nil
}

func dumpFnTable(buf *[]byte, end binary.ByteOrder, fn *FnProto, strs map[string]int64) error {
	if err := dump(buf, end, int64(len(fn.FnTable))); err != nil {
		return fmt.Errorf("dumpFnTable: %w", err)
	}
	for _, proto := range fn.FnTable {
		if err := dumpFn(buf, end, proto, strs); err != nil {
			return err
		}
	}
	return nil
}

func undumpFnTable(buf io.Reader, end binary.ByteOrder, fn *FnProto, strs *[]string) error {
	size, err := undumpSize(buf, end)
	if err != nil {
		return fmt.Errorf("undumpFnTable: %w", err)
	}
	fn.FnTable = make([]*FnProto, size)
	for i := range size {
		proto := &FnProto{}
		if err := undumpFn(buf, end, proto, strs); err != nil {
			return err
		}
		fn.FnTable[i] = proto
	}
	return nil
}

func dump(buf *[]byte, end binary.ByteOrder, val any) error {
	var err error
	switch tval := val.(type) {
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64,
		float32, float64, []byte:
		*buf, err = binary.Append(*buf, end, tval)
	case string:
		// length prefixed because strings can contain any byte, including \0
		if *buf, err = binary.Append(*buf, end, int64(len(tval))); err == nil {
			*buf = append(*buf, tval...)
		}
	default:
		return fmt.Errorf("dump: unsupported type %T", val)
	}
	if err != nil {
		return fmt.Errorf("dump: %w", err)
	}
	return nil
}

func undump(buf io.Reader, end binary.ByteOrder, val any) error {
	switch tval := val.(type) {
	case *string:
		size, err := undumpSize(buf, end)
		if err != nil {
			return fmt.Errorf("undump string: %w", err)
		}
		strBuf := make([]byte, size)
		if _, err := io.ReadFull(buf, strBuf); err != nil {
			return fmt.Errorf("undump string: %w", err)
		}
		*tval = string(strBuf)
		return nil
	default:
		if err := binary.Read(buf, end, val); err != nil {
			return fmt.Errorf("undump: %w", err)
		}
		return nil
	}
}

// maxUndumpSize bounds every length read from a binary chunk so a corrupt or
// truncated chunk returns an error instead of allocating absurd amounts of memory.
const maxUndumpSize = 1 << 26

func undumpSize(buf io.Reader, end binary.ByteOrder) (int64, error) {
	var size int64
	if err := binary.Read(buf, end, &size); err != nil {
		return 0, err
	} else if size < 0 || size > maxUndumpSize {
		return 0, errors.New("malformed binary chunk")
	}
	return size, nil
}

func anyerr(errs []error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
