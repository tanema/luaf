package runtime

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanema/luaf/internal/conf"
	"github.com/tanema/luaf/internal/parse"
)

// BenchmarkWorkloads runs every script in testdata/bench. Scripts are parsed once
// so only execution is measured.
func BenchmarkWorkloads(b *testing.B) {
	paths, err := filepath.Glob("testdata/bench/*.lua")
	if err != nil {
		b.Fatal(err)
	}
	for _, path := range paths {
		b.Run(strings.TrimSuffix(filepath.Base(path), ".lua"), func(b *testing.B) {
			src, err := os.ReadFile(path)
			if err != nil {
				b.Fatal(err)
			}
			cfg := conf.New()
			fn, err := parse.Parse(path, bytes.NewReader(src), parse.ModeText, cfg)
			if err != nil {
				b.Fatal(err)
			}
			vm, err := New(context.Background(), cfg)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := vm.Eval(fn); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
