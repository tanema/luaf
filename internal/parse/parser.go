package parse

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tanema/luaf/internal/bytecode"
	"github.com/tanema/luaf/internal/conf"
	"github.com/tanema/luaf/internal/i18n"
	"github.com/tanema/luaf/internal/ldoc"
	"github.com/tanema/luaf/internal/lerrors"
	"github.com/tanema/luaf/internal/types"
)

type (
	// LoadMode are flags to indicate how to load/parse a chunk of data.
	LoadMode uint
	// Parser is the object that will parse a file an be able to return bytecode
	// ready for the VM.
	Parser struct {
		rootfn        *FnProto
		documentation *ldoc.Documentation
		lex           *lexer
		filename      string
		lastTokenInfo LineInfo
		config        conf.Config
		syntaxLevel   int
		references    []Reference
		constRefs     map[expression]string // folded constants by the name they were referenced with
		strings       map[string]string
		inTernaryTrue bool
	}
)

const (
	// ModeText implies that the chunk of text being loaded is plain text.
	ModeText LoadMode = 0b01
	// ModeBinary implies that the chunk of data being loaded is pre parsed binary.
	ModeBinary LoadMode = 0b10
)

func newParser(filename string, src io.Reader, cfg conf.Config) *Parser {
	return &Parser{
		filename: filename,
		config:   cfg,
		rootfn:   newRootFn(),
		lex:      newLexer(filename, src),
	}
}

// Parse will, depending on the LoadMode, parse a text file and return bytecode
// or if the load mode is binary, it will undump an already parsed fnproto. If
// both modes are passed, it will try to figure out which kind of file it is parsing.
func Parse(filename string, src io.ReadSeeker, mode LoadMode, cfg conf.Config) (*FnProto, error) {
	fn, err := parse(filename, src, mode, cfg, nil)
	return fn, err
}

// ParseDoc is similar to Parse but adds documentation generation.
//
//nolint:revive
func ParseDoc(
	filename string, src io.ReadSeeker, mode LoadMode, cfg conf.Config, doc *ldoc.Documentation,
) (*FnProto, error) {
	return parse(filename, src, mode, cfg, doc)
}

func parse(
	filename string, src io.ReadSeeker, mode LoadMode, cfg conf.Config, doc *ldoc.Documentation,
) (*FnProto, error) {
	isBinary := hasLuaBinPrefix(src)
	if isBinary && mode&ModeBinary != ModeBinary {
		return nil, errors.New("attempt to load a binary chunk (mode is 'text')")
	} else if !isBinary && mode&ModeText != ModeText {
		return nil, errors.New("attempt to load a text chunk (mode is 'binary')")
	} else if isBinary {
		fn, err := UndumpFnProto(src)
		return fn, err
	}
	p := newParser(filename, src, cfg)
	p.documentation = doc
	fn := NewEmptyFnProto(filename, p.rootfn)
	if p.documentation != nil {
		p.documentation.AddModule(filename)
	}
	if err := p.chunk(fn); err != nil {
		return nil, err
	} else if err := p.next(tokenEOS); err != nil {
		return nil, err
	}
	fn.References = p.references
	return fn, fn.finalize(p)
}

func (p *Parser) recordRef(tk *token, expr expression) {
	if v, ok := expr.(*exVariable); ok {
		p.references = append(p.references, Reference{Name: tk.StringVal, LineInfo: tk.LineInfo, Local: v.lvar})
	}
}

func (p *Parser) parseErr(tk *token, err error) error {
	return p.fmtErr(tk, lerrors.ParserErr, err)
}

func (p *Parser) typeErr(tk *token, err error) error {
	return p.fmtErr(tk, lerrors.TypeErr, err)
}

func (p *Parser) fmtErr(tk *token, kind lerrors.ErrorKind, err error) error {
	if err == nil {
		return nil
	} else if luaErr, ok := errors.AsType[*lerrors.Error](err); ok {
		return luaErr
	} else if errors.Is(err, io.EOF) {
		return err
	}
	newErr := &lerrors.Error{
		Kind:     kind,
		Filename: p.filename,
		Err:      err,
	}
	if tk != nil {
		newErr.Line = tk.Line
		newErr.Column = tk.Column
	}
	return newErr
}

func (p *Parser) enterLevel() error {
	p.syntaxLevel++
	if p.syntaxLevel > p.config.MaxCalls {
		tk, _ := p.peek()
		return p.parseErr(tk, errors.New("chunk has too many syntax levels"))
	}
	return nil
}

func (p *Parser) leaveLevel() {
	p.syntaxLevel--
}

func (p *Parser) peek() (*token, error) {
	return p.lex.Peek()
}

func (p *Parser) consumeToken(tt ...tokenType) (*token, error) {
	tk, err := p.lex.Next()
	if err != nil {
		return nil, p.parseErr(tk, err)
	} else if !slices.Contains(tt, tk.Kind) {
		if tk.Kind == tokenEOS {
			return nil, p.parseErr(tk, fmt.Errorf("expected %q near %s", tt, tk.near()))
		}
		return nil, p.parseErr(tk, fmt.Errorf("expected %q but consumed %q", tt, tk.Kind))
	}
	p.lastTokenInfo = tk.LineInfo
	return tk, nil
}

func (p *Parser) next(tt ...tokenType) error {
	_, err := p.consumeToken(tt...)
	return err
}

func (p *Parser) checkMatch(closeTT tokenType, closeSym, openSym string, openLine int64) error {
	badTk, peekErr := p.peek()
	if _, err := p.consumeToken(closeTT); err != nil {
		if peekErr != nil || badTk.Line == openLine {
			return p.parseErr(badTk, fmt.Errorf("%s expected", closeSym))
		}
		return p.parseErr(badTk, fmt.Errorf("%s expected (to close %s at line %v)", closeSym, openSym, openLine))
	}
	return nil
}

// case something goes funky.
func (p *Parser) mustnext(tt ...tokenType) *token {
	tk, err := p.consumeToken(tt...)
	if err != nil {
		panic(err)
	}
	return tk
}

func (p *Parser) patchBreaksToHere(fn *FnProto) error {
	return p.createLabel(fn, nil, breakLabel, len(fn.ByteCodes), uint8(len(fn.Locals)))
}

func (p *Parser) patchContinuesToHere(fn *FnProto) error {
	return p.createLabel(fn, nil, continueLabel, len(fn.ByteCodes), fn.block().locals)
}

func (p *Parser) closeIfCaptured(fn *FnProto, from uint8) {
	for _, local := range fn.Locals[from:] {
		if local.needsClose() {
			fn.code(bytecode.IAB(bytecode.CLOSE, from, 0), p.lastTokenInfo)
			return
		}
	}
}

func (p *Parser) chunk(fn *FnProto) error {
	fn.enterBlock(false)
	defer func() {
		fn.blocks = fn.blocks[:len(fn.blocks)-1]
	}()
	return p.statList(fn)
}

// block -> statlist.
func (p *Parser) block(fn *FnProto) error {
	fn.enterBlock(false)
	defer fn.leaveblock(p)
	if err := p.enterLevel(); err != nil {
		return err
	}
	defer p.leaveLevel()
	return p.statList(fn)
}

// statlist -> { stat [';'] }.
func (p *Parser) statList(fn *FnProto) error {
	for {
		// Comments must be skipped before checking blockFollow, not just inside
		// stat(): a comment sitting right before the block's terminator (end,
		// else, ...) would otherwise make blockFollow see a comment token instead
		// of the terminator, causing the loop to wrongly try to parse another
		// statement starting from the terminator once stat() skips the comment.
		if err := p.skipComments(); err != nil {
			return err
		}
		follow, err := p.blockFollow(true)
		if err != nil {
			return err
		} else if follow {
			break
		}
		ptk, err := p.peek()
		if err != nil {
			return err
		} else if ptk.Kind == tokenReturn {
			return p.stat(fn) /* 'return' must be last stat */
		} else if err := p.stat(fn); err != nil {
			return err
		}
	}
	return nil
}

// check if the next token indicates that we are still inside a block or not.
func (p *Parser) blockFollow(withuntil bool) (bool, error) {
	ptk, err := p.peek()
	if err != nil {
		return false, err
	}
	switch ptk.Kind {
	case tokenElse, tokenElseif, tokenEnd, tokenEOS:
		return true, nil
	case tokenUntil:
		return withuntil, nil
	default:
		return false, nil
	}
}

func (p *Parser) stat(fn *FnProto) error {
	fn.stackPointer = uint8(len(fn.Locals))

	if err := p.skipComments(); err != nil {
		return err
	}

	tk, err := p.peek()
	if err != nil {
		return err
	}
	switch tk.Kind {
	case tokenReturn, tokenDo, tokenIf, tokenWhile, tokenFor, tokenRepeat,
		tokenLabel, tokenBreak, tokenContinue, tokenGoto:
		p.discardDoc()
	}
	switch tk.Kind {
	case tokenSemiColon:
		return p.next(tokenSemiColon)
	case tokenLocal:
		return p.localstat(fn, false)
	case tokenConst:
		return p.localstat(fn, true)
	case tokenGlobal:
		return p.globalstat(fn)
	case tokenFunction:
		return p.funcstat(fn)
	case tokenReturn:
		return p.retstat(fn)
	case tokenDo:
		return p.dostat(fn)
	case tokenIf:
		return p.ifstat(fn)
	case tokenWhile:
		return p.whilestat(fn)
	case tokenFor:
		return p.forstat(fn)
	case tokenRepeat:
		return p.repeatstat(fn)
	case tokenLabel:
		return p.labelstat(fn)
	case tokenBreak:
		return p.breakstat(fn)
	case tokenContinue:
		return p.continuestat(fn)
	case tokenGoto:
		return p.gotostat(fn)
	case tokenTypeDef:
		return p.typedefstat(fn, false)
	default:
		tk, err := p.lex.Peek()
		if err != nil {
			return err
		}
		expr, err := p.suffixedexp(fn)
		if err != nil {
			return err
		} else if call, isCall := expr.(*exCall); isCall {
			p.discardDoc()
			_, err := p.discharge(fn, tk, call)
			return err
		} else if tk, err := p.peek(); err != nil {
			return err
		} else if tk.Kind == tokenAssign || tk.Kind == tokenCompoundAssignment ||
			tk.Kind == tokenNe || tk.Kind == tokenComma {
			return p.assignment(fn, expr)
		}
		return p.parseErr(tk, fmt.Errorf("unexpected expression %v", reflect.TypeOf(expr)))
	}
}

func (p *Parser) discardDoc() {
	if p.documentation != nil {
		p.documentation.Discard()
	}
}

