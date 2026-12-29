package runtime

import (
	"errors"
	"fmt"
	"iter"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/tanema/luaf/internal/parse"
)

type (
	// Table is a container object in lua that acts both as an array and a map
	// It is used duing runtime but cal also be changed in go code.
	Table struct {
		val []any
		// entries is the map storage in insertion order. A deleted key stays as a
		// tombstone with a nil value so next() can continue from it, which Lua allows
		// while clearing fields during a traversal.
		entries   []tableEntry
		index     map[any]int // position of each key in entries, nil while the table is small
		deadKeys  int         // tombstones in entries
		metatable *Table
		mx        sync.RWMutex
	}
	tableEntry struct {
		key, val any
	}
)

const (
	// minDeadKeys is the number of tombstones a table keeps before compacting them.
	minDeadKeys = 16
	// smallTableSize is the number of entries searched linearly before they are indexed.
	smallTableSize = 8
)

func createTableLib() *Table {
	return NewTable(nil, map[any]any{
		"create": Fn("table.create", stdTableCreate),
		"concat": Fn("table.concat", stdTableConcat),
		"keys":   Fn("table.keys", stdTableKeys),
		"insert": Fn("table.insert", stdTableInsert),
		"move":   Fn("table.move", stdTableMove),
		"pack":   Fn("table.pack", stdTablePack),
		"remove": Fn("table.remove", stdTableRemove),
		"sort":   Fn("table.sort", stdTableSort),
		"unpack": Fn("table.unpack", stdTableUnpack),
	})
}

// NewTable will create a new table with default values contained in it. Since
// lua tables act as both array and map, both can be passed in to set the values.
func NewTable(arr []any, hash map[any]any) *Table {
	t := newSizedTable(0, len(hash))
	t.val = arr
	for key, val := range hash {
		t.setHashed(key, val)
	}
	return t
}

func newEmptyTable(nseq, nrec int64) *Table {
	return newSizedTable(int(nseq), int(nrec))
}

func (t *Table) String() string {
	return fmt.Sprintf("table: %p", t)
}

func newSizedTable(arraySize, tableSize int) *Table {
	t := &Table{val: make([]any, 0, arraySize)}
	if tableSize > 0 {
		t.entries = make([]tableEntry, 0, tableSize)
	}
	if tableSize > smallTableSize {
		t.index = make(map[any]int, tableSize)
	}
	return t
}

// Keys returns the keys of the map storage in insertion order.
func (t *Table) Keys() []any {
	t.mx.RLock()
	defer t.mx.RUnlock()
	keys := make([]any, 0, t.hashLen())
	for key := range t.hashed() {
		keys = append(keys, key)
	}
	return keys
}

// hashLen returns the number of keys in the map storage.
func (t *Table) hashLen() int {
	return len(t.entries) - t.deadKeys
}

// hashed iterates the keys and values of the map storage in insertion order.
func (t *Table) hashed() iter.Seq2[any, any] {
	return func(yield func(any, any) bool) {
		for _, e := range t.entries {
			if e.val != nil && !yield(e.key, e.val) {
				return
			}
		}
	}
}

// rawGetStr returns the value of a string key from the map storage, without
// __index. It is meant for metatable fields and library lookups.
func (t *Table) rawGetStr(key string) any {
	t.mx.RLock()
	defer t.mx.RUnlock()
	return t.getHashed(key)
}

