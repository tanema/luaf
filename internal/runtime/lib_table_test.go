package runtime

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func traverse(t *testing.T, tbl *Table, visit func(key any)) []any {
	t.Helper()
	keys := []any{}
	key, _, err := tbl.Next(nil)
	for ; key != nil; key, _, err = tbl.Next(key) {
		require.NoError(t, err)
		keys = append(keys, key)
		visit(key)
	}
	require.NoError(t, err)
	return keys
}

func setKeys(t *testing.T, tbl *Table, n int) []any {
	t.Helper()
	keys := make([]any, n)
	for i := range n {
		keys[i] = fmt.Sprintf("k%d", i)
		require.NoError(t, tbl.Set(keys[i], i))
	}
	return keys
}

func TestTableDeletedKeysAreCompacted(t *testing.T) {
	t.Parallel()
	tbl := NewTable(nil, nil)
	for round := range 100 {
		for i := range 100 {
			require.NoError(t, tbl.Set(fmt.Sprintf("k%d_%d", round, i), true))
		}
		for i := range 100 {
			require.NoError(t, tbl.Set(fmt.Sprintf("k%d_%d", round, i), nil))
		}
	}
	require.NoError(t, tbl.Set("last", true))
	assert.LessOrEqual(t, len(tbl.entries), 2*minDeadKeys+102)
	assert.Len(t, tbl.index, len(tbl.entries))
	assert.Equal(t, []any{"last"}, tbl.Keys())
	assert.Equal(t, true, tbl.rawGetStr("last"))
}

func TestTableCompactionKeepsLookups(t *testing.T) {
	t.Parallel()
	for _, size := range []int{3, 40} {
		t.Run(fmt.Sprintf("%d keys", size), func(t *testing.T) {
			t.Parallel()
			tbl := NewTable(nil, nil)
			keys := setKeys(t, tbl, size)
			for i := range minDeadKeys + size {
				require.NoError(t, tbl.Set(fmt.Sprintf("tmp%d", i), true))
				require.NoError(t, tbl.Set(fmt.Sprintf("tmp%d", i), nil))
			}
			require.NoError(t, tbl.Set("new", true))
			assert.Less(t, tbl.deadKeys, minDeadKeys+size)
			for i, key := range keys {
				val, err := tbl.Get(key)
				require.NoError(t, err)
				assert.Equal(t, i, val)
			}
			assert.Equal(t, append(keys, "new"), tbl.Keys())
		})
	}
}

func TestTableNewTableConvertsMap(t *testing.T) {
	t.Parallel()
	tbl := NewTable([]any{"x"}, map[any]any{"a": 1, "b": 2, int64(10): 3})
	assert.Equal(t, 3, tbl.hashLen())
	keys := traverse(t, tbl, func(any) {})
	assert.ElementsMatch(t, []any{int64(1), "a", "b", int64(10)}, keys)
	val, err := tbl.Get(int64(10))
	require.NoError(t, err)
	assert.Equal(t, 3, val)
}

func TestTableIndexIsBuiltPastSmallSize(t *testing.T) {
	t.Parallel()
	tbl := NewTable(nil, nil)
	setKeys(t, tbl, smallTableSize)
	assert.Nil(t, tbl.index)

	keys := setKeys(t, tbl, smallTableSize+1)
	require.NotNil(t, tbl.index)
	assert.Equal(t, keys, tbl.Keys())
	for i, key := range keys {
		assert.Equal(t, i, tbl.rawGetStr(key.(string)))
	}

	assert.Nil(t, newSizedTable(0, smallTableSize).index)
	assert.NotNil(t, newSizedTable(0, smallTableSize+1).index)
	assert.Nil(t, newSizedTable(0, 0).entries)
}

func TestTableTombstoneIsRevivedInPlace(t *testing.T) {
	t.Parallel()
	for _, size := range []int{3, 12} {
		t.Run(fmt.Sprintf("%d keys", size), func(t *testing.T) {
			t.Parallel()
			tbl := NewTable(nil, nil)
			keys := setKeys(t, tbl, size)
			require.NoError(t, tbl.Set(keys[1], nil))
			assert.Equal(t, 1, tbl.deadKeys)
			assert.Nil(t, tbl.rawGetStr(keys[1].(string)))

			require.NoError(t, tbl.Set(keys[1], "back"))
			assert.Equal(t, 0, tbl.deadKeys)
			assert.Len(t, tbl.entries, size)
			assert.Equal(t, keys, tbl.Keys())
			assert.Equal(t, "back", tbl.rawGetStr(keys[1].(string)))

			require.NoError(t, tbl.Set("missing", nil))
			assert.Equal(t, 0, tbl.deadKeys)
		})
	}
}

func TestTableNextWhileClearingFields(t *testing.T) {
	t.Parallel()
	for _, size := range []int{3, 12} {
		t.Run(fmt.Sprintf("%d keys", size), func(t *testing.T) {
			t.Parallel()
			tbl := NewTable([]any{"a", "b"}, nil)
			keys := setKeys(t, tbl, size)
			seen := traverse(t, tbl, func(key any) { require.NoError(t, tbl.Set(key, nil)) })
			assert.Equal(t, append([]any{int64(1), int64(2)}, keys...), seen)
			assert.Empty(t, tbl.Keys())

			_, _, err := tbl.Next("never set")
			assert.EqualError(t, err, "invalid key to 'next'")
		})
	}
}

func TestTableFloatKeysAreNormalized(t *testing.T) {
	t.Parallel()
	tbl := NewTable(nil, nil)
	require.NoError(t, tbl.Set(float64(5), "five"))
	require.NoError(t, tbl.Set(1.5, "half"))
	val, err := tbl.Get(int64(5))
	require.NoError(t, err)
	assert.Equal(t, "five", val)
	val, err = tbl.Get(1.5)
	require.NoError(t, err)
	assert.Equal(t, "half", val)
	assert.Equal(t, []any{int64(5), 1.5}, tbl.Keys())
}