func (p *Parser) parseDocTag(tk *token) {
	if !strings.HasPrefix(tk.StringVal, "-") {
		return
	}
	doc := strings.TrimLeft(tk.StringVal, "- ")

	if !strings.HasPrefix(doc, "@") {
		if p.documentation != nil {
			p.documentation.AddTextChunk(doc)
		}
		return
	}

	parts := strings.SplitN(strings.TrimPrefix(doc, "@"), " ", 2)
	var tagName, arguments string
	if len(parts) == 1 {
		tagName = parts[0]
		arguments = ""
	} else if len(parts) > 1 {
		tagName = parts[0]
		arguments = parts[1]
	}

	switch tagName {
	case "locale":
		locale, err := i18n.ParseLocale(arguments)
		if err != nil {
			return
		}
		i18n.SetLocale(locale, i18n.CategoryALL)
		p.config.Locale = locale
	case "diagnostic": // Linting, formatting config
		parts := strings.SplitN(arguments, ":", 2)
		if len(parts) <= 1 {
			return
		}
		names := strings.Split(parts[1], ",")
		for i, name := range names {
			names[i] = strings.TrimSpace(name)
		}
		switch parts[0] {
		case "disable":
		case "enable": //nolint:goconst
		case "disable-next-line":
		case "disable-line":
		}
	case "enable", "disable": // Parser config
		value := tagName == "enable"
		for feature := range strings.SplitSeq(arguments, ",") {
			switch strings.ToLower(strings.TrimSpace(feature)) {
			case "stringarith":
				p.config.StringArith = value
			case "requireonly":
				p.config.RequireOnly = value
			case "readonlyenv":
				p.config.ReadOnlyEnv = value
			case "globals":
				p.config.Globals = value
			case "strict":
				p.config.Strict = value
			}
		}
	default:
		p.docAnnotation(tagName, arguments, tk.LineInfo)
	}
}

func (p *Parser) docAnnotation(tagName, arg string, li LineInfo) {
	if p.documentation == nil {
		return
	}
	switch tagName {
	// Documentation and LSP annotations.
	case "todo":
		p.documentation.AddAnchor("TODO", arg, li.Line, li.Column)
	case "fixme":
		p.documentation.AddAnchor("FIXME", arg, li.Line, li.Column)
	case "warning":
		p.documentation.AddAnchor("WARN", arg, li.Line, li.Column)
	case "module":
		p.documentation.SetModule(arg)
	case "author":
		p.documentation.AddAuthor(arg)
	case "copyright":
		p.documentation.SetCopyright(arg)
	case "license":
		p.documentation.SetLicense(arg)
	case "release":
		p.documentation.SetRelease(arg)
	case "meta":
		p.documentation.SetMeta()
	case "version":
		p.documentation.SetVersion(arg)
	case "generic":
		p.documentation.AddAnchor("WARN", "unimplemented @generic doc tag", li.Line, li.Column)
	case "usage":
		p.documentation.AddUsage(arg)
	case "description":
		p.documentation.AddDesc(arg)
	case "name":
		p.documentation.SetName(arg)
	case "deprecated":
		p.documentation.SetDeprecated()
	case "see", "source":
		p.documentation.AddRef(arg)
	case "public":
		p.documentation.SetScope(ldoc.Public)
	case "package":
		p.documentation.SetScope(ldoc.Package)
	case "private":
		p.documentation.SetScope(ldoc.Private)
	case "protected":
		p.documentation.SetScope(ldoc.Protected)
	case "type":
		p.documentation.AddType(arg)
	case "class":
		p.docClassAnnotation(arg)
	case "enum":
		p.docEnumAnnotation(arg)
	case "table":
		p.documentation.DeclareKind(ldoc.Table, arg)
	case "nodiscard": // Function, Warn about not using return values.
		p.documentation.SetNoDiscard(arg)
	case "async":
		p.documentation.SetAsync()
	case "field":
		p.documentation.AddField(p.docFieldAnnotation(arg))
	case "param":
		p.documentation.AddParam(p.docParamAnnotation(arg))
	case "return":
		p.documentation.AddReturn(p.docReturnAnnotation(arg))
	case "raise":
		p.documentation.AddRaise(arg)
	default:
		p.documentation.AddAnchor("WARN", "unknown or unsupported doc tag @"+tagName, li.Line, li.Column)
	}
}

func (p *Parser) docClassAnnotation(arg string) {
	name, arg, _ := strings.Cut(arg, " ")
	p.documentation.DeclareKind(ldoc.Class, arg)
	p.documentation.SetName(name)
}

func (p *Parser) docEnumAnnotation(arg string) {
	name, arg, _ := strings.Cut(arg, " ")
	p.documentation.DeclareKind(ldoc.Enum, arg)
	p.documentation.SetName(name)
}

// parses field tag in this format
// ---@field [public|protected|private] field_name <type_name> [comment].
func (p *Parser) docFieldAnnotation(arg string) (ldoc.ScopeLevel, string, []string, string) {
	scope, arg := p.docTypeScopeAnnotation(arg)
	name, arg, _ := strings.Cut(arg, " ")
	typeDesc, desc := p.docTypeNameAnnotation(arg)
	return scope, name, typeDesc, desc
}

// ---@param name <type_name> [comment].
func (p *Parser) docParamAnnotation(arg string) (string, []string, string) {
	name, arg, _ := strings.Cut(arg, " ")
	typeDesc, desc := p.docTypeNameAnnotation(arg)
	return name, typeDesc, desc
}

// ---@return type_name name [comment].
func (p *Parser) docReturnAnnotation(arg string) (string, []string, string) {
	typeDesc, arg := p.docTypeNameAnnotation(arg)
	name, desc, _ := strings.Cut(arg, " ")
	return name, typeDesc, desc
}

func (p *Parser) docTypeScopeAnnotation(arg string) (ldoc.ScopeLevel, string) {
	scope := ldoc.Public
	r := regexp.MustCompile(`^(public|private|package|protected)\s+`)
	parts := r.FindStringSubmatch(arg)
	if len(parts) > 0 {
		switch parts[1] {
		case "private":
			scope = ldoc.Private
		case "package":
			scope = ldoc.Package
		case "protected":
			scope = ldoc.Protected
		case "public":
			scope = ldoc.Public
		}
	}
	return scope, r.ReplaceAllString(arg, "")
}

func (p *Parser) docTypeNameAnnotation(arg string) ([]string, string) {
	typeDesc := []string{}
	if strings.Contains(arg, "|") {
		parts := strings.Split(arg, "|")
		typeDesc = append(typeDesc, parts[:len(parts)-1]...)
		arg = parts[len(parts)-1]
	}
	parts := strings.SplitN(arg, " ", 2)
	if len(parts) == 1 {
		return parts, ""
	} else if len(parts) == 2 {
		typeDesc = append(typeDesc, parts[0])
		arg = parts[1]
	}
	return typeDesc, arg
}

// localstat -> local [localfunc | localassign | typedef ].
func (p *Parser) localstat(fn *FnProto, isConst bool) error {
	tk := p.mustnext(tokenLocal, tokenConst)
	ptk, err := p.peek()
	if err != nil {
		return err
	} else if ptk.Kind == tokenFunction {
		return p.localfunc(fn, isConst)
	} else if ptk.Kind == tokenTypeDef {
		return p.typedefstat(fn, true)
	}
	return p.localassign(fn, tk, isConst)
}

// globalstat -> 'global' ( FUNCTION NAME funcbody | [attrib] '*' | attnamelist ['=' explist] ).
func (p *Parser) globalstat(fn *FnProto) error {
	tk := p.mustnext(tokenGlobal)
	if ptk, err := p.peek(); err != nil {
		return err
	} else if ptk.Kind == tokenFunction {
		return p.globalfunc(fn)
	}
	defConst, err := p.globalAttrib(false)
	if err != nil {
		return err
	} else if ptk, err := p.peek(); err != nil {
		return err
	} else if ptk.Kind == tokenMultiply {
		p.mustnext(tokenMultiply)
		fn.declareGlobal("", defConst)
		return nil
	}
	names := []*token{}
	consts := []bool{}
	for {
		ident, err := p.consumeToken(tokenIdentifier)
		if err != nil {
			return err
		}
		attrConst, err := p.globalAttrib(defConst)
		if err != nil {
			return err
		}
		names = append(names, ident)
		consts = append(consts, attrConst)
		if ptk, err := p.peek(); err != nil {
			return err
		} else if ptk.Kind != tokenComma {
			break
		}
		p.mustnext(tokenComma)
	}
	if ptk, err := p.peek(); err != nil {
		return err
	} else if ptk.Kind != tokenAssign {
		for i, name := range names {
			fn.declareGlobal(name.StringVal, consts[i])
		}
		return nil
	}
	p.mustnext(tokenAssign)
	base := fn.stackPointer
	exprs, excess, err := p.explistWant(fn, len(names))
	if err != nil {
		return err
	}
	for i, expr := range exprs {
		if _, err := p.dischargeTo(fn, tk, expr, base+uint8(i)); err != nil {
			return err
		}
	}
	fn.stackPointer = base + uint8(len(names))
	if err := p.dischargeDiscard(fn, tk, excess); err != nil {
		return err
	}
	for i, name := range names {
		fn.declareGlobal(name.StringVal, consts[i])
		dst, err := p.name(fn, name)
		if err != nil {
			return err
		} else if err := p.newIndex(fn, tk, dst.(*exIndex), base+uint8(i)); err != nil {
			return err
		}
	}
	return nil
}

// globalAttrib -> ['<' 'const' '>'], globals have no other attributes.
func (p *Parser) globalAttrib(attrConst bool) (bool, error) {
	tk, err := p.varAttr()
	if err != nil {
		return false, err
	} else if tk == nil {
		return attrConst, nil
	} else if tk.Kind != tokenConst {
		return false, p.parseErr(tk, errors.New("global variables cannot be to-be-closed"))
	}
	return true, nil
}

// globalfunc -> FUNCTION NAME funcbody. The name is declared before the body so
// the function can refer to itself.
func (p *Parser) globalfunc(fn *FnProto) error {
	tk := p.mustnext(tokenFunction)
	ident, err := p.consumeToken(tokenIdentifier)
	if err != nil {
		return err
	}
	fn.declareGlobal(ident.StringVal, false)
	name, err := p.name(fn, ident)
	if err != nil {
		return err
	}
	return p.funcdef(fn, tk, name, false, ident.StringVal)
}

func (p *Parser) varAttr() (*token, error) {
	if ptk, err := p.peek(); err != nil || ptk.Kind != tokenLt {
		return nil, err
	}
	p.mustnext(tokenLt)
	tk, err := p.consumeToken(tokenIdentifier, tokenConst)
	if err != nil {
		return nil, err
	} else if tk.Kind == tokenIdentifier && tk.StringVal != "close" {
		return nil, p.parseErr(tk, fmt.Errorf("unknown attribute '%s'", tk.StringVal))
	}
	return tk, p.next(tokenGt)
}

