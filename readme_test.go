package fatura

import (
	"os"
	"strings"
	"testing"
)

func extractFencedCodeBlocks(text string) ([]string, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var blocks []string
	var current []string
	inBlock := false
	for _, line := range lines {
		if strings.HasPrefix(line, "```") {
			if !inBlock {
				inBlock = true
				current = []string{line}
				continue
			}
			current = append(current, line)
			blocks = append(blocks, strings.Join(current, "\n"))
			current = nil
			inBlock = false
			continue
		}
		if inBlock {
			current = append(current, line)
		}
	}
	return blocks, !inBlock
}

func headingCounts(text string) [3]int {
	var counts [3]int
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "### "):
			counts[2]++
		case strings.HasPrefix(line, "## "):
			counts[1]++
		case strings.HasPrefix(line, "# "):
			counts[0]++
		}
	}
	return counts
}

func TestReadmeParity(t *testing.T) {
	enBytes, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	trBytes, err := os.ReadFile("README.tr.md")
	if err != nil {
		t.Fatalf("read README.tr.md: %v", err)
	}
	en := string(enBytes)
	tr := string(trBytes)

	if !strings.Contains(en, "README.tr.md") {
		t.Error("README.md must link to README.tr.md at the top")
	}
	if !strings.Contains(tr, "README.md") {
		t.Error("README.tr.md must link to README.md at the top")
	}
	if got, want := headingCounts(tr), headingCounts(en); got != want {
		t.Errorf("heading counts differ: tr=%v en=%v", got, want)
	}

	enBlocks, enBalanced := extractFencedCodeBlocks(en)
	trBlocks, trBalanced := extractFencedCodeBlocks(tr)
	if !enBalanced {
		t.Error("README.md has unbalanced fenced code blocks")
	}
	if !trBalanced {
		t.Error("README.tr.md has unbalanced fenced code blocks")
	}
	if len(enBlocks) != len(trBlocks) {
		t.Fatalf("code block counts differ: en=%d tr=%d", len(enBlocks), len(trBlocks))
	}
	for index := range enBlocks {
		if enBlocks[index] != trBlocks[index] {
			t.Fatalf("code block #%d differs between README files", index+1)
		}
	}
}
