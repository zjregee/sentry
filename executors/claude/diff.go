package claude

import "github.com/pmezard/go-difflib/difflib"

func createUnifiedDiff(filePath string, oldText string, newText string) string {
	diff := difflib.UnifiedDiff{
		A:        difflib.SplitLines(oldText),
		B:        difflib.SplitLines(newText),
		FromFile: filePath,
		ToFile:   filePath,
		Context:  3,
	}
	text, err := difflib.GetUnifiedDiffString(diff)
	if err != nil {
		return ""
	}
	return text
}