// localfunc -> FUNCTION NAME parlist funcbody.
func (p *Parser) localfunc(fn *FnProto, isConst bool) error {
	tk := p.mustnext(tokenFunction)
	ifn := uint8(len(fn.Locals))
	name, err := p.consumeToken(tokenIdentifier)
	if err != nil {
		return err
	}
	lcl := &Local{
		name:      name.StringVal,
		typeDefn:  &types.Function{}, // TODO type definition
		attrConst: isConst,
		LineInfo:  name.LineInfo,
	}
	if err = fn.addLocal(p, lcl); err != nil {
		return err
	}
	if p.documentation != nil {
		p.documentation.AddLocalFunc(name.StringVal)
	}

	params, err := p.parlist(fn, tokenOpenParen, tokenCloseParen)
	if err != nil {
		return err
	}

	newFn, err := p.funcbody(fn, name.StringVal, params, name.LineInfo)
	if err != nil {
		return err
	}

	expr := &exClosure{
		fn:       fn.addFn(newFn),
		fnproto:  newFn,
		LineInfo: name.LineInfo,
	}

	_, err = p.dischargeTo(fn, tk, expr, ifn)
	return err
}

// funcstat -> FUNCTION funcname funcbody.
func (p *Parser) funcstat(fn *FnProto) error {
	tk := p.mustnext(tokenFunction)
	name, hasSelf, fullname, err := p.funcname(fn)
	if err != nil {
		return err
	}
	return p.funcdef(fn, tk, name, hasSelf, fullname)
}

// funcdef parses the parameters and body of a function statement and assigns
// the closure to name.
func (p *Parser) funcdef(fn *FnProto, tk *token, name expression, hasSelf bool, fullname string) error {
	if p.documentation != nil {
		p.documentation.AddFunc(fullname, hasSelf)
	}

	params, err := p.parlist(fn, tokenOpenParen, tokenCloseParen)
	if err != nil {
		return err
	}
	if hasSelf {
		// TODO self will have a type def so use it instead of freeform
		params = append([]*Local{{name: "self", typeDefn: types.NewTable()}}, params...)
	}

	newFn, err := p.funcbody(fn, fullname, params, tk.LineInfo)
	if err != nil {
		return err
	}
	closure := &exClosure{
		fn:       fn.addFn(newFn),
		fnproto:  newFn,
		LineInfo: tk.LineInfo,
	}
	icls, err := p.discharge(fn, tk, closure)
	if err != nil {
		return p.parseErr(tk, err)
	}
	return p.assignTo(fn, tk, name, icls, closure)
}

func (p *Parser) assignTo(fn *FnProto, tk *token, dst expression, from uint8, value expression) error {
	valKind := value.inferType()
	switch ex := dst.(type) {
	case *exVariable:
		if p.config.Strict && !ex.typeDefn.Check(valKind) {
			return p.typeErr(tk, fmt.Errorf("expected %s, but received %s", ex.typeDefn, valKind))
		} else if ex.attrConst || ex.attrClose {
			return p.parseErr(tk, fmt.Errorf("attempt to assign to const variable '%v'", ex.name))
		} else if !ex.local {
			fn.code(bytecode.IAB(bytecode.SETUPVAL, from, ex.address), ex.LineInfo)
		} else {
			fn.code(bytecode.IAB(bytecode.MOVE, ex.address, from), ex.LineInfo)
		}
		return nil
	case *exIndex:
		if ex.attrConst {
			return p.parseErr(tk, fmt.Errorf("attempt to assign to const variable '%v'", ex.key.(*exString).val))
		}
		return p.newIndex(fn, tk, ex, from)
	default:
		if name, isConst := p.constRefs[dst]; isConst {
			return p.parseErr(tk, fmt.Errorf("attempt to assign to const variable '%v'", name))
		}
		panic(fmt.Sprintf("unknown expression to assign to %T", dst))
	}
}

func (p *Parser) newIndex(fn *FnProto, tk *token, dst *exIndex, from uint8) error {
	if val, isVal := dst.table.(*exVariable); isVal && !dst.safe {
		ikey, err := p.discharge(fn, tk, dst.key)
		if err != nil {
			return err
		}
		if val.local {
			fn.code(bytecode.IABC(bytecode.SETTABLE, val.address, ikey, from, false), dst.LineInfo)
		} else {
			fn.code(bytecode.IABC(bytecode.SETTABUP, val.address, ikey, from, false), dst.LineInfo)
		}
		return nil
	}
	itable, err := p.discharge(fn, tk, dst.table)
	if err != nil {
		return err
	}
	ijmp := -1
	if dst.safe {
		ijmp = codeJumpIfNil(fn, itable, fn.stackPointer, dst.LineInfo)
	}
	ikey, err := p.discharge(fn, tk, dst.key)
	if err != nil {
		return err
	}
	fn.code(bytecode.IABC(bytecode.SETTABLE, itable, ikey, from, false), dst.LineInfo)
	if dst.safe {
		patchJumpToHere(fn, ijmp)
	}
	return nil
}

// fieldsel     -> ['.' | ':'] NAME.
func (p *Parser) funcname(fn *FnProto) (expression, bool, string, error) {
	ident, err := p.consumeToken(tokenIdentifier)
	if err != nil {
		return nil, false, "", err
	}
	name, err := p.name(fn, ident)
	if err != nil {
		return nil, false, "", err
	}
	p.recordRef(ident, name)
	var fullname strings.Builder
	fullname.WriteString(ident.StringVal)
	for {
		ptk, err := p.peek()
		if err != nil {
			return nil, false, "", err
		}

		switch ptk.Kind {
		case tokenPeriod:
			p.mustnext(tokenPeriod)
			ident, err := p.consumeToken(tokenIdentifier)
			if err != nil {
				return nil, false, "", err
			}
			fmt.Fprintf(&fullname, ".%s", ident.StringVal)
			name = &exIndex{
				table:    name,
				key:      &exString{val: ident.StringVal, LineInfo: ident.LineInfo},
				typeDefn: &types.Function{},
				LineInfo: ident.LineInfo,
			}
		case tokenColon:
			p.mustnext(tokenColon)
			ident, err := p.consumeToken(tokenIdentifier)
			if err != nil {
				return nil, false, "", err
			}
			fmt.Fprintf(&fullname, ":%s", ident.StringVal)
			return &exIndex{
				table:    name,
				key:      &exString{val: ident.StringVal, LineInfo: ident.LineInfo},
				typeDefn: &types.Function{},
				LineInfo: ident.LineInfo,
			}, true, fullname.String(), nil
		default:
			return name, false, fullname.String(), nil
		}
	}
}

// funcbody -> block END.
func (p *Parser) funcbody(parentFn *FnProto, name string, params []*Local, linfo LineInfo) (*FnProto, error) {
	p.discardDoc()

	newFn := NewFnProto(p.filename, name, parentFn, params, linfo)
	inTernaryTrue := p.inTernaryTrue
	p.inTernaryTrue = false
	err := p.block(newFn)
	p.inTernaryTrue = inTernaryTrue
	if err != nil {
		return nil, err
	}
	if err := newFn.finalize(p); err != nil {
		return nil, err
	}
	return newFn, p.next(tokenEnd)
}

// parlist -> '(' [ {NAME ','} (NAME | '...' | '...NAME') ] ')'.
func (p *Parser) parlist(fn *FnProto, openTk, closeTk tokenType) ([]*Local, error) {
	p.mustnext(openTk)
	names := []*Local{}
	ptk, err := p.peek()
	if err != nil {
		return nil, err
	} else if ptk.Kind == closeTk {
		return names, p.next(closeTk)
	}
	ptk, err = p.peek()
	if err != nil {
		return nil, err
	}
	for ptk.Kind == tokenIdentifier {
		name, err := p.consumeToken(tokenIdentifier)
		if err != nil {
			return nil, err
		}

		names = append(names, &Local{name: name.StringVal, typeDefn: types.Any, LineInfo: name.LineInfo})
		ptk, err = p.peek()
		if err != nil {
			return nil, err
		} else if ptk.Kind != tokenComma {
			break
		}
		p.mustnext(tokenComma)

		ptk, err = p.peek()
		if err != nil {
			return nil, err
		}
	}

	ptk, err = p.peek()
	if err != nil {
		return nil, err
	} else if ptk.Kind == tokenDots {
		p.mustnext(tokenDots)
		ptk, err = p.peek()
		if err != nil {
			return nil, err
		}
		if ptk.Kind == tokenIdentifier {
			p.mustnext(tokenIdentifier)
			names = append(names, &Local{name: ptk.StringVal, typeDefn: types.AnyTable, vararg: true, LineInfo: ptk.LineInfo})
		}
	}

	if err = p.next(closeTk); err != nil {
		return nil, err
	}

	ptk, err = p.peek()
	if err != nil {
		return nil, err
	}
	if ptk.Kind == tokenColon {
		// TODO add definitions to FN
		if _, err = p.retlist(fn); err != nil {
			return nil, err
		}
	}

	return names, nil
}

// retlist ":" '(' [ {NAME ','} (NAME | '...') ] ')'.
func (p *Parser) retlist(fn *FnProto) ([]types.Definition, error) {
	p.mustnext(tokenColon)
	ptk, err := p.peek()
	if err != nil {
		return nil, err
	} else if ptk.Kind != tokenOpenParen {
		defn, err := p.simpletype(fn)
		return []types.Definition{defn}, err
	}

	defns := []types.Definition{}
	for {
		defn, err := p.simpletype(fn)
		if err != nil {
			return nil, err
		}
		defns = append(defns, defn)
		if ptk, err := p.peek(); err != nil {
			return nil, err
		} else if ptk.Kind == tokenComma {
			p.mustnext(tokenComma)
		} else {
			break
		}
	}

	return defns, p.next(tokenCloseParen)
}

// retstat -> RETURN [explist] [';'].
func (p *Parser) retstat(fn *FnProto) error {
	tk := p.mustnext(tokenReturn)
	sp0 := fn.stackPointer
	// if we are at the end of block then there are no return vals
	follow, err := p.blockFollow(true)
	if err != nil {
		return err
	} else if follow {
		p.code(fn, bytecode.Return(0, 0))
		return nil
	}

	exprs, err := p.explist(fn)
	if err != nil {
		return err
	}
	if err := p.returnExprs(fn, tk, exprs, sp0); err != nil {
		return err
	}
	// consume any comments after the return because the parse is pretty strict about
	// the return being the end of the block, but comments should be allowed
	return p.skipComments()
}

func (p *Parser) returnExprs(fn *FnProto, tk *token, exprs []expression, sp0 uint8) error {
	lastExpr, err := p.dischargeAllButLast(fn, tk, exprs)
	if err != nil {
		return err
	}
	switch expr := lastExpr.(type) {
	case *exCall:
		if expr.paren {
			break
		}
		// only fn call so true tail call, unless a variable must be closed after it returns
		if len(exprs) == 1 && !slices.ContainsFunc(fn.Locals, func(l *Local) bool { return l.attrClose }) {
			expr.tail = true
			_, err := p.dischargeTo(fn, tk, expr, sp0)
			return err
		}
		// more variables than just the fn so return all
		expr.nret = 0 // all out
		if _, err := p.discharge(fn, tk, expr); err != nil {
			return err
		}
		p.code(fn, bytecode.Return(sp0, -1))
		return nil
	case *exVarArgs:
		if expr.paren {
			break
		}
		expr.want = 0 // all out
		if _, err := p.discharge(fn, tk, expr); err != nil {
			return err
		}
		p.code(fn, bytecode.Return(sp0, -1))
		return nil
	}
	if len(exprs) > p.config.MaxResults {
		return p.parseErr(tk, errors.New("too many returns"))
	}
	if _, err := p.discharge(fn, tk, lastExpr); err != nil {
		return err
	}
	p.code(fn, bytecode.Return(sp0, int8(len(exprs))))
	return nil
}