// Next returns the key and value following key in a traversal, or a nil key once
// the traversal is done. A nil key starts the traversal. The array part comes first,
// then the map storage in insertion order. Values are read raw, without __index.
func (t *Table) Next(key any) (any, any, error) {
	key = normalizeKey(key)
	t.mx.RLock()
	defer t.mx.RUnlock()

	// start is where the array part continues and pos where the map storage does.
	start, pos := 0, 0
	if key != nil {
		if isArrayKey(key, len(t.val)) { // never in the map storage, even as a tombstone
			start = int(key.(int64))
		} else if idx := t.find(key); idx >= 0 {
			start, pos = len(t.val), idx+1
		} else if i, isInt := key.(int64); isInt && isArrayKey(key, cap(t.val)) {
			// the array part keeps its capacity when trailing values are cleared, so
			// a key within it is still an array position, like in a Lua table.
			start = min(int(i), len(t.val))
		} else {
			return nil, nil, errors.New("invalid key to 'next'")
		}
	}
	for i := start; i < len(t.val); i++ {
		if t.val[i] != nil {
			return int64(i + 1), t.val[i], nil
		}
	}
	for ; pos < len(t.entries); pos++ {
		if e := t.entries[pos]; e.val != nil {
			return e.key, e.val, nil
		}
	}
	return nil, nil, nil
}

// normalizeKey converts a float key with an integer value to an integer, like Lua,
// so t[1.0] and t[1] are the same field.
func normalizeKey(key any) any {
	if f, isFloat := key.(float64); isFloat {
		if i, exact := toIntExact(f); exact {
			return i
		}
	}
	return key
}

// trimArray drops trailing nils from the array part so its length is always a
// border, which is what # returns in Lua.
func (t *Table) trimArray() {
	n := len(t.val)
	for n > 0 && t.val[n-1] == nil {
		n--
	}
	t.val = t.val[:n]
}

// isArrayKey reports whether key addresses the array part of a table with n values.
func isArrayKey(key any, n int) bool {
	i, isInt := key.(int64)
	return isInt && i > 0 && i <= int64(n)
}

// find returns the position of key in entries, tombstones included, or -1. Small
// tables are searched linearly, which is cheaper than hashing a few keys.
// The caller holds mx.
func (t *Table) find(key any) int {
	if t.index != nil {
		if i, ok := t.index[key]; ok {
			return i
		}
		return -1
	}
	for i := range t.entries {
		if t.entries[i].key == key {
			return i
		}
	}
	return -1
}

// getHashed returns the value of key in the map storage. The caller holds mx.
func (t *Table) getHashed(key any) any {
	if i := t.find(key); i >= 0 {
		return t.entries[i].val
	}
	return nil
}

// setHashed sets key in the map storage, a nil val leaves a tombstone. A key that
// is a tombstone is brought back to life in its old position. The caller holds mx.
func (t *Table) setHashed(key, val any) {
	if i := t.find(key); i >= 0 {
		old := t.entries[i].val
		t.entries[i].val = val
		switch {
		case old == nil && val != nil:
			t.deadKeys--
		case old != nil && val == nil:
			t.deadKeys++
		}
		return
	} else if val == nil {
		return
	}
	if t.deadKeys > minDeadKeys && t.deadKeys > t.hashLen() {
		t.compactKeys()
	}
	t.entries = append(t.entries, tableEntry{key: key, val: val})
	if t.index != nil {
		t.index[key] = len(t.entries) - 1
	} else if len(t.entries) > smallTableSize {
		t.buildIndex()
	}
}

// buildIndex indexes entries. The caller holds mx.
func (t *Table) buildIndex() {
	t.index = make(map[any]int, len(t.entries))
	for i, e := range t.entries {
		t.index[e.key] = i
	}
}

// compactKeys drops tombstones. It only runs when a new key is added, which Lua
// does not allow during a traversal, so a traversal never loses its position.
// The caller holds mx.
func (t *Table) compactKeys() {
	live := t.entries[:0]
	for _, e := range t.entries {
		if e.val != nil {
			live = append(live, e)
		}
	}
	clear(t.entries[len(live):])
	t.entries = live
	t.deadKeys = 0
	if t.index != nil {
		t.buildIndex()
	}
}

