package runtime

import (
	"errors"
	"fmt"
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
		val       []any
		hashtable map[any]any
		metatable *Table
		// keyCache holds the hash keys in insertion order for next(). A deleted key
		// stays as a tombstone so next() can continue from it, which Lua allows
		// while clearing fields during a traversal.
		keyCache []any
		keyIndex map[any]int // position of each key in keyCache
		deadKeys int         // tombstones in keyCache
		mx       sync.RWMutex
	}
)

// minDeadKeys is the number of tombstones a table keeps before compacting them.
const minDeadKeys = 16

func createTableLib() *Table {
	return &Table{
		hashtable: map[any]any{
			"create": Fn("table.create", stdTableCreate),
			"concat": Fn("table.concat", stdTableConcat),
			"keys":   Fn("table.keys", stdTableKeys),
			"insert": Fn("table.insert", stdTableInsert),
			"move":   Fn("table.move", stdTableMove),
			"pack":   Fn("table.pack", stdTablePack),
			"remove": Fn("table.remove", stdTableRemove),
			"sort":   Fn("table.sort", stdTableSort),
			"unpack": Fn("table.unpack", stdTableUnpack),
		},
	}
}

// NewTable will create a new table with default values contained in it. Since
// lua tables act as both array and map, both can be passed in to set the values.
func NewTable(arr []any, hash map[any]any) *Table {
	if hash == nil {
		hash = map[any]any{}
	}
	return &Table{val: arr, hashtable: hash}
}

func newEmptyTable(nseq, nrec int64) *Table {
	return &Table{
		val:       make([]any, 0, nseq),
		hashtable: make(map[any]any, nrec),
	}
}

func (t *Table) String() string {
	return fmt.Sprintf("table: %p", t.val)
}

func newSizedTable(arraySize, tableSize int) *Table {
	return &Table{
		val:       make([]any, 0, arraySize),
		hashtable: make(map[any]any, tableSize),
	}
}

// Keys returns the keys of the map storage in insertion order.
func (t *Table) Keys() []any {
	t.mx.Lock()
	defer t.mx.Unlock()
	t.syncKeys()
	keys := make([]any, 0, len(t.hashtable))
	for _, key := range t.keyCache {
		if _, live := t.hashtable[key]; live {
			keys = append(keys, key)
		}
	}
	return keys
}

// Next returns the key and value following key in a traversal, or a nil key once
// the traversal is done. A nil key starts the traversal. The array part comes first,
// then the map storage in insertion order. Values are read raw, without __index.
func (t *Table) Next(key any) (any, any, error) {
	start := 0
	if i, isInt := key.(int64); isInt && i > 0 && i <= int64(len(t.val)) {
		start = int(i)
	} else if key != nil {
		start = len(t.val)
	}
	for i := start; i < len(t.val); i++ {
		if t.val[i] != nil {
			return int64(i + 1), t.val[i], nil
		}
	}

	t.mx.Lock()
	defer t.mx.Unlock()
	t.syncKeys()
	pos := 0
	if key != nil && !isArrayKey(key, len(t.val)) {
		idx, ok := t.keyIndex[toKey(key)]
		if !ok {
			return nil, nil, errors.New("invalid key to 'next'")
		}
		pos = idx + 1
	}
	for ; pos < len(t.keyCache); pos++ {
		k := t.keyCache[pos]
		if val, live := t.hashtable[k]; live {
			return k, val, nil
		}
	}
	return nil, nil, nil
}

// isArrayKey reports whether key addresses the array part of a table with n values.
func isArrayKey(key any, n int) bool {
	i, isInt := key.(int64)
	return isInt && i > 0 && i <= int64(n)
}

// addKey records a key that is now present in the map storage. The caller holds mx.
// keyIndex is only built once it is needed, by next() or to find out whether a key
// is a tombstone, so tables that are never traversed and never lose a key don't
// pay for it.
func (t *Table) addKey(key any) {
	if t.keyIndex == nil {
		if t.deadKeys == 0 {
			t.keyCache = append(t.keyCache, key)
			return
		}
		t.buildKeyIndex()
	}
	if _, indexed := t.keyIndex[key]; indexed { // tombstone brought back to life
		t.deadKeys--
		return
	}
	if t.deadKeys > minDeadKeys && t.deadKeys > len(t.hashtable) {
		t.compactKeys()
	}
	t.keyIndex[key] = len(t.keyCache)
	t.keyCache = append(t.keyCache, key)
}