func (p *Parser) skipComments() error {
	for {
		if ptk, err := p.peek(); err != nil || ptk.Kind != tokenComment {
			return err
		}
		p.parseDocTag(p.mustnext(tokenComment))
	}
}

// dostat -> DO block END.
func (p *Parser) dostat(fn *FnProto) error {
	p.mustnext(tokenDo)
	if err := p.block(fn); err != nil {
		return err
	}
	return p.next(tokenEnd)
}

// ifstat -> IF exp THEN block {ELSEIF exp THEN block} [ELSE block] END.
func (p *Parser) ifstat(fn *FnProto) error {
	jmpTbl := []int{} // index of opcode that jump to the end of the block
	for {
		actingFn := fn
		if ptk, err := p.peek(); err != nil {
			return err
		} else if ptk.Kind != tokenIf && ptk.Kind != tokenElseif {
			break
		}
		tk := p.mustnext(tokenIf, tokenElseif)

		condition, err := p.expression(actingFn)
		if err != nil {
			return err
		} else if err = p.next(tokenThen); err != nil {
			return err
		}

		// TODO if condition is false just skip block and raise no errors
		// idea, if we just substitute `fn` we can parse this code without setting it on the current
		// context and then discard the fn. We need to keep doing this because the if block could
		// have deeply nested if statements, loops etc so we cannot just eat tokens until
		// end

		boolCond, isBool := condition.(*exBool)
		isDeadBranch := isBool && !boolCond.val
		if isDeadBranch {
			actingFn = NewFnProtoFrom(fn)
		}

		falseJmps, err := p.condJump(actingFn, tk, condition, false)
		if err != nil {
			return err
		}
		if err := p.block(actingFn); err != nil {
			return err
		}
		if ptk, err := p.peek(); err != nil {
			return err
		} else if tk := ptk.Kind; (tk == tokenElse || tk == tokenElseif) && !isDeadBranch {
			jmpTbl = append(jmpTbl, p.code(actingFn, bytecode.Jump(0)))
		}
		patchJumpsToHere(actingFn, falseJmps)
	}

	if ptk, err := p.peek(); err != nil {
		return err
	} else if ptk.Kind == tokenElse {
		p.mustnext(tokenElse)
		if err := p.block(fn); err != nil {
			return err
		}
	}

	iend := len(fn.ByteCodes) - 1
	for _, idx := range jmpTbl {
		fn.ByteCodes[idx] = bytecode.Jump(int32(iend - idx))
	}
	return p.next(tokenEnd)
}

// forstat -> FOR (fornum | forlist) END.
func (p *Parser) forstat(fn *FnProto) error {
	tk := p.mustnext(tokenFor)
	name, err := p.consumeToken(tokenIdentifier)
	if err != nil {
		return err
	}
	if ptk, err := p.peek(); err != nil {
		return err
	} else if ptk.Kind == tokenAssign {
		return p.fornum(fn, name)
	} else if ptk.Kind == tokenComma || ptk.Kind == tokenIn {
		return p.forlist(fn, name)
	}
	return p.parseErr(tk, errors.New("malformed for statement"))
}

// fornum -> NAME = exp,exp[,exp] DO.
func (p *Parser) fornum(fn *FnProto, name *token) error {
	tk := p.mustnext(tokenAssign)
	sp0 := fn.stackPointer

	if exprs, err := p.explist(fn); err != nil {
		return err
	} else if len(exprs) < 2 || len(exprs) > 3 {
		return p.parseErr(tk, errors.New("invalid for stat, expected 2-3 expressions"))
	} else if lastExpr, err := p.dischargeAllButLast(fn, tk, exprs); err != nil {
		return err
	} else if _, err := p.discharge(fn, tk, lastExpr); err != nil {
		return err
	} else if len(exprs) == 2 {
		if _, err := p.discharge(fn, tk, &exInteger{val: 1}); err != nil {
			return err
		}
	}

	fn.enterBlock(true)
	defer fn.leaveblock(p)

	// hidden control locals: internal counter, limit, step. These are never
	// resolved by name, the loop variable visible to the body is a fresh copy
	// made each iteration below so closures over it don't observe the counter
	// mutating underneath them.
	if err := fn.addLocal(p, &Local{name: "", typeDefn: types.Number}); err != nil {
		return err
	} else if err := fn.addLocal(p, &Local{name: "", typeDefn: types.Number}); err != nil {
		return err
	} else if err := fn.addLocal(p, &Local{name: "", typeDefn: types.Number}); err != nil {
		return err
	}

	iforPrep := p.code(fn, bytecode.IABx(bytecode.FORPREP, sp0, 0))

	if err := p.next(tokenDo); err != nil {
		return err
	}

	// loop body gets its own scope so the visible loop variable is closed
	// over freshly each iteration instead of sharing one upvalue for the
	// whole loop. The outside block is the breakable one though.
	fn.enterBlock(false)
	// like Lua 5.5 the loop variable is read only
	loopVar := &Local{name: name.StringVal, typeDefn: types.Number, LineInfo: name.LineInfo, attrConst: true}
	if err := fn.addLocal(p, loopVar); err != nil {
		return err
	}
	p.code(fn, bytecode.IAB(bytecode.MOVE, loopVar.register, sp0))
	if err := p.statList(fn); err != nil {
		return err
	}
	if err := p.patchContinuesToHere(fn); err != nil {
		return err
	}
	fn.leaveblock(p)

	if err := p.next(tokenEnd); err != nil {
		return err
	}

	blockSize := int16(len(fn.ByteCodes) - iforPrep - 1)
	p.code(fn, bytecode.IABx(bytecode.FORLOOP, sp0, uint16(blockSize)+1))
	fn.ByteCodes[iforPrep] = bytecode.IABx(bytecode.FORPREP, sp0, uint16(blockSize))
	return p.patchBreaksToHere(fn)
}

// forlist -> NAME {,NAME} IN explist DO.
func (p *Parser) forlist(fn *FnProto, firstName *token) error {
	sp0 := fn.stackPointer

	nameToks := []*token{firstName}
	if ptk, err := p.peek(); err != nil {
		return err
	} else if ptk.Kind == tokenComma {
		for {
			p.mustnext(tokenComma)
			name, err := p.consumeToken(tokenIdentifier)
			if err != nil {
				return err
			}
			nameToks = append(nameToks, name)
			if ptk, err := p.peek(); err != nil {
				return err
			} else if ptk.Kind != tokenComma {
				break
			}
		}
	}
	if err := p.next(tokenIn); err != nil {
		return err
	}
	iterTk, err := p.peek()
	if err != nil {
		return err
	}

	fn.enterBlock(true)
	defer fn.leaveblock(p)

	// hidden locals: iterator function, state, control and a closing value that is
	// closed when the loop ends, like a <close> variable.
	lcl0 := uint8(len(fn.Locals))
	exprs, excess, err := p.explistWant(fn, 4)
	if err != nil {
		return err
	} else if err := fn.addLocal(p, &Local{name: "", typeDefn: &types.Function{}}); err != nil {
		return err
	} else if err := fn.addLocal(p, &Local{name: "", typeDefn: types.NewTable()}); err != nil {
		return err
	} else if err := fn.addLocal(p, &Local{name: "", typeDefn: types.Number}); err != nil {
		return err
	} else if err := fn.addLocal(p, &Local{name: "", typeDefn: types.Any, attrClose: true}); err != nil {
		return err
	}

	for i, expr := range exprs {
		if _, err := p.dischargeTo(fn, firstName, expr, lcl0+uint8(i)); err != nil {
			return err
		}
	}
	if err := p.dischargeDiscard(fn, iterTk, excess); err != nil {
		return err
	}
	p.code(fn, bytecode.IAB(bytecode.TBC, lcl0+3, 0))

	ijmp := p.code(fn, bytecode.Jump(0))
	if err := p.next(tokenDo); err != nil {
		return err
	}

	// loop body gets its own scope so the named loop variables are closed
	// over freshly each iteration instead of sharing one upvalue for the
	// whole loop.
	fn.enterBlock(false)
	for i, name := range nameToks {
		// like Lua 5.5 the first variable, the control variable, is read only
		lcl := &Local{name: name.StringVal, typeDefn: types.Any, LineInfo: name.LineInfo, attrConst: i == 0}
		if err := fn.addLocal(p, lcl); err != nil {
			return err
		}
	}
	if err := p.statList(fn); err != nil {
		return err
	}
	if err := p.patchContinuesToHere(fn); err != nil {
		return err
	}
	fn.leaveblock(p)

	if err := p.next(tokenEnd); err != nil {
		return err
	}

	patchJumpToHere(fn, ijmp)
	fn.code(bytecode.IAsBx(bytecode.TFORCALL, sp0, int16(len(nameToks))), iterTk.LineInfo)
	fn.code(bytecode.IABx(bytecode.TFORLOOP, sp0+1, uint16(len(fn.ByteCodes)-ijmp)), iterTk.LineInfo)
	return p.patchBreaksToHere(fn)
}

func (p *Parser) whilestat(fn *FnProto) error {
	tk := p.mustnext(tokenWhile)

	fn.enterBlock(true)
	defer fn.leaveblock(p)
	if err := p.enterLevel(); err != nil {
		return err
	}
	defer p.leaveLevel()

	istart := int16(len(fn.ByteCodes))
	condition, err := p.expression(fn)
	if err != nil {
		return err
	} else if err = p.next(tokenDo); err != nil {
		return err
	}
	falseJmps, err := p.condJump(fn, tk, condition, false)
	if err != nil {
		return err
	}
	fn.enterBlock(false)
	if err := p.statList(fn); err != nil {
		return err
	}
	if err := p.patchContinuesToHere(fn); err != nil {
		return err
	}
	fn.leaveblock(p)
	if err := p.next(tokenEnd); err != nil {
		return err
	}
	iend := int16(len(fn.ByteCodes))
	p.code(fn, bytecode.Jump(int32(-(iend-istart)-1)))
	patchJumpsToHere(fn, falseJmps)
	return p.patchBreaksToHere(fn)
}