// Get will return the value for the key. If it is an int it will get it from the
// array store, otherwise the map. Nil keys are not allowed.
func (t *Table) Get(key any) (any, error) {
	key = normalizeKey(key)
	switch keyval := key.(type) {
	case int64:
		if keyval > 0 && keyval <= int64(len(t.val)) {
			return t.val[keyval-1], nil
		}
	case nil:
		return nil, nil
	}
	t.mx.RLock()
	val := t.getHashed(toKey(key))
	t.mx.RUnlock()
	return val, nil
}

// Set will set a value at a given key. If the key is an int64, it will place it
// in array-like storage. Otherwise it will be put in a map. Nil keys are not
// allowed.
func (t *Table) Set(key, val any) error {
	key = normalizeKey(key)
	switch keyval := key.(type) {
	case float64:
		if math.IsNaN(keyval) {
			return errors.New("table index is NaN")
		}
	case int64:
		if keyval > 0 && keyval <= int64(len(t.val)) {
			t.val[keyval-1] = val
			if val == nil {
				t.trimArray()
			}
			return nil
		} else if keyval == int64(len(t.val))+1 && val != nil {
			t.ensureArray(int(keyval))
			t.val[keyval-1] = val
			return nil
		}
	case nil:
		return errors.New("table index is nil")
	}
	t.mx.Lock()
	defer t.mx.Unlock()
	t.setHashed(toKey(key), val)
	return nil
}

// ensureArray grows the array part to hold at least n values. Integer keys only
// live in the array part when they extend it, other ones are hashed so sparse keys
// like t[1e9] don't allocate. To keep each key in a single part, hashed keys that
// are now covered by the array, and the ones directly following it, are moved into
// the array.
func (t *Table) ensureArray(n int) {
	oldLen := len(t.val)
	if n > oldLen {
		ensureSize(&t.val, n-1)
	}

	t.mx.Lock()
	defer t.mx.Unlock()
	if t.hashLen() == 0 {
		return
	}
	for i := oldLen + 1; i <= len(t.val); i++ {
		if val := t.getHashed(int64(i)); val != nil {
			if t.val[i-1] == nil {
				t.val[i-1] = val
			}
			t.setHashed(int64(i), nil)
		}
	}
	for {
		key := int64(len(t.val) + 1)
		val := t.getHashed(key)
		if val == nil {
			break
		}
		t.val = append(t.val, val)
		t.setHashed(key, nil)
	}
}

func stdTableCreate(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "create", "number", "~number"); err != nil {
		return nil, err
	}
	nrec := int64(0)
	if len(args) > 1 {
		nrec = toInt(args[1])
	}
	return []any{newEmptyTable(toInt(args[0]), nrec)}, nil
}

func stdTableConcat(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "concat", "table", "~string", "~number", "~number"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	sep := ""
	i := int64(1)
	if len(args) > 1 && args[1] != nil {
		sep = args[1].(string)
	}
	if len(args) > 2 && args[2] != nil {
		i = toInt(args[2])
	}
	j, err := tabLen(vm, tbl)
	if err != nil {
		return nil, err
	} else if len(args) > 3 && args[3] != nil {
		j = toInt(args[3])
	}

	strParts := []string{}
	for k := i; k <= j; k++ {
		val, err := tabGet(vm, tbl, k)
		if err != nil {
			return nil, err
		} else if val == nil {
			return nil, fmt.Errorf("invalid value (nil) at index %v in table for 'concat'", k)
		}
		strParts = append(strParts, ToString(val))
	}
	return []any{strings.Join(strParts, sep)}, nil
}

func stdTableKeys(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.keys", "table"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	return []any{NewTable(tbl.Keys(), nil)}, nil
}

// tabLen, tabGet and tabSet access a table the way Lua's table library does,
// respecting __len, __index and __newindex. Tables without a metatable are
// accessed directly, which gives the same result faster.
func tabLen(vm *VM, tbl *Table) (int64, error) {
	if method := findMetavalue(parse.MetaLen, tbl); method != nil {
		res, err := vm.call(method, []any{tbl, tbl})
		if err != nil {
			return 0, err
		} else if len(res) == 0 {
			return 0, errors.New("object length is not an integer")
		} else if n, ok := toIntExact(res[0]); ok {
			return n, nil
		}
		return 0, errors.New("object length is not an integer")
	}
	return int64(len(tbl.val)), nil
}