// removeKey deletes a key from the map storage, leaving a tombstone in keyCache.
// The caller holds mx.
func (t *Table) removeKey(key any) {
	if _, exists := t.hashtable[key]; !exists {
		return
	}
	delete(t.hashtable, key)
	// without an index every key added through Set is in keyCache, a miscount from a
	// key written directly to the map storage is corrected by syncKeys.
	if _, indexed := t.keyIndex[key]; indexed || t.keyIndex == nil {
		t.deadKeys++
	}
}

// buildKeyIndex indexes keyCache. The caller holds mx.
func (t *Table) buildKeyIndex() {
	t.keyIndex = make(map[any]int, len(t.keyCache))
	for i, key := range t.keyCache {
		t.keyIndex[key] = i
	}
}

// compactKeys drops tombstones. It only runs when a new key is added, which Lua
// does not allow during a traversal, so a traversal never loses its position.
// The caller holds mx.
func (t *Table) compactKeys() {
	live := t.keyCache[:0]
	for _, key := range t.keyCache {
		if _, ok := t.hashtable[key]; ok {
			t.keyIndex[key] = len(live)
			live = append(live, key)
		} else {
			delete(t.keyIndex, key)
		}
	}
	clear(t.keyCache[len(live):])
	t.keyCache = live
	t.deadKeys = 0
}

// syncKeys indexes keys written to the map storage directly, such as the ones in
// library tables, so next() can reach them. The caller holds mx.
func (t *Table) syncKeys() {
	if t.keyIndex == nil {
		t.buildKeyIndex()
	}
	if len(t.keyCache)-t.deadKeys == len(t.hashtable) {
		return
	}
	for key := range t.hashtable {
		if _, indexed := t.keyIndex[key]; !indexed {
			t.keyIndex[key] = len(t.keyCache)
			t.keyCache = append(t.keyCache, key)
		}
	}
	t.deadKeys = 0
	for _, key := range t.keyCache {
		if _, live := t.hashtable[key]; !live {
			t.deadKeys++
		}
	}
}

// Get will return the value for the key. If it is an int it will get it from the
// array store, otherwise the map. Nil keys are not allowed.
func (t *Table) Get(key any) (any, error) {
	switch keyval := key.(type) {
	case int64:
		if keyval > 0 && keyval <= int64(len(t.val)) {
			return t.val[keyval-1], nil
		}
	case nil:
		return nil, nil
	}
	t.mx.RLock()
	val, ok := t.hashtable[toKey(key)]
	t.mx.RUnlock()
	if !ok {
		return nil, nil
	}
	return val, nil
}

