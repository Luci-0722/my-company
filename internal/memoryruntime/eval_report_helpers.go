package memoryruntime

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type memoryRuntimeRatioCounter struct {
	pass  int
	total int
}

func (c *memoryRuntimeRatioCounter) add(pass bool) {
	c.total++
	if pass {
		c.pass++
	}
}

func (c *memoryRuntimeRatioCounter) merge(other memoryRuntimeRatioCounter) {
	c.pass += other.pass
	c.total += other.total
}

func (c memoryRuntimeRatioCounter) value() float64 {
	if c.total == 0 {
		return 1
	}
	return float64(c.pass) / float64(c.total)
}

func (c memoryRuntimeRatioCounter) String() string {
	return fmt.Sprintf("%d/%d %.2f", c.pass, c.total, c.value())
}

func memoryRuntimeLiveEvalReportSnippet(content string, maxRunes int) string {
	content = strings.TrimSpace(content)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(content)
	if len(runes) <= maxRunes {
		return content
	}
	return string(runes[:maxRunes]) + "\n\n...（已截断）"
}

func memoryRuntimeLiveEvalReportPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(memoryRuntimeRepositoryRoot(), filepath.FromSlash(path))
}

func memoryRuntimeRepositoryRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(wd, "go.mod")); err == nil {
			return wd
		}
		next := filepath.Dir(wd)
		if next == wd {
			return "."
		}
		wd = next
	}
}