func tabGet(vm *VM, tbl *Table, i int64) (any, error) {
	if tbl.metatable == nil {
		return tbl.Get(i)
	}
	return vm.index(tbl, i)
}

func tabSet(vm *VM, tbl *Table, i int64, val any) error {
	if tbl.metatable == nil {
		return tbl.Set(i, val)
	}
	return vm.newIndex(tbl, i, val)
}

func stdTableInsert(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.insert", "table", "value"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	n, err := tabLen(vm, tbl)
	if err != nil {
		return nil, err
	}
	end := n + 1 // first empty slot, wraps around like Lua
	switch len(args) {
	case 2:
		return []any{}, tabSet(vm, tbl, end, args[1])
	case 3:
	default:
		return nil, errors.New("wrong number of arguments to 'insert'")
	}
	posNum := toNumberArg(args[1])
	if posNum == nil {
		return nil, argumentErr(2, "table.insert", fmt.Errorf("number expected, got %s", nameOfType(args[1])))
	}
	pos := toInt(posNum)
	if uint64(pos)-1 >= uint64(end) {
		return nil, argumentErr(2, "table.insert", errors.New("position out of bounds"))
	}
	if tbl.metatable == nil && pos < end {
		tbl.val = slices.Insert(tbl.val, int(pos-1), args[2])
		tbl.ensureArray(len(tbl.val)) // pull in a hashed key that now follows the array
		return []any{}, nil
	}
	for i := end; i > pos; i-- { // move up elements
		val, err := tabGet(vm, tbl, i-1)
		if err != nil {
			return nil, err
		} else if err := tabSet(vm, tbl, i, val); err != nil {
			return nil, err
		}
	}
	return []any{}, tabSet(vm, tbl, pos, args[2])
}

func stdTableMove(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.move", "table", "number", "number", "number", "~table"); err != nil {
		return nil, err
	}
	src := args[0].(*Table)
	dst := src
	if len(args) > 4 {
		dst = args[4].(*Table)
	}
	from, end, to := toInt(args[1]), toInt(args[2]), toInt(args[3])
	if end < from {
		return []any{dst}, nil
	} else if from <= 0 && end >= math.MaxInt64+from {
		return nil, argumentErr(3, "table.move", errors.New("too many elements to move"))
	}
	count := end - from + 1
	if to > math.MaxInt64-count+1 {
		return nil, argumentErr(4, "table.move", errors.New("destination wrap around"))
	}
	move := func(i int64) error {
		val, err := tabGet(vm, src, from+i)
		if err != nil {
			return err
		}
		return tabSet(vm, dst, to+i, val)
	}
	if to > end || to <= from || dst != src {
		for i := range count {
			if err := move(i); err != nil {
				return nil, err
			}
		}
	} else { // overlapping ranges moving up, copy backwards
		for i := count - 1; i >= 0; i-- {
			if err := move(i); err != nil {
				return nil, err
			}
		}
	}
	return []any{dst}, nil
}

func stdTableRemove(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.remove", "table", "~number"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	size, err := tabLen(vm, tbl)
	if err != nil {
		return nil, err
	}
	pos := size
	if len(args) > 1 {
		pos = toInt(args[1])
		// like Lua, size+1 is allowed and so is 0 when the table is empty
		if pos != size && uint64(pos)-1 > uint64(size) {
			return nil, argumentErr(2, "table.remove", errors.New("position out of bounds"))
		}
	}
	if tbl.metatable == nil && pos >= 1 && pos <= int64(len(tbl.val)) {
		value := tbl.val[pos-1]
		tbl.val = slices.Delete(tbl.val, int(pos-1), int(pos))
		tbl.trimArray()
		return []any{value}, nil
	}
	value, err := tabGet(vm, tbl, pos)
	if err != nil {
		return nil, err
	}
	for ; pos < size; pos++ { // move down elements
		next, err := tabGet(vm, tbl, pos+1)
		if err != nil {
			return nil, err
		} else if err := tabSet(vm, tbl, pos, next); err != nil {
			return nil, err
		}
	}
	return []any{value}, tabSet(vm, tbl, pos, nil)
}