func (p *Parser) repeatstat(fn *FnProto) error {
	tk := p.mustnext(tokenRepeat)

	fn.enterBlock(true)
	defer fn.leaveblock(p)
	if err := p.enterLevel(); err != nil {
		return err
	}
	defer p.leaveLevel()

	istart := len(fn.ByteCodes)
	fn.enterBlock(false)
	if err := p.statList(fn); err != nil {
		return err
	} else if err := p.next(tokenUntil); err != nil {
		return err
	}
	condition, err := p.expression(fn)
	if err != nil {
		return err
	}
	if err := p.patchContinuesToHere(fn); err != nil {
		return err
	}
	from := fn.block().locals
	if slices.ContainsFunc(fn.Locals[from:], (*Local).needsClose) {
		exitJmps, err := p.condJump(fn, tk, condition, true)
		if err != nil {
			return err
		}
		p.code(fn, bytecode.IAB(bytecode.CLOSE, from, 0))
		p.code(fn, bytecode.Jump(-int32(len(fn.ByteCodes)-istart+1)))
		patchJumpsToHere(fn, exitJmps)
	} else {
		backJmps, err := p.condJump(fn, tk, condition, false)
		if err != nil {
			return err
		}
		for _, ijmp := range backJmps {
			patchJumpTo(fn, ijmp, istart)
		}
	}
	fn.leaveblock(p)
	return p.patchBreaksToHere(fn)
}

func (p *Parser) breakstat(fn *FnProto) error {
	breakToken := p.mustnext(tokenBreak)
	if !fn.inLoop() {
		return p.parseErr(breakToken, errors.New("use of a break outside of loop"))
	}
	p.addGoto(fn, breakToken, breakLabel)
	return nil
}

func (p *Parser) continuestat(fn *FnProto) error {
	continueToken := p.mustnext(tokenContinue)
	if !fn.inLoop() {
		return p.parseErr(continueToken, errors.New("use of a continue outside of loop"))
	}
	p.addGoto(fn, continueToken, continueLabel)
	return nil
}

// label -> '::' NAME '::'.
func (p *Parser) labelstat(fn *FnProto) error {
	label := p.mustnext(tokenLabel)
	name := label.StringVal
	icode := len(fn.ByteCodes)
	if err := p.skipNoopStats(fn); err != nil {
		return err
	}
	if entry := fn.findLabel(name); entry != nil {
		return p.parseErr(label, fmt.Errorf("label '%s' already defined on line %v", name, entry.token.Line))
	}
	lastInBlock, err := p.blockFollow(false)
	if err != nil {
		return err
	}
	locals := uint8(len(fn.Locals))
	if lastInBlock {
		locals = fn.block().locals
	}
	return p.createLabel(fn, label, name, icode, locals)
}

// createLabel registers a label in the current block and resolves the pending
// gotos to it. locals is the number of active locals a goto may not jump past.
func (p *Parser) createLabel(fn *FnProto, tk *token, name string, pc int, locals uint8) error {
	level := len(fn.blocks) - 1
	fn.blocks[level].labels[name] = labelEntry{token: tk, label: name, pc: pc, locals: uint8(len(fn.Locals))}
	needsClose := false
	finalGotos := []gotoEntry{}
	for _, entry := range fn.gotos[name] {
		if entry.level != level {
			finalGotos = append(finalGotos, entry)
			continue
		} else if entry.locals < locals {
			return p.parseErr(entry.token, fmt.Errorf(
				"<goto %s> at line %v jumps into the scope of local '%s'",
				name, entry.token.Line, fn.Locals[entry.locals].name,
			))
		}
		fn.ByteCodes[entry.pc] = bytecode.Jump(int32(pc - entry.pc - 1))
		needsClose = needsClose || entry.close
	}
	if len(finalGotos) == 0 {
		delete(fn.gotos, name)
	} else {
		fn.gotos[name] = finalGotos
	}
	if needsClose {
		p.code(fn, bytecode.IAB(bytecode.CLOSE, uint8(len(fn.Locals)), 0))
	}
	return nil
}

// gotostat -> 'goto' NAME.
func (p *Parser) gotostat(fn *FnProto) error {
	tk := p.mustnext(tokenGoto)
	if name, err := p.consumeToken(tokenIdentifier); err != nil {
		return err
	} else if label := fn.findLabel(name.StringVal); label != nil {
		p.closeIfCaptured(fn, label.locals)
		p.code(fn, bytecode.Jump(-int32(len(fn.ByteCodes)-label.pc+1)))
	} else {
		p.addGoto(fn, tk, name.StringVal)
	}
	return nil
}

func (p *Parser) addGoto(fn *FnProto, tk *token, name string) {
	fn.gotos[name] = append(fn.gotos[name], gotoEntry{
		token:  tk,
		label:  name,
		level:  len(fn.blocks) - 1,
		locals: uint8(len(fn.Locals)),
		pc:     p.code(fn, bytecode.Jump(0)),
	})
}

// skipNoopStats parses the ';' and label statements directly after a label so
// the label can tell whether it is the last statement in its block.
func (p *Parser) skipNoopStats(fn *FnProto) error {
	for {
		if err := p.skipComments(); err != nil {
			return err
		}
		tk, err := p.peek()
		if err != nil {
			return err
		} else if tk.Kind != tokenSemiColon && tk.Kind != tokenLabel {
			return nil
		} else if err := p.stat(fn); err != nil {
			return err
		}
	}
}

// <typedef> ::= "type" <name> ("<" <gtypelistwithdefaults> ">")? <type>.
func (p *Parser) typedefstat(fn *FnProto, isLocal bool) error {
	p.discardDoc()
	p.mustnext(tokenTypeDef)
	name := p.mustnext(tokenIdentifier)
	typeDefn, err := p.typestat(fn)
	if err != nil {
		return err
	}
	return fn.addType(name.StringVal, typeDefn, isLocal)
}

// <type> ::= <simpletype> "?"? ("|" <simpletype> "?"?)* | <simpletype> ("&" <simpletype>)*.
func (p *Parser) typestat(fn *FnProto) (types.Definition, error) {
	for {
		stype, err := p.simpletype(fn)
		if err != nil {
			return nil, err
		}
		defn := stype
		tk, err := p.peek()
		if err != nil {
			return nil, err
		} else if tk.Kind == tokenQuestion {
			defn = &types.Union{Defn: []types.Definition{stype, types.Nil}}
			p.mustnext(tokenQuestion)
			tk, err = p.peek()
			if err != nil {
				return nil, err
			}
		}
		switch tk.Kind {
		case tokenBitwiseAnd:
			return p.unionTypeStat(fn, defn)
		case tokenBitwiseOrUnion:
			return p.intersectionTypeStat(fn, defn)
		default:
			return defn, nil
		}
	}
}

func (p *Parser) unionTypeStat(fn *FnProto, defn types.Definition) (types.Definition, error) {
	p.mustnext(tokenBitwiseAnd)
	union := &types.Union{Defn: []types.Definition{defn}}
	for {
		stype, err := p.simpletype(fn)
		if err != nil {
			return nil, err
		}
		union.Defn = append(union.Defn, stype)
		if tk, err := p.peek(); err != nil {
			return nil, err
		} else if tk.Kind != tokenBitwiseAnd {
			return union, nil
		}
	}
}

func (p *Parser) intersectionTypeStat(fn *FnProto, defn types.Definition) (types.Definition, error) {
	p.mustnext(tokenBitwiseOrUnion)
	inter := &types.Intersection{Defn: []types.Definition{defn}}
	for {
		stype, err := p.simpletype(fn)
		if err != nil {
			return nil, err
		}
		inter.Defn = append(inter.Defn, stype)
		if tk, err := p.peek(); err != nil {
			return nil, err
		} else if tk.Kind != tokenBitwiseOrUnion {
			return inter, nil
		}
	}
}

// <simpletype> ::= <name> ("." <name>)* ("<" <typeparamlist> ">") |
// "typeof" "(" <expr> ")" | <tbltype> | <fntype> | "(" <type> ")".
func (p *Parser) simpletype(fn *FnProto) (types.Definition, error) {
	tk, err := p.peek()
	if err != nil {
		return nil, err
	}
	switch tk.Kind {
	case tokenOpenParen:
		p.mustnext(tokenOpenParen)
		defn, err := p.typestat(fn)
		if err != nil {
			return nil, err
		}
		return defn, p.next(tokenCloseParen)
	case tokenOpenCurly:
		return p.tbltypedef(fn)
	case tokenFunction:
		return p.fntypedef(fn)
	case tokenIdentifier:
		tk = p.mustnext(tokenIdentifier)
		if tk.StringVal == "typeof" {
			return p.typeofDefStat(fn)
		}
		// TODO consume namespacing and type params
		return fn.resolveType(tk.StringVal)
	default:
		return nil, p.parseErr(tk, fmt.Errorf("type declaration expected definition found %s", tk))
	}
}

func (p *Parser) typeofDefStat(_ *FnProto) (types.Definition, error) {
	return nil, errors.New("typeof typedef not yet implemented")
}

// "function" <params> ":" <returnTypes>.
func (p *Parser) fntypedef(_ *FnProto) (types.Definition, error) {
	p.mustnext(tokenFunction)
	return &types.Function{}, errors.New("function type not implemented yet")
}

// <tbltype>      ::= "{" "[" <type> "]" | "[" <type> "]" ":" <type> | <proplist> "}"
// <proplist>     ::= <name> ":" <type> (<sep> <proplist>)*.
func (p *Parser) tbltypedef(fn *FnProto) (types.Definition, error) {
	p.mustnext(tokenOpenCurly)
	ptk, err := p.peek()
	if err != nil {
		return nil, err
	}
	switch ptk.Kind {
	case tokenCloseCurly:
		return types.NewTable(), nil
	case tokenIdentifier:
		return p.structTypeDef(fn)
	case tokenOpenBracket:
		return p.tblSubTypeDef(fn)
	default:
		return nil, p.parseErr(ptk, fmt.Errorf("unexpected token %v, while parsing type declaration", ptk.Kind))
	}
}

func (p *Parser) structTypeDef(fn *FnProto) (types.Definition, error) {
	tblDefn := &types.Table{
		Hint:      types.TblStruct,
		FieldDefn: map[string]types.Definition{},
	}
	for {
		tk, err := p.peek()
		if err != nil {
			return nil, err
		} else if tk.Kind == tokenComment {
			p.mustnext(tokenComment)
			continue
		}

		if err := p.next(tokenIdentifier); err != nil {
			return nil, err
		} else if err := p.next(tokenAssign); err != nil {
			return nil, err
		}

		valDefn, err := p.typestat(fn)
		if err != nil {
			return nil, err
		}

		tblDefn.FieldDefn[tk.StringVal] = valDefn

		if tk, err := p.peek(); err != nil {
			return nil, err
		} else if tk.Kind == tokenComma || tk.Kind == tokenSemiColon {
			p.mustnext(tk.Kind)
		} else {
			break
		}
	}
	return tblDefn, p.next(tokenCloseCurly)
}

