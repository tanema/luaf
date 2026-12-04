package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUseStdin(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		description     string
		args            []string
		stdinIsTerminal bool
		expected        bool
	}{
		{description: "script with piped stdin", args: []string{"main.lua"}, stdinIsTerminal: false, expected: false},
		{description: "script with terminal stdin", args: []string{"main.lua"}, stdinIsTerminal: true, expected: false},
		{description: "no script with piped stdin", args: nil, stdinIsTerminal: false, expected: true},
		{description: "no script with terminal stdin", args: nil, stdinIsTerminal: true, expected: false},
		{description: "dash with terminal stdin", args: []string{"-"}, stdinIsTerminal: true, expected: true},
		{description: "dash with piped stdin", args: []string{"-", "arg"}, stdinIsTerminal: false, expected: true},
	}
	for _, tc := range testCases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, useStdin(tc.args, tc.stdinIsTerminal))
		})
	}
}
