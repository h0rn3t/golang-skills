package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// shellCommand is one simple command of a Bash text. The gate reads commands
// and never runs them, so expansions other than substitutions stay literal.
type shellCommand struct {
	words []string
	input []string // here-documents and here-strings on standard input
	files []string // output redirection targets
	from  int      // 1-based index of the command piped into this one, else 0
}

// shellParser reads the parts of the Bash grammar that decide which text
// runs: quotes, comments, operators, redirections, here-documents and
// substitutions. Text in quotes or in a here-document is data, except for the
// substitutions in it that Bash runs.
type shellParser struct {
	s       string
	i       int
	pending []hereDoc
	out     []shellCommand
	tries   int // arithmetic attempts, capped: nested failures would double the work
}

// hereDoc waits for the newline before its body.
type hereDoc struct {
	delimiter string
	literal   bool // quoted delimiter: Bash runs no substitution in the body
	stripTabs bool
	store     func(body string)
}

var errUnclosed = errors.New("unclosed quotation or substitution")

// parseShell returns the simple commands of text. A substitution's commands
// come before the command that uses them.
func parseShell(text string) ([]shellCommand, error) {
	p := &shellParser{s: text}
	for {
		if err := p.list(); err != nil {
			return nil, err
		}
		if p.i >= len(p.s) {
			return p.out, nil
		}
		p.i++ // a ")" that ends a case pattern
	}
}

func (p *shellParser) has(prefix string) bool { return strings.HasPrefix(p.s[p.i:], prefix) }

// list reads commands up to an unmatched ")" or the end of the text.
func (p *shellParser) list() error {
	cmd := &shellCommand{}
	end := func(pipe bool) {
		if len(cmd.words)+len(cmd.files)+len(cmd.input) > 0 {
			p.out = append(p.out, *cmd)
		}
		cmd = &shellCommand{}
		if pipe {
			cmd.from = len(p.out)
		}
	}
	for p.i < len(p.s) {
		switch c := p.s[p.i]; {
		case c == ' ' || c == '\t' || c == '\r':
			p.i++
		case p.has("\\\n"):
			p.i += 2
		case c == '#':
			comment, _, _ := strings.Cut(p.s[p.i:], "\n")
			p.i += len(comment)
		case c == '\n':
			p.i++
			p.hereBodies()
			if cmd.from == 0 || len(cmd.words) > 0 { // else the pipeline goes on
				end(false)
			}
		case p.has("&>"):
			p.i++
		case c == ';' || c == '&' || c == '|':
			end(p.operator())
		case c == ')':
			end(false)
			return nil
		case p.has("((") && p.arithmetic():
		case c == '(':
			end(false)
			p.i++
			if err := p.nested(); err != nil {
				return err
			}
		case c == '<' || c == '>':
			if err := p.redirect(cmd); err != nil {
				return err
			}
		default:
			start := p.i
			w, _, err := p.word()
			if err != nil {
				return err
			}
			// Digits that touch a redirection are its file descriptor.
			if p.i < len(p.s) && (p.s[p.i] == '<' || p.s[p.i] == '>') && strings.Trim(p.s[start:p.i], "0123456789") == "" {
				continue
			}
			cmd.words = append(cmd.words, w)
		}
	}
	p.hereBodies()
	end(false)
	return nil
}

// operator skips ; & | or a doubled form and reports whether it is a pipe.
func (p *shellParser) operator() bool {
	pipe := p.has("|") && !p.has("||")
	p.i++
	if p.i < len(p.s) && strings.IndexByte(";&|", p.s[p.i]) >= 0 && !p.has("&>") {
		p.i++
	}
	return pipe
}

// nested reads a list and the ")" that closes it.
func (p *shellParser) nested() error {
	if err := p.list(); err != nil {
		return err
	}
	if p.i >= len(p.s) {
		return errUnclosed
	}
	p.i++
	return nil
}

// arithmetic skips a (( … )) expression, whose << and # are operators. It
// reports false, and moves nothing, when the text is two nested subshells.
func (p *shellParser) arithmetic() bool {
	if p.tries++; p.tries > 100 {
		return false
	}
	i, out := p.i, len(p.out)
	depth := 0
	p.i += 2
	for p.i < len(p.s) {
		switch {
		case p.has("$(") || p.has("`"):
			if _, err := p.substitution(); err != nil {
				p.i = len(p.s)
			}
			continue
		case p.has("("):
			depth++
		case p.has("))") && depth == 0:
			p.i += 2
			return true
		case p.has(")"):
			if depth--; depth < 0 {
				p.i = len(p.s)
				continue
			}
		}
		p.i++
	}
	p.i, p.out = i, p.out[:out]
	return false
}