func (p *Parser) tblSubTypeDef(fn *FnProto) (types.Definition, error) {
	p.mustnext(tokenOpenBracket)
	keyDefn, err := p.typestat(fn)
	if err != nil {
		return nil, err
	} else if err = p.next(tokenCloseBracket); err != nil {
		return nil, err
	}
	if ptk, err := p.peek(); err != nil {
		return nil, err
	} else if ptk.Kind != tokenColon {
		return &types.Table{
			Hint:    types.TblArray,
			KeyDefn: types.Int,
			ValDefn: keyDefn,
		}, nil
	}
	p.mustnext(tokenColon)
	valDefn, err := p.typestat(fn)
	if err != nil {
		return nil, err
	}
	return &types.Table{
		Hint:    types.TblMap,
		KeyDefn: keyDefn,
		ValDefn: valDefn,
	}, p.next(tokenCloseCurly)
}

// localassign supports:
// local  name <attr> = expr
// const  name <attr> = expr
// which allows for locals to be assigned with different attributes.
func (p *Parser) localassign(fn *FnProto, decl *token, isConst bool) error {
	lcl0 := uint8(len(fn.Locals))
	names := []*Local{}

	constAll := isConst
	closeAll := false

	if tk, err := p.varAttr(); err != nil {
		return err
	} else if tk != nil {
		constAll = constAll || tk.Kind == tokenConst
		closeAll = tk.Kind != tokenConst
	}

	for {
		ident, err := p.consumeToken(tokenIdentifier)
		if err != nil {
			return err
		}

		lcl := &Local{
			name:      ident.StringVal,
			typeDefn:  types.Any,
			LineInfo:  ident.LineInfo,
			attrConst: constAll,
			attrClose: closeAll,
		}

		if ptk, err := p.peek(); err != nil {
			return err
		} else if ptk.Kind == tokenColon { // type declaration
			p.mustnext(tokenColon)
			tk, err := p.consumeToken(tokenIdentifier)
			if err != nil {
				return err
			}
			typeDefn, err := fn.resolveType(tk.StringVal)
			if err != nil {
				return err
			}
			lcl.typeDefn = typeDefn
		}

		attrTk, err := p.varAttr()
		if err != nil {
			return err
		} else if attrTk != nil {
			lcl.attrConst = isConst || attrTk.Kind == tokenConst
			lcl.attrClose = attrTk.Kind != tokenConst
		}
		if lcl.attrClose && slices.ContainsFunc(names, func(l *Local) bool { return l.attrClose }) {
			if attrTk == nil {
				attrTk = ident
			}
			return p.parseErr(attrTk, errors.New("multiple to-be-closed variables in local list"))
		}

		names = append(names, lcl)
		// Doc tags really only work with single assignment
		if len(names) == 1 && p.documentation != nil {
			p.documentation.AddLocalVar(lcl.name, lcl.attrConst, lcl.attrClose)
		}
		if ptk, err := p.peek(); err != nil {
			return err
		} else if ptk.Kind != tokenComma {
			break
		}
		p.mustnext(tokenComma)
	}

	if ptk, err := p.peek(); err != nil {
		return err
	} else if ptk.Kind != tokenAssign {
		for _, lcl := range names {
			if err := fn.addLocal(p, lcl); err != nil {
				return err
			}
		}
		_, err := p.dischargeTo(fn, decl, &exNil{num: uint16(len(names) - 1)}, lcl0)
		return err
	}
	p.mustnext(tokenAssign)

	exprs, excess, err := p.explistWant(fn, len(names))
	if err != nil {
		return err
	}
	for i, lcl := range names {
		if i < len(exprs) && lcl.attrConst && !lcl.attrClose && foldConst(exprs[i], LineInfo{}) != nil {
			fn.declareConst(lcl.name, exprs[i])
			continue
		} else if i < len(exprs) {
			if _, err := p.dischargeTo(fn, decl, exprs[i], uint8(len(fn.Locals))); err != nil {
				return err
			}
			// generalize numbers
			defn := exprs[i].inferType()
			if defn == types.Int || defn == types.Float {
				defn = types.Number
			}
			lcl.typeDefn = defn
		}
		if err := fn.addLocal(p, lcl); err != nil {
			return err
		} else if lcl.attrClose {
			p.code(fn, bytecode.IAB(bytecode.TBC, lcl.register, 0))
		}
	}
	return p.dischargeDiscard(fn, decl, excess)
}

// explistWant parses an expression list and returns exactly the first `want`
// expressions, padding with nils if fewer were given. If more were given, the
// extras are returned separately in excess: Lua still evaluates every
// expression in a list even when only the first few values are kept, so the
// caller must discharge kept first and then excess (in that order, to
// preserve left-to-right evaluation) once it knows where each kept value
// belongs; explistWant itself has no target registers to discharge kept into.
func (p *Parser) explistWant(fn *FnProto, want int) ([]expression, []expression, error) {
	exprs, err := p.explist(fn)
	if err != nil {
		return nil, nil, err
	}
	if len(exprs) > want {
		return exprs[:want], exprs[want:], nil
	} else if diff := want - len(exprs); diff > 0 {
		switch expr := exprs[len(exprs)-1].(type) {
		case *exCall:
			if expr.paren {
				exprs = append(exprs, &exNil{num: uint16(diff - 1)})
			} else {
				expr.nret = uint8(diff) + 2
			}
		case *exVarArgs:
			if expr.paren {
				exprs = append(exprs, &exNil{num: uint16(diff - 1)})
			} else {
				expr.want = uint8(diff) + 2
			}
		default:
			exprs = append(exprs, &exNil{num: uint16(diff - 1)})
		}
	}
	return exprs, nil, nil
}

// dischargeDiscard evaluates each expression purely for its side effects,
// e.g. the excess return of explistWant, discarding the resulting value.
func (p *Parser) dischargeDiscard(fn *FnProto, tk *token, exprs []expression) error {
	for _, expr := range exprs {
		if _, err := p.discharge(fn, tk, expr); err != nil {
			return err
		}
	}
	return nil
}

// funcargs -> '(' [ explist ] ')' | constructor | STRING.
func (p *Parser) funcargs(fn *FnProto) ([]expression, error) {
	ptk, err := p.peek()
	if err != nil {
		return nil, err
	}

	switch ptk.Kind {
	case tokenOpenParen:
		p.mustnext(tokenOpenParen)
		if ptk, err := p.peek(); err != nil {
			return nil, err
		} else if ptk.Kind == tokenCloseParen {
			p.mustnext(tokenCloseParen)
			return []expression{}, nil
		}
		exprs, err := p.explist(fn)
		if err != nil {
			return nil, err
		}
		return exprs, p.next(tokenCloseParen)
	case tokenOpenCurly:
		expr, err := p.constructor(fn)
		return []expression{expr}, err
	case tokenString:
		tk := p.mustnext(tokenString)
		return []expression{&exString{LineInfo: tk.LineInfo, val: tk.StringVal}}, nil
	default:
		return nil, p.parseErr(ptk, fmt.Errorf("unexpected token type %v while evaluating function call", ptk.Kind))
	}
}

func exprPath(expr expression) string {
	switch ex := expr.(type) {
	case *exVariable:
		return ex.name
	case *exIndex:
		key, isStr := ex.key.(*exString)
		if !isStr {
			return ""
		}
		switch prefix := exprPath(ex.table); prefix {
		case "":
			return ""
		case _ENVName:
			return key.val
		default:
			if ex.safe {
				return prefix + "?." + key.val
			}
			return prefix + "." + key.val
		}
	}
	return ""
}

// assignment -> suffixedexp { ',' suffixedexp } '=' explist.
func (p *Parser) assignment(fn *FnProto, first expression) error {
	names := []expression{first}
	for {
		ptk, err := p.peek()
		if err != nil {
			return err
		} else if ptk.Kind != tokenComma {
			break
		}
		p.mustnext(tokenComma)
		if len(names) >= p.config.MaxCalls {
			return p.parseErr(ptk, errors.New("too many names in assignment"))
		}
		expr, err := p.suffixedexp(fn)
		if err != nil {
			return err
		}
		names = append(names, expr)
	}
	tk, err := p.consumeToken(tokenAssign, tokenCompoundAssignment, tokenNe)
	if err != nil {
		return err
	}
	if p.documentation != nil {
		name := ""
		if _, isIndex := first.(*exIndex); isIndex && len(names) == 1 {
			name = exprPath(first)
		}
		p.documentation.AddVar(name)
	}
	if tk.Kind == tokenNe {
		tk = &token{Kind: tokenCompoundAssignment, SubKind: tokenBitwiseNotOrXOr, LineInfo: tk.LineInfo}
	}
	isCompoundAssign := tk.Kind == tokenCompoundAssignment
	for _, name := range names {
		if idx, ok := name.(*exIndex); ok && (isCompoundAssign || idx.safe) {
			// operations like t[age] += 1 will normally be expanded to t[age] = t[age] + 1
			// which causes a double index, along with all the extra bytecodes to
			// setup the table and key, so in these cases we hoist it so the index
			// only happens once.
			if err = p.hoistIndexOperands(fn, idx); err != nil {
				return err
			}
		}
	}
	base := fn.stackPointer
	exprs, excess, err := p.assignmentValues(fn, tk, len(names))
	if err != nil {
		return err
	}
	for i, expr := range exprs {
		ijmp := -1
		if idx, isIndex := names[i].(*exIndex); isIndex && idx.safe {
			ijmp = codeJumpIfNil(fn, idx.table.(*exVariable).address, base+uint8(i), idx.LineInfo)
		}
		if isCompoundAssign {
			expr = newInfixExpr(tk.SubKind, names[i], expr, tk.LineInfo)
		}
		if _, err := p.dischargeTo(fn, tk, expr, base+uint8(i)); err != nil {
			return err
		}
		if ijmp >= 0 {
			patchJumpToHere(fn, ijmp)
		}
	}
	fn.stackPointer = base + uint8(len(names))
	if err := p.dischargeDiscard(fn, tk, excess); err != nil {
		return err
	}
	// Pre-evaluate table and key operands of indexed LHS targets to temporary
	// registers. This prevents conflicts when a variable appearing as a table or
	// key in one target is reassigned by an earlier target in the same statement.
	// Lua semantics require all LHS targets to be resolved before any assignment.
	if len(names) > 1 && !isCompoundAssign {
		for _, name := range names {
			idx, ok := name.(*exIndex)
			if !ok {
				continue
			}
			if v, isVar := idx.table.(*exVariable); isVar {
				tmp := fn.stackPointer
				if err := v.discharge(p, fn, tmp); err != nil {
					return err
				}
				fn.stackPointer = tmp + 1
				idx.table = &exVariable{local: true, address: tmp, name: v.name, LineInfo: v.LineInfo}
			}
			if _, isConst := exIsConst(idx.key); !isConst {
				tmp := fn.stackPointer
				if err := idx.key.discharge(p, fn, tmp); err != nil {
					return err
				}
				fn.stackPointer = tmp + 1
				idx.key = &exVariable{local: true, address: tmp, LineInfo: idx.LineInfo}
			}
		}
	}
	for i, name := range names {
		var val expression = &exNil{}
		if i < len(exprs) {
			val = exprs[i]
		}
		if err := p.assignTo(fn, tk, name, base+uint8(i), val); err != nil {
			return err
		}
	}
	return nil
}

