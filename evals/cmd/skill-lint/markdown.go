package main

import (
	"regexp"
	"strings"
)

// block is the prose of one paragraph, heading, list item or table row.
type block struct {
	text  string
	lines []int // source line of each byte in text
}

var (
	fenceOpen  = regexp.MustCompile("^\\s*(?:(?:[-*+]|\\d+[.)])\\s+)?(`{3,}|~{3,})[^`]*$")
	listItem   = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+`)
	singleLine = regexp.MustCompile(`^(?:#{1,6}\s|\||-{3,}\s*$)`)

	// notProse matches code spans, URLs and quoted text inside a block.
	notProse = []*regexp.Regexp{
		regexp.MustCompile("(?s)``.+?``|`[^`]+`"),
		regexp.MustCompile(`\]\([^)]*\)|https?://[^\s)>]+`),
		regexp.MustCompile(`"[^"]*"|“[^”]*”|«[^»]*»`),
	}
)

// parseBlocks splits Markdown into prose blocks. It leaves out code, block
// quotes and HTML comments, and joins wrapped lines.
func parseBlocks(text string) []block {
	var (
		blocks                     []block
		cur                        block
		fence                      string
		inComment, inList, inQuote bool
		afterBlank                 = true
	)
	flush := func() {
		if cur.text != "" {
			blocks = append(blocks, maskBlock(cur))
		}
		cur = block{}
	}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if fence != "" {
			if t := strings.TrimSpace(line); len(t) >= len(fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if m := fenceOpen.FindStringSubmatch(line); m != nil && !inComment {
			flush()
			fence, afterBlank = m[1], false
			continue
		}
		line, inComment = cutComments(line, inComment)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			inQuote, afterBlank = false, true
			continue
		}
		width := len(line) - len(strings.TrimLeft(line, " \t"))
		if strings.HasPrefix(line, "\t") {
			width = 4
		}
		if width >= 4 && afterBlank && !inList {
			continue // indented code
		}
		if strings.HasPrefix(trimmed, ">") {
			flush()
			inQuote, afterBlank = true, false
			continue
		}
		marker := listItem.FindString(trimmed)
		single := singleLine.MatchString(trimmed)
		if inQuote && marker == "" && !single {
			continue // a paragraph in a quote goes on without the > marker
		}
		if marker != "" {
			inList = true
		} else if width == 0 && afterBlank {
			inList = false
		}
		if marker != "" || single {
			flush()
		}
		if cur.text != "" {
			trimmed = "\n" + trimmed
		}
		trimmed = trimmed[len(marker):]
		cur.text += trimmed
		for range len(trimmed) {
			cur.lines = append(cur.lines, i+1)
		}
		if single {
			flush()
		}
		inQuote, afterBlank = false, false
	}
	flush()
	return blocks
}

// cutComments removes HTML comments from line. It returns true if a comment
// continues on the next line. A marker inside a code span opens no comment.
func cutComments(line string, inComment bool) (string, bool) {
	var kept strings.Builder
	for {
		if inComment {
			_, rest, ok := strings.Cut(line, "-->")
			if !ok {
				return kept.String(), true
			}
			line, inComment = rest, false
		}
		before, rest, ok := strings.Cut(line, "<!--")
		kept.WriteString(before)
		if !ok {
			return kept.String(), false
		}
		if strings.Count(kept.String(), "`")%2 == 1 {
			kept.WriteString("<!--")
			line = rest
			continue
		}
		line, inComment = rest, true
	}
}

// maskBlock replaces text that is not prose with NUL bytes, which no rule
// matches, and drops the asterisks of emphasis.
func maskBlock(b block) block {
	masked := []byte(b.text)
	for _, pattern := range notProse {
		for _, at := range pattern.FindAllIndex(masked, -1) {
			clear(masked[at[0]:at[1]])
		}
	}
	var out block
	var text strings.Builder
	for i, c := range masked {
		if c != '*' {
			text.WriteByte(c)
			out.lines = append(out.lines, b.lines[i])
		}
	}
	out.text = text.String()
	return out
}
