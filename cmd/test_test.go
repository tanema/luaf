package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUseColor(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		description      string
		noColorFlag      bool
		stdoutIsTerminal bool
		noColorEnv       string
		expected         bool
	}{
		{description: "terminal", stdoutIsTerminal: true, expected: true},
		{description: "piped stdout", stdoutIsTerminal: false, expected: false},
		{description: "no-color flag", noColorFlag: true, stdoutIsTerminal: true, expected: false},
		{description: "NO_COLOR set", stdoutIsTerminal: true, noColorEnv: "1", expected: false},
		{description: "NO_COLOR empty", stdoutIsTerminal: true, noColorEnv: "", expected: true},
	}
	for _, tc := range testCases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, useColor(tc.noColorFlag, tc.stdoutIsTerminal, tc.noColorEnv))
		})
	}
}
