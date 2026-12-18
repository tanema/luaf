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
	// BaseTypeName is the type description of a Value.
	BaseTypeName string
	// SubTypeName is a refinement of the BastTypeName, Number -> Integer
	SubTypeName string
	// Value is a representation of any value in the runtime.
	Value struct {
		ID        uint64
		TypeName  BaseTypeName
		SubType   SubTypeName
		IVal      int64
		FVal      float64
		StrVal    string
		BoolVal   bool
		Table     *Table
		Gofunc    *GoFunc
		Closure   *Closure
		Userdata  any
		Metatable *Table
	}
)

const (
	TypeNameNil      BaseTypeName = "nil"
	TypeNameNumber   BaseTypeName = "number"
	TypeNameString   BaseTypeName = "string"
	TypeNameBoolean  BaseTypeName = "boolean"
	TypeNameTable    BaseTypeName = "table"
	TypeNameFunction BaseTypeName = "function"
	TypeNameUserdata BaseTypeName = "userdata"
	TypeNameThread   BaseTypeName = "thread"

	SubTypeInt     SubTypeName = "integer"
	SubTypeFloat   SubTypeName = "float"
	SubTypeGoFunc  SubTypeName = "gofunc"
	SubTypeClosure SubTypeName = "closure"
)

func (v *Value) reset() {
	v.ID = 0
	v.TypeName = ""
	v.SubType = ""
	v.IVal = 0
	v.FVal = 0
	v.StrVal = ""
	v.BoolVal = false
	v.Table = nil
	v.Gofunc = nil
	v.Closure = nil
	v.Userdata = nil
	v.Metatable = nil
}

func (v *Value) String() string {
	switch v.TypeName {
	case TypeNameNil:
		return "nil"
	case TypeNameString:
		return v.StrVal
	case TypeNameTable:
		return fmt.Sprintf("table: %p", v.Table)
	case TypeNameBoolean:
		return strconv.FormatBool(v.BoolVal)
	case TypeNameNumber:
		if v.SubType == SubTypeInt {
			return strconv.FormatInt(v.IVal, 10)
		}
		return parse.FormatFloat(v.FVal)
	case TypeNameFunction:
		if v.SubType == SubTypeGoFunc {
			return v.Gofunc.String()
		}
		return v.Closure.String()
	default:
		if v.Metatable != nil {
			if name, ok := v.Metatable.hashtable[string(parse.MetaName)].(string); ok {
				return name
			}
		}
		return fmt.Sprintf("userdata: %p", v.Table)
	}
}

func (v *Value) isEmpty() any { return v.TypeName == "" }

func (v *Value) value() any {
	switch v.TypeName {
	case TypeNameNil:
		return nil
	case TypeNameNumber:
		if v.SubType == SubTypeInt {
			return v.IVal
		}
		return v.FVal
	case TypeNameString:
		return v.StrVal
	case TypeNameBoolean:
		return v.BoolVal
	case TypeNameTable:
		return v.Table
	case TypeNameFunction:
		if v.SubType == SubTypeClosure {
			return v.Closure
		}
		return v.Gofunc
	default:
		return v.Userdata
	}
}

func (v *Value) toKey() (any, error) {
	switch v.TypeName {
	case TypeNameNil:
		return nil, errors.New("dont use nil as a key")
	default:
		return v, nil
	}
}

func (v *Value) castToBool() bool {
	switch v.TypeName {
	case TypeNameString, TypeNameNumber, TypeNameFunction, TypeNameTable, TypeNameUserdata, TypeNameThread:
		return true
	case TypeNameBoolean:
		return v.BoolVal
	default:
		return false
	}
}

func (v *Value) castToInt() int64 {
	switch v.SubType {
	case SubTypeInt:
		return v.IVal
	case SubTypeFloat:
		return int64(v.FVal)
	default:
		return int64(math.NaN())
	}
}

func (v *Value) castToFloat() float64 {
	switch v.SubType {
	case SubTypeInt:
		return float64(v.IVal)
	case SubTypeFloat:
		return v.FVal
	default:
		return math.NaN()
	}
}

func (v *Value) castToNumber(base int) any {
	switch v.TypeName {
	case TypeNameNumber:
		if v.SubType == SubTypeInt {
			return v.IVal
		}
		return v.FVal
	case TypeNameString:
		str := strings.TrimSpace(v.StrVal)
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

func (v *Value) findMetavalue(op parse.MetaMethod) any {
	if v.Metatable != nil && v.Metatable.hashtable[string(op)] != nil {
		return v.Metatable.hashtable[string(op)]
	}
	return nil
}