func (p *Parser) assignmentValues(fn *FnProto, tk *token, want int) ([]expression, []expression, error) {
	if tk.Kind != tokenCompoundAssignment {
		return p.explistWant(fn, want)
	}
	exprs, err := p.explist(fn)
	if err != nil {
		return nil, nil, err
	} else if len(exprs) < want {
		return nil, nil, p.parseErr(tk, errors.New("compound assignment needs one value per target"))
	}
	return exprs[:want], exprs[want:], nil
}

func (p *Parser) hoistIndexOperands(fn *FnProto, idx *exIndex) error {
	table, err := p.hoistToRegister(fn, idx.table, idx.LineInfo)
	if err != nil {
		return err
	}
	idx.table = table
	if _, isConst := exIsConst(idx.key); isConst {
		return nil
	}
	ijmp := -1
	if idx.safe {
		ijmp = codeJumpIfNil(fn, table.address, fn.stackPointer, idx.LineInfo)
	}
	key, err := p.hoistToRegister(fn, idx.key, idx.LineInfo)
	if err != nil {
		return err
	}
	if ijmp >= 0 {
		patchJumpToHere(fn, ijmp)
	}
	idx.key = key
	return nil
}

func (p *Parser) hoistToRegister(fn *FnProto, expr expression, li LineInfo) (*exVariable, error) {
	tmp := fn.stackPointer
	if err := expr.discharge(p, fn, tmp); err != nil {
		return nil, err
	}
	fn.stackPointer = tmp + 1
	return &exVariable{local: true, address: tmp, LineInfo: li}, nil
}

func (p *Parser) expression(fn *FnProto) (expression, error) {
	inTernaryTrue := p.inTernaryTrue
	p.inTernaryTrue = false
	defer func() { p.inTernaryTrue = inTernaryTrue }()
	return p.condexpr(fn)
}

// condexpr -> expr ['?' condexpr ':' condexpr].
func (p *Parser) condexpr(fn *FnProto) (expression, error) {
	expr, err := p.expr(fn, 0)
	if err != nil {
		return nil, err
	}
	if op, err := p.peek(); err != nil {
		return nil, err
	} else if op.Kind == tokenQuestion {
		return p.ternary(fn, expr)
	}
	return expr, nil
}

// !!!! expr should never be called outside of itself and expression() !!!
// where 'binop' is any binary operator with a priority higher than 'limit'.
func (p *Parser) expr(fn *FnProto, limit int) (expression, error) {
	if err := p.enterLevel(); err != nil {
		return nil, err
	}
	defer p.leaveLevel()
	var desc expression
	if tk, err := p.peek(); err != nil {
		return nil, err
	} else if tk.isUnary() {
		if err = p.next(tk.Kind); err != nil {
			return nil, err
		} else if desc, err = p.expr(fn, unaryPrecedence); err != nil {
			return nil, err
		}
		desc = unaryExpression(tk, desc)
	} else if desc, err = p.simpleexp(fn); err != nil {
		return nil, err
	}
	op, err := p.peek()
	if err != nil {
		return nil, err
	}
	if op.Kind == tokenQuestion {
		return desc, nil
	}
	for op.isBinary() && binaryPrecedence[op.Kind][0] > limit {
		p.mustnext(op.Kind)
		rdesc, err := p.expr(fn, binaryPrecedence[op.Kind][1])
		if err != nil {
			return nil, err
		}
		desc = newInfixExpr(op.Kind, desc, rdesc, op.LineInfo)
		op, err = p.peek()
		if err != nil {
			return nil, err
		}
	}
	return desc, nil
}

func (p *Parser) ternary(fn *FnProto, question expression) (expression, error) {
	tk := p.mustnext(tokenQuestion)
	inTernaryTrue := p.inTernaryTrue
	p.inTernaryTrue = true
	onTrue, err := p.condexpr(fn)
	p.inTernaryTrue = inTernaryTrue
	if err != nil {
		return nil, err
	} else if err := p.next(tokenColon); err != nil {
		return nil, err
	}
	onFalse, err := p.condexpr(fn)
	if err != nil {
		return nil, err
	}
	return &exTernary{
		LineInfo: tk.LineInfo,
		question: question,
		onTrue:   onTrue,
		onFalse:  onFalse,
	}, nil
}

func (p *Parser) dischargeAllButLast(fn *FnProto, tk *token, exprs []expression) (expression, error) {
	for i := range len(exprs) - 1 {
		if _, err := p.discharge(fn, tk, exprs[i]); err != nil {
			return nil, err
		}
	}
	return exprs[len(exprs)-1], nil
}

func (p *Parser) discharge(fn *FnProto, tk *token, exp expression) (uint8, error) {
	return p.dischargeTo(fn, tk, exp, fn.stackPointer)
}

func (p *Parser) dischargeTo(fn *FnProto, tk *token, exp expression, dst uint8) (uint8, error) {
	if dst >= p.config.MaxRegs {
		return dst, p.parseErr(tk, errors.New("too many registers"))
	}
	err := exp.discharge(p, fn, dst)
	fn.stackPointer = dst + 1
	return dst, p.parseErr(tk, err)
}

func (p *Parser) condJump(fn *FnProto, tk *token, exp expression, jumpIf bool) ([]int, error) {
	dst := fn.stackPointer
	if dst >= p.config.MaxRegs {
		return nil, p.parseErr(tk, errors.New("too many registers"))
	}
	jmps, err := codeCondJump(p, fn, exp, dst, jumpIf, tk.LineInfo)
	fn.stackPointer = dst + 1
	return jmps, p.parseErr(tk, err)
}

func (p *Parser) code(fn *FnProto, inst uint32) int {
	return fn.code(inst, p.lastTokenInfo)
}

// simpleexp -> Float | Integer | String | nil | true | false | ... | constructor | FUNCTION body | suffixedexp.
func (p *Parser) simpleexp(fn *FnProto) (expression, error) {
	ptk, err := p.peek()
	if err != nil {
		return nil, err
	}
	switch ptk.Kind {
	case tokenFloat:
		tk := p.mustnext(tokenFloat)
		return &exFloat{LineInfo: tk.LineInfo, val: tk.FloatVal}, nil
	case tokenInteger:
		tk := p.mustnext(tokenInteger)
		return &exInteger{LineInfo: tk.LineInfo, val: tk.IntVal}, nil
	case tokenString:
		tk := p.mustnext(tokenString)
		return &exString{LineInfo: tk.LineInfo, val: tk.StringVal}, nil
	case tokenNil:
		tk := p.mustnext(tokenNil)
		return &exNil{LineInfo: tk.LineInfo}, nil
	case tokenTrue:
		tk := p.mustnext(tokenTrue)
		return &exBool{LineInfo: tk.LineInfo, val: true}, nil
	case tokenFalse:
		tk := p.mustnext(tokenFalse)
		return &exBool{LineInfo: tk.LineInfo, val: false}, nil
	case tokenOpenCurly:
		return p.constructor(fn)
	case tokenFunction:
		tk := p.mustnext(tokenFunction)
		params, err := p.parlist(fn, tokenOpenParen, tokenCloseParen)
		if err != nil {
			return nil, err
		}
		newFn, err := p.funcbody(fn, "", params, tk.LineInfo)
		return &exClosure{
			fn:       fn.addFn(newFn),
			fnproto:  newFn,
			LineInfo: tk.LineInfo,
		}, err
	case tokenBitwiseOrUnion, tokenOr, tokenStabby: // |ident| -> or || ->
		return p.shortFuncStat(fn)
	case tokenIdentifier: // ident ->
		ident := p.mustnext(tokenIdentifier)
		tk, err := p.peek()
		if err != nil {
			return nil, err
		}
		p.lex.back(ident)
		if tk.Kind == tokenStabby {
			return p.shortFuncStat(fn)
		}
		return p.suffixedexp(fn)
	case tokenDots:
		tk := p.mustnext(tokenDots)
		return &exVarArgs{
			LineInfo: tk.LineInfo,
			want:     defaultRetN,
		}, nil
	default:
		return p.suffixedexp(fn)
	}
}

// primaryexp -> NAME | '(' expr ')'.
func (p *Parser) primaryexp(fn *FnProto) (expression, error) {
	tk, err := p.peek()
	if err != nil {
		return nil, err
	}
	switch tk.Kind {
	case tokenOpenParen:
		p.mustnext(tokenOpenParen)
		desc, err := p.expression(fn)
		if err != nil {
			return nil, err
		}
		// a parenthesized call or vararg is always truncated to a single value.
		switch inner := desc.(type) {
		case *exCall:
			inner.paren = true
		case *exVarArgs:
			inner.paren = true
		}
		return desc, p.next(tokenCloseParen)
	case tokenIdentifier:
		ident := p.mustnext(tokenIdentifier)
		expr, err := p.name(fn, ident)
		if err != nil {
			return nil, err
		}
		p.recordRef(ident, expr)
		return expr, nil
	default:
		return nil, p.parseErr(tk, fmt.Errorf("unexpected symbol near %s", tk.near()))
	}
}

func (p *Parser) suffixedexp(fn *FnProto) (expression, error) {
	sp0 := fn.stackPointer
	expr, err := p.primaryexp(fn)
	if err != nil {
		return nil, err
	}
	for {
		ptk, err := p.peek()
		if err != nil {
			return nil, err
		}
		switch ptk.Kind {
		case tokenPeriod:
			p.mustnext(tokenPeriod)
			key, err := p.consumeToken(tokenIdentifier)
			if err != nil {
				return nil, err
			}
			expr = &exIndex{
				table:    expr,
				key:      &exString{val: key.StringVal, LineInfo: key.LineInfo},
				typeDefn: types.Any,
				LineInfo: key.LineInfo,
			}
		case tokenSafeNavigation:
			p.mustnext(tokenSafeNavigation)
			if ntk, err := p.peek(); err != nil {
				return nil, err
			} else if ntk.Kind == tokenColon {
				if expr, err = p.methodcall(fn, expr, true); err != nil {
					return nil, err
				}
				continue
			} else if ntk.Kind == tokenOpenParen {
				args, err := p.funcargs(fn)
				if err != nil {
					return nil, err
				}
				call := newCallExpr(expr, args, false, ntk.LineInfo)
				call.safe = true
				expr = call
				continue
			}
			key, err := p.consumeToken(tokenIdentifier, tokenOpenBracket)
			if err != nil {
				return nil, err
			}
			var keyExpr expression = &exString{val: key.StringVal, LineInfo: key.LineInfo}
			if key.Kind == tokenOpenBracket {
				if keyExpr, err = p.expression(fn); err != nil {
					return nil, err
				} else if err := p.next(tokenCloseBracket); err != nil {
					return nil, err
				}
			}
			expr = &exIndex{
				table:    expr,
				key:      keyExpr,
				safe:     true,
				typeDefn: types.Any,
				LineInfo: key.LineInfo,
			}
		case tokenOpenBracket:
			tk := p.mustnext(tokenOpenBracket)
			key, err := p.expression(fn)
			if err != nil {
				return nil, err
			} else if err := p.next(tokenCloseBracket); err != nil {
				return nil, err
			}
			expr = &exIndex{
				table:    expr,
				key:      key,
				typeDefn: types.Any,
				LineInfo: tk.LineInfo,
			}
		case tokenColon:
			if p.inTernaryTrue {
				fn.stackPointer = sp0
				return expr, nil
			}
			if expr, err = p.methodcall(fn, expr, false); err != nil {
				return nil, err
			}
		case tokenOpenParen, tokenString, tokenOpenCurly:
			tk, err := p.peek()
			if err != nil {
				return nil, err
			}
			args, err := p.funcargs(fn)
			if err != nil {
				return nil, err
			}
			expr = newCallExpr(expr, args, false, tk.LineInfo)
		default:
			fn.stackPointer = sp0
			return expr, nil
		}
	}
}

