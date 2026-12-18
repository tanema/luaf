package bytecode

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAllCodesCovered(t *testing.T) {
	t.Parallel()
	// Did we add too many instructions?
	require.LessOrEqual(t, int(MAXCODES), int(^uint8(0)>>1))
	cmpMap := map[Op]string{}
	for i := range MAXCODES {
		if _, found := opcodeToString[i]; !found {
			t.Errorf("Bytecode %v not found", int(i))
		} else if kind := Kind(uint32(i)); kind == TypeUNKNOWN {
			t.Errorf("unexpected extra arg at index %v %v", int(i), opcodeToString[i])
		}
		ToString(uint32(i)) // smoke test
		cmpMap[i] = opcodeToString[i]
	}
	assert.Equal(t, opcodeToString, cmpMap)
}

func TestStackSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		desc  string
		codes []uint32
		size  int64
	}{
		{desc: "no instructions", codes: nil, size: 0},
		{desc: "single register", codes: []uint32{IAsBx(LOADI, 3, 1)}, size: 4},
		{desc: "highest register wins", codes: []uint32{IAsBx(LOADI, 5, 1), IAB(MOVE, 2, 5)}, size: 6},
		{desc: "LOADNIL range", codes: []uint32{IABx(LOADNIL, 2, 3)}, size: 6},
		{desc: "CALL arguments", codes: []uint32{IABC(CALL, 1, 4, 1, false)}, size: 5},
		{desc: "CALL results", codes: []uint32{IABC(CALL, 1, 1, 5, false)}, size: 5},
		{desc: "CALL open arguments and results", codes: []uint32{IABC(CALL, 2, 0, 0, false)}, size: 3},
		{desc: "TAILCALL arguments", codes: []uint32{IABC(TAILCALL, 0, 3, 0, false)}, size: 3},
		{desc: "SELF writes two registers", codes: []uint32{IABC(SELF, 2, 0, 0, true)}, size: 4},
		{desc: "VARARG results", codes: []uint32{IAB(VARARG, 1, 4)}, size: 4},
		{desc: "VARARG open results", codes: []uint32{IAB(VARARG, 1, 0)}, size: 2},
		{desc: "numeric for", codes: []uint32{IABx(FORPREP, 1, 0), IABx(FORLOOP, 1, 0)}, size: 5},
		{desc: "generic for variables", codes: []uint32{IAsBx(TFORCALL, 0, 2)}, size: 6},
		{desc: "A is not a register", codes: []uint32{
			Jump(100), IABC(SETTABUP, 9, 0, 0, false), IABC(EQ, 1, 0, 0, false), ExArg(200),
		}, size: 0},
	}

	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.size, StackSize(tc.codes))
		})
	}
}

