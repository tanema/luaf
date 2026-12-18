package runtime

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/tanema/luaf/internal/parse"
)

type (
	baseTypeName string
	subTypeName  string
	object       struct {
		id        uint64
		typeName  baseTypeName
		subType   subTypeName
		iVal      int64
		fVal      float64
		sVal      string
		bVal      bool
		table     *Table
		gofunc    *GoFunc
		closure   *Closure
		userdata  any
		metatable *Table
	}
)

const (
	typeNameNil      baseTypeName = "nil"
	typeNameNumber   baseTypeName = "number"
	typeNameString   baseTypeName = "string"
	typeNameBoolean  baseTypeName = "boolean"
	typeNameTable    baseTypeName = "table"
	typeNameFunction baseTypeName = "function"
	typeNameUserdata baseTypeName = "userdata"
	typeNameThread   baseTypeName = "thread"

	subTypeInt     subTypeName = "integer"
	subTypeFloat   subTypeName = "float"
	subTypeGoFunc  subTypeName = "gofunc"
	subTypeClosure subTypeName = "closure"
)

func (obj *object) reset() {
	obj.id = 0
	obj.typeName = ""
	obj.subType = ""
	obj.iVal = 0
	obj.fVal = 0
	obj.sVal = ""
	obj.bVal = false
	obj.table = nil
	obj.gofunc = nil
	obj.closure = nil
	obj.userdata = nil
	obj.metatable = nil
}

func (obj *object) String() string {
	switch obj.typeName {
	case typeNameNil:
		return "nil"
	case typeNameString:
		return obj.sVal
	case typeNameTable:
		return fmt.Sprintf("table: %p", obj.table)
	case typeNameBoolean:
		return strconv.FormatBool(obj.bVal)
	case typeNameNumber:
		if obj.subType == subTypeInt {
			return strconv.FormatInt(obj.iVal, 10)
		}
		return parse.FormatFloat(obj.fVal)
	case typeNameFunction:
		if obj.subType == subTypeGoFunc {
			return obj.gofunc.String()
		}
		return obj.closure.String()
	default:
		if obj.metatable != nil {
			if name, ok := obj.metatable.hashtable[string(parse.MetaName)].(string); ok {
				return name
			}
		}
		return fmt.Sprintf("userdata: %p", obj.table)
	}
}

func (obj *object) isEmpty() any { return obj.typeName == "" }

func (obj *object) value() any {
	switch obj.typeName {
	case typeNameNil:
		return nil
	case typeNameNumber:
		if obj.subType == subTypeInt {
			return obj.iVal
		}
		return obj.fVal
	case typeNameString:
		return obj.sVal
	case typeNameBoolean:
		return obj.bVal
	case typeNameTable:
		return obj.table
	case typeNameFunction:
		if obj.subType == subTypeClosure {
			return obj.closure
		}
		return obj.gofunc
	default:
		return obj.userdata
	}
}

func (obj *object) toKey() (any, error) {
	switch obj.typeName {
	case typeNameNil:
		return nil, errors.New("dont use nil as a key")
	default:
		return obj, nil
	}
}

func (obj *object) castToBool() bool {
	switch obj.typeName {
	case typeNameString, typeNameNumber, typeNameFunction, typeNameTable, typeNameUserdata, typeNameThread:
		return true
	case typeNameBoolean:
		return obj.bVal
	default:
		return false
	}
}

func (obj *object) castToInt() int64 {
	switch obj.subType {
	case subTypeInt:
		return obj.iVal
	case subTypeFloat:
		return int64(obj.fVal)
	default:
		return int64(math.NaN())
	}
}

func (obj *object) castToFloat() float64 {
	switch obj.subType {
	case subTypeInt:
		return float64(obj.iVal)
	case subTypeFloat:
		return obj.fVal
	default:
		return math.NaN()
	}
}

func (obj *object) castToNumber(base int) any {
	switch obj.typeName {
	case typeNameNumber:
		if obj.subType == subTypeInt {
			return obj.iVal
		}
		return obj.fVal
	case typeNameString:
		str := strings.TrimSpace(obj.sVal)
		if hexNumberPattern.MatchString(str) {
			if !strings.ContainsAny(str, ".pP") {
				return parseHexInt(str)
			}
			if !strings.ContainsAny(str, "pP") {
				str += "p0" // Go requires an exponent on hex floats, Lua does not
			}
			fval, err := strconv.ParseFloat(str, 64)
			if err != nil {
				return nil
			}
			return fval
		} else if decNumberPattern.MatchString(str) {
			if strings.ContainsAny(str, ".eE") {
				fval, err := strconv.ParseFloat(str, 64)
				if err != nil {
					return nil
				}
				return fval
			}
			ival, err := strconv.ParseInt(str, 10, 64)
			if err != nil { // like Lua, an integer too large for int64 becomes a float
				fval, ferr := strconv.ParseFloat(str, 64)
				if ferr != nil && !errors.Is(ferr, strconv.ErrRange) {
					return nil
				}
				return fval
			}
			return ival
		}

		ival, err := strconv.ParseInt(str, base, 64)
		if err != nil {
			return nil
		}
		return ival
	default:
		return nil
	}
}

func (obj *object) findMetavalue(op parse.MetaMethod) any {
	if obj.metatable != nil && obj.metatable.hashtable[string(op)] != nil {
		return obj.metatable.hashtable[string(op)]
	}
	return nil
}
