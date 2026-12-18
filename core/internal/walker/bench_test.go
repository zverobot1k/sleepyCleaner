package walker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// benchmarkTree creates dirs directories with filesPerDir regular files each
// and returns the root.
func benchmarkTree(b *testing.B, dirs, filesPerDir int) string {
	b.Helper()
	root := b.TempDir()
	for d := 0; d < dirs; d++ {
		for f := 0; f < filesPerDir; f++ {
			path := filepath.Join(root, fmt.Sprintf("d%03d", d), fmt.Sprintf("f%03d.bin", f))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				b.Fatalf("mkdir: %v", err)
			}
			if err := os.WriteFile(path, []byte("benchmark"), 0o644); err != nil {
				b.Fatalf("write: %v", err)
			}
		}
	}
	return root
}

func BenchmarkReadDir1000Entries(b *testing.B) {
	dir := filepath.Join(benchmarkTree(b, 1, 1000), "d000")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		count := 0
		err := ReadDir(dir, func(Entry) bool {
			count++
			return true
		})
		if err != nil {
			b.Fatal(err)
		}
		if count != 1000 {
			b.Fatalf("count = %d, want 1000", count)
		}
	}
}

func BenchmarkPoolMeasure2000Files(b *testing.B) {
	root := benchmarkTree(b, 100, 20)
	const filesPerScan = 2000

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pool := NewPool(context.Background(), 4)
		var files int64
		pool.Measure(&Tree{Path: root, OnDone: func(_ *Tree, totals Totals) { files = totals.Files }})
		pool.Wait()
		pool.Close()
		if files != filesPerScan {
			b.Fatalf("files = %d, want %d", files, filesPerScan)
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(filesPerScan*b.N)/b.Elapsed().Seconds(), "files/s")
}