func stdTablePack(_ *VM, args []any) ([]any, error) {
	return []any{NewTable(args, map[any]any{"n": int64(len(args))})}, nil
}

func stdTableSort(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.sort", "table", "~function"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	n, err := tabLen(vm, tbl)
	if err != nil {
		return nil, err
	}
	// a table without metamethods is sorted in place, otherwise the values are read
	// and written back through __index and __newindex like Lua does.
	vals := tbl.val
	inPlace := tbl.metatable == nil && n == int64(len(tbl.val))
	if !inPlace {
		vals = make([]any, n)
		for i := range n {
			if vals[i], err = tabGet(vm, tbl, i+1); err != nil {
				return nil, err
			}
		}
	}
	if len(args) > 1 && args[1] != nil {
		err = sortTableFunc(vm, args[1], vals)
	} else {
		err = sortTableDefault(vm, vals)
	}
	if err != nil || inPlace {
		return []any{}, err
	}
	for i, val := range vals {
		if err := tabSet(vm, tbl, int64(i+1), val); err != nil {
			return nil, err
		}
	}
	return []any{}, nil
}

func sortTableFunc(vm *VM, fn any, tbl []any) error {
	var err error
	slices.SortFunc(tbl, func(l, r any) int {
		if err != nil {
			return 0
		}
		var res []any
		res, err = vm.call(fn, []any{l, r})
		if err == nil && len(res) > 0 {
			if toBool(res[0]) {
				return -1
			}
			return 1
		}
		return 0
	})
	return err
}

func sortTableDefault(vm *VM, tbl []any) error {
	var err error
	slices.SortFunc(tbl, func(l, r any) int {
		if err != nil {
			return 0
		}
		var less bool
		if less, err = lessThan(vm, parse.MetaLt, l, r); err != nil || less {
			return -1
		} else if less, err = lessThan(vm, parse.MetaLt, r, l); err != nil || less {
			return 1
		}
		return 0
	})
	return err
}

// maxUnpack is the most values table.unpack returns, like Lua's stack limit.
const maxUnpack = 1_000_000

func stdTableUnpack(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.unpack", "table", "~number", "~number"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	i := int64(1)
	if len(args) > 1 && args[1] != nil {
		i = toInt(args[1])
	}
	j, err := tabLen(vm, tbl)
	if err != nil {
		return nil, err
	} else if len(args) > 2 && args[2] != nil {
		j = toInt(args[2])
	}
	if i > j {
		return []any{}, nil
	} else if n := uint64(j) - uint64(i); n >= maxUnpack {
		return nil, errors.New("too many results to unpack")
	}
	// values outside the array part, or past its end, are still returned as nil
	vals := make([]any, 0, j-i+1)
	for k := i; ; k++ {
		val, err := tabGet(vm, tbl, k)
		if err != nil {
			return nil, err
		}
		vals = append(vals, val)
		if k == j {
			return vals, nil
		}
	}
}

func argsToTableValues(clargs []string) ([]any, map[any]any) {
	splitidx := slices.Index(clargs, "--")
	if splitidx == -1 {
		splitidx = len(clargs)
	} else {
		splitidx++
	}

	// Copy to an []any array so that the types are any from string
	argValues := make([]any, len(clargs))
	for i, a := range clargs {
		argValues[i] = a
	}

	tbl := map[any]any{}
	for i := range argValues {
		tbl[int64(-(splitidx-i)+1)] = argValues[i]
	}

	return argValues[splitidx:], tbl
}
