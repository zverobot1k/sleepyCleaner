package scanner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zverobot1k/sleepyCleaner/core/internal/protocol"
)

// BenchmarkScanSyntheticHome measures a full scan of a small fake home:
// 40 app caches with 25 files each plus 20 large archives in Downloads.
func BenchmarkScanSyntheticHome(b *testing.B) {
	home := b.TempDir()
	write := func(path string, size int) {
		b.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			b.Fatalf("mkdir: %v", err)
		}
		data := make([]byte, size)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			b.Fatalf("write: %v", err)
		}
	}
	for i := 0; i < 40; i++ {
		for j := 0; j < 25; j++ {
			write(filepath.Join(home, "Library", "Caches", fmt.Sprintf("com.example.App%02d", i), fmt.Sprintf("file-%02d.bin", j)), 512)
		}
	}
	for i := 0; i < 20; i++ {
		write(filepath.Join(home, "Downloads", fmt.Sprintf("installer-%02d.zip", i)), 16*1024)
	}

	cfg := Config{
		ScanID:             "bench",
		Home:               home,
		Workers:            4,
		LargeFileThreshold: 8 * 1024,
		MaxLargeFiles:      50,
		ProgressInterval:   time.Hour,
	}

	var summary protocol.Summary
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := Run(context.Background(), cfg, func(protocol.Event) error { return nil })
		if err != nil {
			b.Fatalf("Run: %v", err)
		}
		summary = got
	}
	b.StopTimer()
	if summary.ItemsFound != 60 {
		b.Fatalf("ItemsFound = %d, want 60", summary.ItemsFound)
	}
	b.ReportMetric(float64(summary.FilesScanned)*float64(b.N)/b.Elapsed().Seconds(), "files/s")
}