// redirect reads one redirection with its target or here-document word.
func (p *shellParser) redirect(cmd *shellCommand) error {
	switch {
	case p.has("<<<"):
		p.i += 3
		p.blanks()
		w, _, err := p.word()
		cmd.input = append(cmd.input, w)
		return err
	case p.has("<<"):
		p.i += 2
		doc := hereDoc{stripTabs: p.has("-")}
		if doc.stripTabs {
			p.i++
		}
		p.blanks()
		w, quoted, err := p.word()
		at := len(cmd.input)
		cmd.input = append(cmd.input, "")
		doc.delimiter, doc.literal = w, quoted
		doc.store = func(body string) { cmd.input[at] = body } // cmd may have ended: its copy shares input
		p.pending = append(p.pending, doc)
		return err
	case p.has("<(") || p.has(">("):
		p.i += 2
		cmd.words = append(cmd.words, "/dev/fd")
		return p.nested()
	}
	output := p.has(">")
	p.i++
	for p.i < len(p.s) && strings.IndexByte(">|&", p.s[p.i]) >= 0 {
		p.i++
	}
	p.blanks()
	w, _, err := p.word()
	if output && w != "" {
		cmd.files = append(cmd.files, w)
	}
	return err
}

func (p *shellParser) blanks() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

// hereBodies reads the bodies of the here-documents that wait for this line.
func (p *shellParser) hereBodies() {
	for _, doc := range p.pending {
		var body strings.Builder
		for p.i < len(p.s) {
			line, _, _ := strings.Cut(p.s[p.i:], "\n")
			p.i = min(p.i+len(line)+1, len(p.s))
			if doc.stripTabs {
				line = strings.TrimLeft(line, "\t")
			}
			if line == doc.delimiter {
				break
			}
			body.WriteString(line + "\n")
		}
		if !doc.literal {
			sub := &shellParser{s: body.String()}
			_, _ = sub.quoted(0) // Bash rejects a broken substitution, so none of it runs
			p.absorb(sub.out)
		}
		doc.store(body.String())
	}
	p.pending = nil
}

// absorb appends another parser's commands.
func (p *shellParser) absorb(cmds []shellCommand) {
	base := len(p.out)
	for _, c := range cmds {
		if c.from > 0 {
			c.from += base
		}
		p.out = append(p.out, c)
	}
}

// word reads one word and reports whether any part of it was quoted.
func (p *shellParser) word() (string, bool, error) {
	var b strings.Builder
	quoted := false
	for p.i < len(p.s) {
		c := p.s[p.i]
		var text string
		var err error
		switch {
		case strings.IndexByte(" \t\r\n;&|()<>", c) >= 0:
			return b.String(), quoted, nil
		case p.has("\\\n"):
			p.i += 2
		case c == '\\':
			quoted = true
			text = p.s[min(p.i+1, len(p.s)):min(p.i+2, len(p.s))]
			p.i = min(p.i+2, len(p.s))
		case c == '\'':
			quoted = true
			j := strings.IndexByte(p.s[p.i+1:], '\'')
			if j < 0 {
				return "", false, errUnclosed
			}
			text = p.s[p.i+1 : p.i+1+j]
			p.i += j + 2
		case c == '"':
			quoted = true
			p.i++
			text, err = p.quoted('"')
		case p.has("$(") || p.has("${") || c == '`':
			text, err = p.substitution()
		default:
			text = p.s[p.i : p.i+1]
			p.i++
		}
		if err != nil {
			return "", false, err
		}
		b.WriteString(text)
	}
	return b.String(), quoted, nil
}

// quoted reads double-quoted text up to end, or to the end of the text when
// end is 0, as in a here-document.
func (p *shellParser) quoted(end byte) (string, error) {
	var b strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == end && end != 0:
			p.i++
			return b.String(), nil
		case c == '\\' && p.i+1 < len(p.s):
			if next := p.s[p.i+1]; strings.IndexByte("$`\"\\\n", next) < 0 {
				b.WriteByte(c)
				b.WriteByte(next)
			} else if next != '\n' {
				b.WriteByte(next)
			}
			p.i += 2
		case p.has("$(") || p.has("${") || c == '`':
			text, err := p.substitution()
			if err != nil {
				return "", err
			}
			b.WriteString(text)
		default:
			b.WriteByte(c)
			p.i++
		}
	}
	if end != 0 {
		return "", errUnclosed
	}
	return b.String(), nil
}

