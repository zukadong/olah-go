package model

import (
	"sort"
	"testing"
)

func TestFileStatsSort(t *testing.T) {
	stats := FileStats{
		{FilePath: "c.bin", ATime: 300, MTime: 100, Size: 500},
		{FilePath: "a.bin", ATime: 100, MTime: 100, Size: 1000},
		{FilePath: "b.bin", ATime: 200, MTime: 100, Size: 200},
	}

	sort.Sort(stats)

	if stats[0].FilePath != "a.bin" {
		t.Errorf("expected first element a.bin, got %s", stats[0].FilePath)
	}
	if stats[1].FilePath != "b.bin" {
		t.Errorf("expected second element b.bin, got %s", stats[1].FilePath)
	}
	if stats[2].FilePath != "c.bin" {
		t.Errorf("expected third element c.bin, got %s", stats[2].FilePath)
	}
}

func TestFileStatsSortByMTime(t *testing.T) {
	stats := FileStats{
		{FilePath: "b.bin", ATime: 100, MTime: 200, Size: 100},
		{FilePath: "a.bin", ATime: 100, MTime: 100, Size: 100},
	}

	sort.Sort(stats)

	if stats[0].FilePath != "a.bin" {
		t.Errorf("expected first element a.bin, got %s", stats[0].FilePath)
	}
}

func TestFileStatsSortBySize(t *testing.T) {
	stats := FileStats{
		{FilePath: "small.bin", ATime: 100, MTime: 100, Size: 100},
		{FilePath: "large.bin", ATime: 100, MTime: 100, Size: 1000},
	}

	sort.Sort(stats)

	// Same ATime and MTime, larger size comes first
	if stats[0].FilePath != "large.bin" {
		t.Errorf("expected first element large.bin, got %s", stats[0].FilePath)
	}
}
