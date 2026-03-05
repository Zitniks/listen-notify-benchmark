package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type concurrencyKey struct {
	writers int
	mode    string
}

func main() {
	inPath := flag.String("in", "", "path to go test -bench output file")
	outPath := flag.String("out", "", "optional output markdown file path")
	flag.Parse()

	if *inPath == "" {
		fmt.Fprintln(os.Stderr, "usage: benchreport -in bench_output.txt [-out report.md]")
		os.Exit(1)
	}

	inFile, err := os.Open(*inPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open input: %v\n", err)
		os.Exit(1)
	}
	defer inFile.Close()

	var lines []string
	scanner := bufio.NewScanner(inFile)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "read input: %v\n", err)
		os.Exit(1)
	}

	// Парсим специализированные бенчмарки конкурентной записи.
	concurrencyRe := regexp.MustCompile(`^BenchmarkConcurrentWritesWithAndWithoutTrigger/writers=(\d+)/(with_trigger|without_trigger)-\d+\s+\d+\s+\d+\s+ns/op\s+(\d+)\s+ops/sec`)
	concurrency := make(map[concurrencyKey]int)

	for _, line := range lines {
		m := concurrencyRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		writers := atoiSafe(m[1])
		mode := m[2]
		ops := atoiSafe(m[3])
		concurrency[concurrencyKey{writers: writers, mode: mode}] = ops
	}

	var b strings.Builder
	now := time.Now().Format(time.RFC3339)

	fmt.Fprintf(&b, "## 📄 Benchmark report\n\n")
	fmt.Fprintf(&b, "_Generated at %s_\n\n", now)

	if len(concurrency) > 0 {
		fmt.Fprintf(&b, "### ⚖️ Concurrent writes with/without trigger\n\n")
		fmt.Fprintf(&b, "| writers | with trigger ops/sec | without trigger ops/sec | delta |\n")
		fmt.Fprintf(&b, "|--------:|---------------------:|-------------------------:|------:|\n")

		seenWriters := map[int]struct{}{}
		for key := range concurrency {
			seenWriters[key.writers] = struct{}{}
		}
		for _, writers := range sortedKeys(seenWriters) {
			withOps := concurrency[concurrencyKey{writers: writers, mode: "with_trigger"}]
			withoutOps := concurrency[concurrencyKey{writers: writers, mode: "without_trigger"}]
			delta := ""
			if withOps > 0 && withoutOps > 0 {
				diff := float64(withoutOps-withOps) / float64(withoutOps) * 100
				delta = fmt.Sprintf("~%.0f%% slower", diff)
			}
			fmt.Fprintf(&b, "| %7d | %21d | %23d | %s |\n", writers, withOps, withoutOps, delta)
		}

		fmt.Fprintf(&b, "\n---\n\n")
	}

	fmt.Fprintf(&b, "### Raw output\n\n```text\n")
	for _, line := range lines {
		fmt.Fprintln(&b, line)
	}
	fmt.Fprintf(&b, "```\n")

	if err := os.MkdirAll("reports", 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir reports: %v\n", err)
		os.Exit(1)
	}

	if *outPath == "" {
		ts := time.Now().Format("20060102_150405")
		*outPath = filepath.Join("reports", "bench_report_"+ts+".md")
	}

	if err := os.WriteFile(*outPath, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write report: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Report written to %s\n", *outPath)
}

func atoiSafe(s string) int {
	var n int
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			break
		}
		n = n*10 + int(ch-'0')
	}
	return n
}

func sortedKeys(m map[int]struct{}) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}