func TestBytecodeABC(t *testing.T) {
	t.Parallel()
	t.Run("iAB", func(t *testing.T) {
		t.Parallel()
		code := IAB(MOVE, 12, 22)
		assert.Equal(t, MOVE, GetOp(code))
		assert.Equal(t, int64(12), GetA(code))
		assert.Equal(t, int64(22), GetB(code))
		assert.Equal(t, int64(0), GetC(code))
		assert.Equal(t, TypeABC, Kind(code))
	})

	t.Run("iABC true const", func(t *testing.T) {
		t.Parallel()
		code := IABC(MOVE, 12, 22, 33, true)
		assert.Equal(t, MOVE, GetOp(code))
		assert.Equal(t, int64(12), GetA(code))
		assert.Equal(t, int64(22), GetB(code))
		assert.Equal(t, int64(33), GetC(code))
		assert.True(t, GetK(code))
		assert.Equal(t, TypeABC, Kind(code))
	})

	t.Run("iABC false const", func(t *testing.T) {
		t.Parallel()
		code := IABC(MOVE, 12, 22, 33, false)
		assert.Equal(t, MOVE, GetOp(code))
		assert.Equal(t, int64(12), GetA(code))
		assert.Equal(t, int64(22), GetB(code))
		assert.Equal(t, int64(33), GetC(code))
		assert.False(t, GetK(code))
		assert.Equal(t, TypeABC, Kind(code))
	})

	t.Run("iABsC", func(t *testing.T) {
		t.Parallel()
		code := IABsC(MOVE, 12, 22, -33, true)
		assert.Equal(t, MOVE, GetOp(code))
		assert.Equal(t, int64(12), GetA(code))
		assert.Equal(t, int64(22), GetB(code))
		assert.Equal(t, int64(-33), GetsC(code))
		assert.True(t, GetK(code))
		assert.Equal(t, TypeABC, Kind(code))
	})

	t.Run("ivABC", func(t *testing.T) {
		t.Parallel()
		code := IvABC(NEWTABLE, 12, 22, 33, true)
		assert.Equal(t, NEWTABLE, GetOp(code))
		assert.Equal(t, int64(12), GetA(code))
		assert.Equal(t, int64(22), GetvB(code))
		assert.Equal(t, int64(33), GetvC(code))
		assert.True(t, GetK(code))
		assert.Equal(t, TypevABC, Kind(code))
	})

	t.Run("iABx", func(t *testing.T) {
		t.Parallel()
		code := IABx(LOADK, 12, 300)
		assert.Equal(t, LOADK, GetOp(code))
		assert.Equal(t, int64(12), GetA(code))
		assert.Equal(t, int64(300), GetBx(code))
		assert.Equal(t, TypeABx, Kind(code))
	})

	t.Run("iAsBx", func(t *testing.T) {
		t.Parallel()
		code := IABC(ADDI, 12, 10, 30, false)
		assert.Equal(t, ADDI, GetOp(code))
		assert.Equal(t, int64(12), GetA(code))
		assert.Equal(t, int64(10), GetB(code))
		assert.Equal(t, int64(30), GetC(code))
		assert.Equal(t, TypeABC, Kind(code))
	})

	t.Run("iAx", func(t *testing.T) {
		t.Parallel()
		code := ExArg(325)
		assert.Equal(t, EXARG, GetOp(code))
		assert.Equal(t, uint64(325), GetAx(code))
		assert.Equal(t, TypeAx, Kind(code))
	})

	t.Run("isJ", func(t *testing.T) {
		t.Parallel()
		code := Jump(-300)
		assert.Equal(t, JMP, GetOp(code))
		assert.Equal(t, int64(-300), GetJump(code))
		assert.Equal(t, TypesJ, Kind(code))
	})

	t.Run("IsReturn", func(t *testing.T) {
		t.Parallel()
		code := IAB(RETURN, 0, 1)
		assert.True(t, IsReturn(code))
		code = IAB(RETURN0, 0, 1)
		assert.True(t, IsReturn(code))
		code = IAB(RETURN1, 0, 1)
		assert.True(t, IsReturn(code))
		code = Jump(-300)
		assert.False(t, IsReturn(code))
	})

	t.Run("RETURN", func(t *testing.T) {
		t.Parallel()
		code := Return(2, 22)
		assert.Equal(t, RETURN, GetOp(code))
		assert.Equal(t, int64(2), GetA(code))
		assert.Equal(t, int64(23), GetB(code))
		code = Return(2, -1)
		assert.Equal(t, RETURN, GetOp(code))
		assert.Equal(t, int64(2), GetA(code))
		assert.Equal(t, int64(0), GetB(code))
	})

	t.Run("RETURN0", func(t *testing.T) {
		t.Parallel()
		code := Return(0, 0)
		assert.Equal(t, RETURN0, GetOp(code))
	})

	t.Run("RETURN1", func(t *testing.T) {
		t.Parallel()
		code := Return(0, 1)
		assert.Equal(t, RETURN1, GetOp(code))
	})
}