// Set will set a value at a given key. If the key is an int64, it will place it
// in array-like storage. Otherwise it will be put in a map. Nil keys are not
// allowed.
func (t *Table) Set(key, val any) error {
	switch keyval := key.(type) {
	case int64:
		if keyval > 0 && keyval <= int64(len(t.val)) {
			t.val[keyval-1] = val
			return nil
		} else if keyval == int64(len(t.val))+1 && val != nil {
			t.ensureArray(int(keyval))
			t.val[keyval-1] = val
			return nil
		}
	case nil:
		return errors.New("table index is nil")
	}
	fmtKey := toKey(key)
	t.mx.Lock()
	defer t.mx.Unlock()
	if val == nil {
		t.removeKey(fmtKey)
		return nil
	} else if _, exists := t.hashtable[fmtKey]; !exists {
		t.addKey(fmtKey)
	}
	t.hashtable[fmtKey] = val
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
	if len(t.hashtable) == 0 {
		return
	}
	for i := oldLen + 1; i <= len(t.val); i++ {
		if val, ok := t.hashtable[int64(i)]; ok {
			if t.val[i-1] == nil {
				t.val[i-1] = val
			}
			t.removeKey(int64(i))
		}
	}
	for {
		key := int64(len(t.val) + 1)
		val, ok := t.hashtable[key]
		if !ok {
			break
		}
		t.val = append(t.val, val)
		t.removeKey(key)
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

func stdTableConcat(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "concat", "table", "~string", "~number", "~number"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	sep := ""
	i, j := int64(1), int64(len(tbl.val))
	if len(args) > 1 {
		sep = args[1].(string)
	}
	if len(args) > 2 {
		i = toInt(args[2])
	}
	if len(args) > 3 {
		j = toInt(args[3])
	}

	strParts := []string{}
	for k := i; k <= j; k++ {
		val, err := tbl.Get(k)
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

func stdTableInsert(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.insert", "table", "value"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	if len(args) < 3 {
		pos := len(tbl.val) + 1
		tbl.ensureArray(pos)
		tbl.val[pos-1] = args[1]
		return []any{}, nil
	} else if !isNumber(args[1]) {
		return nil, argumentErr(2, "table.insert", errors.New("number expected, got string"))
	}

	i := int(toInt(args[1]))
	val := args[2]
	if i <= 0 || i > len(tbl.val)+1 {
		return nil, argumentErr(2, "table.insert", errors.New("position out of bounds"))
	}

	if i == len(tbl.val)+1 {
		tbl.ensureArray(i)
		tbl.val[i-1] = val
		return []any{}, nil
	}

	tbl.val = slices.Insert(tbl.val, i-1, val)
	tbl.ensureArray(len(tbl.val)) // pull in a hashed key that now follows the array
	return []any{}, nil
}

func stdTableMove(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.move", "table", "number", "number", "number", "~table"); err != nil {
		return nil, err
	}
	tbl1 := args[0].(*Table)
	tbl2 := tbl1
	from := max(toInt(args[1])-1, 0)
	end := min(toInt(args[2])-1, int64(len(tbl1.val))-1)
	to := max(toInt(args[3])-1, 0)
	if len(args) > 4 {
		tbl2 = args[4].(*Table)
	}
	count := end - from + 1

	if end < from {
		return []any{tbl2}, nil
	} else if to > math.MaxInt64-count+1 {
		return nil, argumentErr(4, "table.move", errors.New("destination wrap around"))
	}

	if need := to + count; need > int64(len(tbl2.val)) {
		tbl2.ensureArray(int(need))
	}

	// table.move overwrites the destination range in place (like memmove); it does
	// not insert/shift, so copy (which is overlap-safe for a shared backing array,
	// same as memmove) is what's needed here, not slices.Insert.
	copy(tbl2.val[to:to+count], tbl1.val[from:end+1])
	return []any{tbl2}, nil
}

func stdTableRemove(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.remove", "table", "~number"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	i := len(tbl.val) - 1
	if len(args) == 1 && len(tbl.val) == 0 {
		return []any{nil}, nil
	} else if len(args) > 1 {
		i = int(toInt(args[1])) - 1
		if i == len(tbl.val) {
			return []any{nil}, nil
		} else if i > len(tbl.val) || i < 0 {
			return nil, argumentErr(2, "table.remove", errors.New("position out of bounds"))
		}
	}
	value := tbl.val[i]
	tbl.val = slices.Delete(tbl.val, i, i+1)
	return []any{value}, nil
}

func stdTablePack(_ *VM, args []any) ([]any, error) {
	return []any{NewTable(args, map[any]any{"n": int64(len(args))})}, nil
}

func stdTableSort(vm *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.sort", "table", "~function"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	if len(args) > 1 {
		return []any{}, sortTableFunc(vm, args[1], tbl.val)
	}
	return []any{}, sortTableDefault(vm, tbl.val)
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

func stdTableUnpack(_ *VM, args []any) ([]any, error) {
	if err := assertArguments(args, "table.unpack", "table", "~number", "~number"); err != nil {
		return nil, err
	}
	tbl := args[0].(*Table)
	i := 0
	j := len(tbl.val)
	if len(args) > 1 {
		i = max(int(toInt(args[1]))-1, 0)
	}
	if i >= len(tbl.val) {
		return []any{}, nil
	}
	if len(args) > 2 {
		j = min(int(toInt(args[2])), len(tbl.val))
	}
	if j <= i {
		return []any{}, nil
	}
	return tbl.val[i:j], nil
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
