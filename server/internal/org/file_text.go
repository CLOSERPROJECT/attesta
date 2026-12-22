package org

import (
	"fmt"
	"strconv"
)

// PrintFiles copies v with every file as plain text: its name, size and SHA-256, without the
// fileId. For readers who may not open the file, such as those of a public Passport page.
func PrintFiles(v any) any {
	// Records read from Mongo hold maps and lists of its own types.
	return printFiles(deepCloneJSON(v))
}

func printFiles(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if text, ok := fileText(x); ok {
			return text
		}
		for key, part := range x {
			x[key] = printFiles(part)
		}
	case []any:
		for i, part := range x {
			x[i] = printFiles(part)
		}
	}
	return v
}

func fileText(facts map[string]any) (string, bool) {
	name, ok := fileName(facts)
	if !ok {
		return "", false
	}
	size, _ := floatFromAny(facts["size"])
	return fmt.Sprintf("%s (%s, SHA-256 %v)", name, fileSizeText(size), facts["sha256"]), true
}

func fileName(v any) (string, bool) {
	facts, _ := v.(map[string]any)
	if _, isFile := facts[fileIDKey]; !isFile {
		return "", false
	}
	name, ok := facts["name"].(string)
	return name, ok
}

func fileSizeText(size float64) string {
	const kb, mb = 1 << 10, 1 << 20
	if size >= mb {
		tenths := float64(int64(size/mb*10+0.5)) / 10
		return strconv.FormatFloat(tenths, 'f', -1, 64) + " MB"
	}
	return strconv.FormatInt(max(1, int64(size/kb+0.5)), 10) + " KB"
}
