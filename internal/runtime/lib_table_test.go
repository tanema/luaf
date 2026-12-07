package runtime

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
	assert.LessOrEqual(t, len(tbl.keyCache), 2*minDeadKeys+102)
	assert.Len(t, tbl.keyIndex, len(tbl.keyCache))
	assert.Equal(t, []any{"last"}, tbl.Keys())
}

func TestTableNextSeesDirectWrites(t *testing.T) {
	t.Parallel()
	tbl := &Table{hashtable: map[any]any{"a": 1}}
	require.NoError(t, tbl.Set("b", 2))
	tbl.hashtable["c"] = 3

	keys := []any{}
	for key, _, err := tbl.Next(nil); key != nil; key, _, err = tbl.Next(key) {
		require.NoError(t, err)
		keys = append(keys, key)
	}
	assert.ElementsMatch(t, []any{"a", "b", "c"}, keys)
}