func (p *Parser) shortFuncStat(fn *FnProto) (expression, error) {
	fnName := "anonymous"

	tk, err := p.peek()
	if err != nil {
		return nil, err
	}

	params := []*Local{}
	switch tk.Kind {
	case tokenOr:
		p.mustnext(tokenOr)
	case tokenBitwiseOrUnion:
		params, err = p.parlist(fn, tokenBitwiseOrUnion, tokenBitwiseOrUnion)
		if err != nil {
			return nil, err
		}
	case tokenIdentifier:
		if err = p.next(tokenIdentifier); err != nil {
			return nil, err
		}
		params = []*Local{{name: tk.StringVal, typeDefn: types.Any, LineInfo: tk.LineInfo}}
	}

	stabby, err := p.consumeToken(tokenStabby)
	if err != nil {
		return nil, err
	}

	ptk, err := p.peek()
	if err != nil {
		return nil, err
	}

	var newFn *FnProto
	if ptk.Kind == tokenDo {
		p.mustnext(tokenDo)
		newFn, err = p.funcbody(fn, fnName, params, ptk.LineInfo)
	} else {
		newFn = NewFnProto(p.filename, fnName, fn, params, stabby.LineInfo)
		newFn.enterBlock(false)
		sp0 := newFn.stackPointer
		expr, err := p.expression(newFn)
		if err != nil {
			return nil, err
		}
		if err := p.returnExprs(newFn, stabby, []expression{expr}, sp0); err != nil {
			return nil, err
		} else if err := newFn.finalize(p); err != nil {
			return nil, err
		}
	}

	return &exClosure{
		fn:       fn.addFn(newFn),
		fnproto:  newFn,
		LineInfo: stabby.LineInfo,
	}, err
}

// methodcall -> ':' NAME ['?.'] funcargs.
func (p *Parser) methodcall(fn *FnProto, obj expression, safeSelf bool) (expression, error) {
	p.mustnext(tokenColon)
	key, err := p.consumeToken(tokenIdentifier)
	if err != nil {
		return nil, err
	}
	safeCall := false
	if ptk, err := p.peek(); err != nil {
		return nil, err
	} else if ptk.Kind == tokenSafeNavigation {
		p.mustnext(tokenSafeNavigation)
		safeCall = true
	}
	args, err := p.funcargs(fn)
	if err != nil {
		return nil, err
	}
	method := &exIndex{
		table:    obj,
		key:      &exString{val: key.StringVal, LineInfo: key.LineInfo},
		safe:     safeSelf,
		typeDefn: &types.Function{},
		LineInfo: key.LineInfo,
	}
	call := newCallExpr(method, args, true, key.LineInfo)
	call.safe = safeCall
	return call, nil
}

// name is a reference to a variable that need resolution to have meaning.
// A name that is not a local or upvalue is a global, it has to be declared once
// a global declaration is in scope, unless that declaration is global *. The
// globals config disables the implicit global * at the start of a chunk.
func (p *Parser) name(fn *FnProto, name *token) (expression, error) {
	dflt := &globalDefault{}
	variable, decl, err := p.resolveVar(fn, name, dflt)
	if err != nil {
		return nil, err
	} else if variable != nil {
		return variable, nil
	} else if decl != nil && decl.value != nil {
		return p.constRef(decl, name.LineInfo), nil
	} else if decl == nil && dflt.decided {
		decl = dflt.decl
	} else if decl == nil && p.config.Globals {
		decl = &varDecl{}
	}
	if decl == nil {
		return nil, p.parseErr(name, fmt.Errorf("variable '%v' not declared", name.StringVal))
	}
	expr, err := p.name(fn, &token{StringVal: "_ENV", LineInfo: name.LineInfo})
	if err != nil {
		return nil, err
	}
	varexpr, isValue := expr.(*exVariable)
	if !isValue {
		panic("did not find _ENV, this should never happen")
	}
	return &exIndex{
		table:     expr,
		key:       &exString{val: name.StringVal, LineInfo: name.LineInfo},
		attrConst: decl.attrConst,
		typeDefn:  varexpr.typeDefn,
		LineInfo:  name.LineInfo,
	}, nil
}

// constRef copies the folded value of a local constant for a reference to it,
// remembering the name so that assigning to it can be reported.
func (p *Parser) constRef(decl *varDecl, linfo LineInfo) expression {
	ref := foldConst(decl.value, linfo)
	if p.constRefs == nil {
		p.constRefs = map[expression]string{}
	}
	p.constRefs[ref] = decl.name
	return ref
}

// resolveVar will recursively look up the stack to find where the variable
// resides in the stack and then build the chain of upvars to have a referece
// to it. If a global declaration is found first, it is returned instead.
func (p *Parser) resolveVar(fn *FnProto, name *token, dflt *globalDefault) (*exVariable, *varDecl, error) {
	if fn == nil {
		return nil, nil, nil
	}
	idx, isLocal := searchLastLocal(fn.Locals, name.StringVal)
	if !isLocal {
		idx = -1
	}

	if decl := fn.searchDecl(name.StringVal, idx, dflt); decl != nil {
		return nil, decl, nil
	} else if isLocal {
		lcl := fn.Locals[idx]
		return &exVariable{
			local:     true,
			name:      name.StringVal,
			address:   uint8(idx),
			lvar:      lcl,
			attrConst: lcl.attrConst,
			attrClose: lcl.attrClose,
			typeDefn:  lcl.typeDefn,
			LineInfo:  name.LineInfo,
		}, nil, nil
	} else if idx := slices.IndexFunc(fn.UpIndexes, func(ui Upindex) bool {
		return ui.Name == name.StringVal
	}); idx >= 0 {
		return &exVariable{
			local:     false,
			name:      name.StringVal,
			address:   uint8(idx),
			lvar:      fn.UpIndexes[idx].lvar,
			typeDefn:  fn.UpIndexes[idx].typeDefn,
			attrConst: fn.UpIndexes[idx].attrConst,
			attrClose: fn.UpIndexes[idx].attrClose,
			LineInfo:  name.LineInfo,
		}, nil, nil
	}

	value, decl, err := p.resolveVar(fn.prev, name, dflt)
	if err != nil || value == nil {
		return nil, decl, err
	} else if value.local {
		value.lvar.upvalRef = true
	}

	err = fn.addUpindex(
		p, name.StringVal, value.address, value.local, value.typeDefn, value.attrConst, value.attrClose, value.lvar,
	)
	if err != nil {
		return nil, nil, err
	}
	return &exVariable{
		local:     false,
		name:      name.StringVal,
		address:   uint8(len(fn.UpIndexes) - 1),
		lvar:      value.lvar,
		typeDefn:  value.typeDefn,
		attrConst: value.attrConst,
		attrClose: value.attrClose,
		LineInfo:  name.LineInfo,
	}, nil, nil
}

// no matter how much of the stack was used up during computation of the expr.
func (p *Parser) explist(fn *FnProto) ([]expression, error) {
	list := []expression{}
	for {
		if err := p.skipComments(); err != nil {
			return nil, err
		}
		expr, err := p.expression(fn)
		if err != nil {
			return nil, err
		}
		list = append(list, expr)
		if err := p.skipComments(); err != nil {
			return nil, err
		}
		if ptk, err := p.peek(); err != nil {
			return nil, err
		} else if ptk.Kind != tokenComma {
			break
		}
		p.mustnext(tokenComma)
	}
	return list, nil
}

// field -> NAME = exp | '['exp']' = exp | exp.
func (p *Parser) constructor(fn *FnProto) (expression, error) {
	expr := &exTable{LineInfo: p.mustnext(tokenOpenCurly).LineInfo}
	for {
		ptk, err := p.peek()
		if err != nil {
			return nil, err
		}
		switch ptk.Kind {
		case tokenCloseCurly:
			// do nothing, because it is an empty table
		case tokenComment:
			p.mustnext(tokenComment)
			continue
		case tokenIdentifier:
			tk := p.mustnext(tokenIdentifier)
			ptk, err := p.peek()
			if err != nil {
				return nil, err
			}
			if ptk.Kind == tokenAssign {
				p.mustnext(tokenAssign)
				val, err := p.expression(fn)
				if err != nil {
					return nil, err
				}
				expr.keys = append(expr.keys, &exString{val: tk.StringVal})
				expr.vals = append(expr.vals, val)
			} else {
				p.lex.back(tk)
				val, err := p.expression(fn)
				if err != nil {
					return nil, err
				}
				expr.array = append(expr.array, val)
			}
		case tokenOpenBracket:
			p.mustnext(tokenOpenBracket)
			key, err := p.expression(fn)
			if err != nil {
				return nil, err
			} else if err := p.next(tokenCloseBracket); err != nil {
				return nil, err
			} else if err := p.next(tokenAssign); err != nil {
				return nil, err
			}
			val, err := p.expression(fn)
			if err != nil {
				return nil, err
			}
			expr.keys = append(expr.keys, key)
			expr.vals = append(expr.vals, val)
		default:
			val, err := p.expression(fn)
			if err != nil {
				return nil, err
			}
			expr.array = append(expr.array, val)
		}
		ptk, err = p.peek()
		if err != nil {
			return nil, err
		}
		if ptk.Kind == tokenComma || ptk.Kind == tokenSemiColon {
			p.mustnext(ptk.Kind)
		} else {
			break
		}
	}
	return expr, p.checkMatch(tokenCloseCurly, "'}'", "'{'", expr.Line)
}

func toString(val any) string {
	switch tin := val.(type) {
	case nil:
		return "nil"
	case string:
		return tin
	case bool:
		return strconv.FormatBool(tin)
	case int64:
		return strconv.FormatInt(tin, 10)
	case float64:
		return fmt.Sprintf("%v", tin)
	default:
		return fmt.Sprintf("Unknown value type: %v", val)
	}
}

func searchLastLocal(locals []*Local, name string) (int, bool) {
	for i, lcl := range slices.Backward(locals) {
		if lcl.name == name {
			return i, true
		}
	}
	return -1, false
}
