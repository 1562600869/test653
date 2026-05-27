package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type fileInfo struct {
	path string
	size int64
}

type extStats struct {
	ext   string
	count int64
	total int64
}

func parseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if len(s) == 0 {
		return 0, nil
	}
	s = strings.ToUpper(s)
	mult := int64(1)
	if len(s) >= 2 {
		suffix := s[len(s)-2:]
		switch suffix {
		case "KB":
			mult = 1024
			s = s[:len(s)-2]
		case "MB":
			mult = 1024 * 1024
			s = s[:len(s)-2]
		case "GB":
			mult = 1024 * 1024 * 1024
			s = s[:len(s)-2]
		default:
			if len(s) >= 1 && s[len(s)-1:] == "B" {
				s = s[:len(s)-1]
			}
		}
	} else if len(s) >= 1 && s[len(s)-1:] == "B" {
		s = s[:len(s)-1]
	}
	var val int64
	_, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &val)
	if err != nil {
		return 0, fmt.Errorf("invalid size format: %q", s)
	}
	return val * mult, nil
}

func humanSize(n int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)
	switch {
	case n >= TB:
		return fmt.Sprintf("%.2f TB", float64(n)/float64(TB))
	case n >= GB:
		return fmt.Sprintf("%.2f GB", float64(n)/float64(GB))
	case n >= MB:
		return fmt.Sprintf("%.2f MB", float64(n)/float64(MB))
	case n >= KB:
		return fmt.Sprintf("%.2f KB", float64(n)/float64(KB))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func main() {
	dir := flag.String("dir", ".", "directory to scan")
	exclude := flag.String("exclude", "", "comma-separated list of directories to exclude")
	minSize := flag.String("min-size", "0", "minimum file size to include (e.g. 1KB, 10MB, 1GB)")
	flag.Parse()

	minBytes, err := parseSize(*minSize)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	excludeMap := map[string]bool{}
	if *exclude != "" {
		for _, d := range strings.Split(*exclude, ",") {
			d = strings.TrimSpace(d)
			if d != "" {
				excludeMap[d] = true
			}
		}
	}

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error resolving path: %v\n", err)
		os.Exit(1)
	}

	extMap := map[string]*extStats{}
	var files []fileInfo
	var totalSize int64
	var totalCount int64

	err = filepath.WalkDir(absDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(absDir, path)
			if rel == "." {
				return nil
			}
			segments := strings.Split(rel, string(filepath.Separator))
			for _, seg := range segments {
				if excludeMap[seg] {
					return fs.SkipDir
				}
			}
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}

		size := info.Size()
		if minBytes > 0 && size < minBytes {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if ext == "" {
			ext = "(no ext)"
		}

		st, ok := extMap[ext]
		if !ok {
			st = &extStats{ext: ext}
			extMap[ext] = st
		}
		st.count++
		st.total += size

		files = append(files, fileInfo{path: path, size: size})
		totalSize += size
		totalCount++

		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error walking directory: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("========================================")
	fmt.Printf("  Directory Scan: %s\n", absDir)
	fmt.Println("========================================")
	fmt.Println()

	fmt.Printf("Total Files : %d\n", totalCount)
	fmt.Printf("Total Size  : %s\n", humanSize(totalSize))
	fmt.Println()

	var exts []*extStats
	for _, st := range extMap {
		exts = append(exts, st)
	}
	sort.Slice(exts, func(i, j int) bool {
		return exts[i].total > exts[j].total
	})

	fmt.Println("--- By Extension (sorted by total size) ---")
	fmt.Printf("%-15s %10s %15s %10s\n", "Extension", "Count", "Total Size", "% of Total")
	fmt.Println(strings.Repeat("-", 55))
	for _, st := range exts {
		pct := float64(0)
		if totalSize > 0 {
			pct = float64(st.total) / float64(totalSize) * 100
		}
		fmt.Printf("%-15s %10d %15s %9.1f%%\n", st.ext, st.count, humanSize(st.total), pct)
	}
	fmt.Println()

	sort.Slice(files, func(i, j int) bool {
		return files[i].size > files[j].size
	})
	topN := 10
	if len(files) < topN {
		topN = len(files)
	}

	fmt.Println("--- Top 10 Largest Files ---")
	fmt.Printf("%10s  %s\n", "Size", "Path")
	fmt.Println(strings.Repeat("-", 70))
	for i := 0; i < topN; i++ {
		fmt.Printf("%10s  %s\n", humanSize(files[i].size), files[i].path)
	}
}
