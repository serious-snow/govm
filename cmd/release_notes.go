package cmd

import (
	"net/url"
	"strings"
	"unicode"

	"github.com/google/go-github/v66/github"
)

func (a *application) printGovmReleaseNotes(release *github.RepositoryRelease) {
	if highlights := govmReleaseHighlights(release.GetBody()); len(highlights) != 0 {
		a.Println("本版变化：")
		for _, highlight := range highlights {
			a.Printf("  - %s\n", highlight)
		}
	}
	a.Printf("完整发布说明：https://github.com/serious-snow/govm/releases/tag/%s\n", url.PathEscape(release.GetTagName()))
}

// Read only the curated section, keeping remote Markdown and terminal controls out of the summary.
func govmReleaseHighlights(body string) []string {
	var highlights []string
	inHighlights := false
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if !inHighlights {
			inHighlights = line == "## 用户可见变更"
			continue
		}
		if strings.HasPrefix(line, "#") {
			break
		}
		highlight, ok := strings.CutPrefix(line, "- ")
		if !ok || len(highlight) > 512 || strings.ContainsFunc(highlight, func(r rune) bool { return !unicode.IsPrint(r) || r == unicode.ReplacementChar }) {
			continue
		}
		highlights = append(highlights, highlight)
		if len(highlights) == 3 {
			break
		}
	}
	return highlights
}