// substitution reads $(…), `…`, $((…)) or ${…} and records the commands in
// it. It returns the output where the text alone shows it, as for
// $(cat <<'EOF' …), else a placeholder.
func (p *shellParser) substitution() (string, error) {
	first := len(p.out)
	switch {
	case p.has("${"):
		for p.i += 2; p.i < len(p.s); {
			switch {
			case p.has("}"):
				p.i++
				return "${}", nil
			case p.has("$(") || p.has("${") || p.has("`"):
				if _, err := p.substitution(); err != nil {
					return "", err
				}
			case p.has(`"`):
				p.i++
				if _, err := p.quoted('"'); err != nil {
					return "", err
				}
			case p.has("\\"):
				p.i += 2
			default:
				p.i++
			}
		}
		return "", errUnclosed
	case p.has("`"):
		var body strings.Builder
		for p.i++; ; p.i++ {
			if p.i >= len(p.s) {
				return "", errUnclosed
			}
			if p.s[p.i] == '`' {
				break
			}
			if p.s[p.i] == '\\' && p.i+1 < len(p.s) && strings.IndexByte("`\\$", p.s[p.i+1]) >= 0 {
				p.i++
			}
			body.WriteByte(p.s[p.i])
		}
		p.i++
		cmds, err := parseShell(body.String())
		if err != nil {
			return "", err
		}
		p.absorb(cmds)
	default:
		p.i++
		if p.has("((") && p.arithmetic() {
			return "0", nil
		}
		p.i++
		// The here-documents of the outer line start after this substitution.
		outer := p.pending
		p.pending = nil
		if err := p.nested(); err != nil {
			return "", err
		}
		p.pending = outer
	}
	if len(p.out) == first+1 {
		if text, ok := literalOutput(p.out, first); ok {
			return strings.TrimRight(text, "\n"), nil
		}
	}
	return "$()", nil
}

// literalOutput is what command i prints, when its text alone shows it: echo,
// printf, and cat or tee that copy literal input.
func literalOutput(cmds []shellCommand, i int) (string, bool) {
	args := unwrap(cmds[i].words)
	if len(args) == 0 {
		return "", false
	}
	switch filepath.Base(args[0]) {
	case "echo", "printf":
		return strings.ReplaceAll(strings.Join(args[1:], " "), `\n`, "\n") + "\n", true
	case "cat":
		if slices.ContainsFunc(args[1:], func(a string) bool { return a == "-" || !strings.HasPrefix(a, "-") }) {
			return "", false
		}
		return literalInput(cmds, i)
	case "tee":
		return literalInput(cmds, i)
	}
	return "", false
}

// literalInput is the text command i reads from standard input, when known.
func literalInput(cmds []shellCommand, i int) (string, bool) {
	if len(cmds[i].input) > 0 {
		return cmds[i].input[len(cmds[i].input)-1], true
	}
	if from := cmds[i].from; from > 0 {
		return literalOutput(cmds, from-1)
	}
	return "", false
}

// shellScript splits the arguments of bash, sh and the like: the -c text, or
// the script file with its arguments. With neither, the shell reads its
// standard input.
func shellScript(args []string) (text string, inline bool, script []string) {
	stdin := false
	for len(args) > 0 && len(args[0]) > 1 && (args[0][0] == '-' || args[0][0] == '+') {
		opt := args[0]
		args = args[1:]
		if opt == "--" {
			break
		}
		if strings.HasPrefix(opt, "--") {
			if opt == "--rcfile" || opt == "--init-file" {
				args = args[min(1, len(args)):]
			}
			continue
		}
		inline = inline || opt[0] == '-' && strings.Contains(opt, "c")
		stdin = stdin || opt[0] == '-' && strings.Contains(opt, "s")
		if strings.ContainsAny(opt, "oO") {
			args = args[min(1, len(args)):]
		}
	}
	if inline {
		return strings.Join(args[:min(1, len(args))], ""), true, nil
	}
	if stdin {
		return "", false, nil
	}
	return "", false, args
}
