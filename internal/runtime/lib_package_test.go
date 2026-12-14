package runtime

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGenerateUserSearchPaths(t *testing.T) {
	t.Parallel()

	dir := filepath.FromSlash("/home/user/proj")
	join := func(parts ...string) string { return filepath.Join(append([]string{dir}, parts...)...) }

	tests := []struct {
		name     string
		modName  string
		expected []string
	}{
		{
			name:    "plain module name",
			modName: "foo",
			expected: []string{
				"foo",
				join("foo"),
				join("foo.lua"),
				join("foo", "init.lua"),
			},
		},
		{
			name:    "dotted module name",
			modName: "a.b.c",
			expected: []string{
				filepath.Join("a", "b", "c"),
				join("a", "b", "c"),
				join("a", "b", "c.lua"),
				join("a", "b", "c", "init.lua"),
			},
		},
		{
			name:    "absolute file path under dir",
			modName: join("test", "foo_test.lua"),
			expected: []string{
				join("test", "foo_test.lua"),
				filepath.Join("test", "foo_test"),
				join("test", "foo_test"),
				join("test", "foo_test.lua"),
				join("test", "foo_test", "init.lua"),
			},
		},
		{
			name:    "sibling dir sharing a prefix is not trimmed",
			modName: filepath.FromSlash("/home/user/proj2/foo_test.lua"),
			expected: []string{
				filepath.FromSlash("/home/user/proj2/foo_test.lua"),
				filepath.FromSlash("/home/user/proj2/foo_test"),
				join("home", "user", "proj2", "foo_test"),
				join("home", "user", "proj2", "foo_test.lua"),
				join("home", "user", "proj2", "foo_test", "init.lua"),
			},
		},
		{
			name:    "dotted directory in file path is preserved",
			modName: join(".config", "my.pkg", "foo_test.lua"),
			expected: []string{
				join(".config", "my.pkg", "foo_test.lua"),
				filepath.Join(".config", "my.pkg", "foo_test"),
				join(".config", "my.pkg", "foo_test"),
				join(".config", "my.pkg", "foo_test.lua"),
				join(".config", "my.pkg", "foo_test", "init.lua"),
			},
		},
		{
			name:    "relative file path is cleaned",
			modName: filepath.FromSlash("./test//foo_test.lua"),
			expected: []string{
				filepath.Join("test", "foo_test.lua"),
				filepath.FromSlash("./test//foo_test"),
				join("test", "foo_test"),
				join("test", "foo_test.lua"),
				join("test", "foo_test", "init.lua"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, generateUserSearchPaths(tc.modName, dir, ".", pkgPathSeparator))
		})
	}
}

func TestGenerateUserSearchPathsEmptySeparator(t *testing.T) {
	t.Parallel()

	dir := filepath.FromSlash("/home/user/proj")
	assert.Equal(t, []string{
		"a.b",
		filepath.Join(dir, "a.b"),
		filepath.Join(dir, "a.b.lua"),
		filepath.Join(dir, "a.b", "init.lua"),
	}, generateUserSearchPaths("a.b", dir, "", pkgPathSeparator))
}
