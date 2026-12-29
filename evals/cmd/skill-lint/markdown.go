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

	inlineLink = regexp.MustCompile(`\[([^\[\]]+)\]\((?:[^()]|\([^()]*\))*\)`)
	underscore = regexp.MustCompile(`_+`)
	word       = regexp.MustCompile(`[[:alnum:]]`)

	// notProse matches code spans, URLs and quoted text inside a block.
	notProse = []*regexp.Regexp{
		regexp.MustCompile("(?s)``.+?``|`[^`]+`"),
		regexp.MustCompile(`\]\([^)]*\)|https?://[^\s)>]+`),
		regexp.MustCompile(`"[^"]*"|“[^”]*”|«[^»]*»`),
	}
)

func indentWidth(line string) int {
	width := 0
	for _, c := range line {
		switch c {
		case ' ':
			width++
		case '\t':
			width += 4 - width%4
		default:
			return width
		}
	}
	return width
}

// parseBlocks splits Markdown into prose blocks. It leaves out code, block
// quotes and HTML comments, and joins wrapped lines.
func parseBlocks(text string) []block {
	var (
		blocks             []block
		cur                block
		fence              string
		fenceBase          int
		inComment, inQuote bool
		listIndents        = []int{0} // content column of each enclosing list item
		ticks              int
		afterBlank         = true
	)
	flush := func() {
		if cur.text != "" {
			blocks = append(blocks, maskBlock(cur))
		}
		cur = block{}
	}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		width := indentWidth(line)
		if fence != "" {
			if t := strings.TrimSpace(line); width < fenceBase+4 && len(t) >= len(fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		raw := strings.TrimSpace(line)
		if !inComment && raw != "" {
			for width < listIndents[len(listIndents)-1] {
				listIndents = listIndents[:len(listIndents)-1]
			}
			base := listIndents[len(listIndents)-1]
			if width >= base+4 && afterBlank {
				continue
			}
			if m := fenceOpen.FindStringSubmatch(line); m != nil && width < base+4 {
				flush()
				fenceBase = base
				if marker := listItem.FindString(raw); marker != "" {
					fenceBase = width + len(marker)
					listIndents = append(listIndents, fenceBase)
				}
				fence, afterBlank, ticks = m[1], false, 0
				continue
			}
		}
		if listItem.MatchString(raw) || singleLine.MatchString(raw) {
			ticks = 0
		}
		line, inComment, ticks = cutComments(line, inComment, ticks)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			inQuote, afterBlank, ticks = false, true, 0
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			flush()
			inQuote, afterBlank, ticks = true, false, 0
			continue
		}
		marker := listItem.FindString(trimmed)
		single := singleLine.MatchString(trimmed)
		if inQuote && marker == "" && !single {
			continue // a paragraph in a quote goes on without the > marker
		}
		if marker != "" {
			listIndents = append(listIndents, width+len(marker))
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
			ticks = 0
		}
		inQuote, afterBlank = false, false
	}
	flush()
	return blocks
}

// cutComments removes HTML comments from line. It returns true if a comment
// continues on the next line. A marker inside a code span opens no comment.
func cutComments(line string, inComment bool, ticks int) (string, bool, int) {
	var kept strings.Builder
	for {
		if inComment {
			_, rest, ok := strings.Cut(line, "-->")
			if !ok {
				return kept.String(), true, 0
			}
			line, inComment = rest, false
		}
		i := strings.IndexAny(line, "`<")
		if i < 0 {
			return kept.String() + line, false, ticks
		}
		kept.WriteString(line[:i])
		line = line[i:]
		if ticks == 0 && strings.HasPrefix(line, "<!--") {
			line, inComment = line[4:], true
			continue
		}
		n := 1
		if line[0] == '`' {
			n = len(line) - len(strings.TrimLeft(line, "`"))
			switch ticks {
			case 0:
				ticks = n
			case n:
				ticks = 0
			}
		}
		kept.WriteString(line[:n])
		line = line[n:]
	}
}

// maskBlock replaces text that is not prose with NUL bytes, which no rule
// matches, and drops emphasis markers.
func maskBlock(b block) block {
	masked := []byte(b.text)
	// Keep the visible label. Mark the delimiters and target for removal
	// alongside emphasis so offsets still refer to the original lines.
	for _, at := range inlineLink.FindAllSubmatchIndex(masked, -1) {
		masked[at[0]] = '*'
		for i := at[3]; i < at[1]; i++ {
			masked[i] = '*'
		}
	}
	for _, pattern := range notProse {
		for _, at := range pattern.FindAllIndex(masked, -1) {
			clear(masked[at[0]:at[1]])
		}
	}
	// Keep underscores within identifiers. Pair only runs of equal length.
	open := make(map[int]int)
	for _, at := range underscore.FindAllIndex(masked, -1) {
		i, j := at[0], at[1]
		if start, ok := open[j-i]; ok && (j == len(masked) || !word.Match(masked[j:j+1])) {
			for k := range j - i {
				masked[start+k], masked[i+k] = '*', '*'
			}
			delete(open, j-i)
		} else if i == 0 || !word.Match(masked[i-1:i]) {
			open[j-i] = i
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
