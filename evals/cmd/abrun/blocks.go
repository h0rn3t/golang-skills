package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// blockStats counts the calls the plugin's gates blocked and the session
// repeated. A block is confirmed by the error result of the blocked call, so
// it is tied to one call by its ID. A nil *blockStats means the trace held no
// tool calls to read or the report predates the field, never zero blocks.
type blockStats struct {
	// Evidence is "observed" when every call has a readable result and every
	// line parsed. "partial" makes each count a lower bound.
	Evidence     string `json:"evidence"`
	Routing      int    `json:"routing"`
	Verification int    `json:"verification"`
	// Retried counts blocked calls that the session sent again with the same
	// tool and the same action. A changed command or edit is not a retry.
	Retried int `json:"retried"`
	// Unlinked counts blocking hook events beyond the confirmed calls: which
	// call they stopped is unknown, so they are in no other count.
	Unlinked int `json:"unlinked"`
	// CauseUnknown counts confirmed blocks whose cause the trace cannot judge.
	// The trace holds no proof that a block was needless, so today it is every
	// confirmed block; none may be reported as a false one.
	CauseUnknown int `json:"cause_unknown"`
}

const (
	routingMarker      = "golang-skills routing gate:"
	verificationMarker = "golang-skills verification gate:"
)

// claudeBlocks reads the gate blocks from a claude stream-json transcript.
func claudeBlocks(out []byte) *blockStats {
	type call struct {
		action   string
		resolved bool
	}
	s := &blockStats{Evidence: "observed"}
	calls := map[string]*call{}
	waiting := map[string]int{} // blocked actions not repeated yet
	hooks := map[string]bool{}
	hookBlocks, tools := 0, 0
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e struct {
			Type      string `json:"type"`
			Subtype   string `json:"subtype"`
			HookEvent string `json:"hook_event"`
			HookName  string `json:"hook_name"`
			UUID      string `json:"uuid"`
			Output    string `json:"output"`
			Stdout    string `json:"stdout"`
			Stderr    string `json:"stderr"`
			ExitCode  *int   `json:"exit_code"`
			// Some system events carry a plain string here.
			Message json.RawMessage `json:"message"`
		}
		if json.Unmarshal([]byte(line), &e) != nil {
			s.Evidence = "partial"
			continue
		}
		if e.Type == "system" && e.Subtype == "hook_response" {
			text := e.Output + e.Stdout + e.Stderr
			pre := e.HookEvent == "PreToolUse" || strings.HasPrefix(e.HookName, "PreToolUse")
			key := e.UUID
			if key == "" {
				key = line
			}
			if pre && !hooks[key] && e.ExitCode != nil && *e.ExitCode == 2 && (strings.Contains(text, routingMarker) || strings.Contains(text, verificationMarker)) {
				hooks[key] = true
				hookBlocks++
			}
			continue
		}
		if e.Type != "assistant" && e.Type != "user" {
			continue
		}
		var message struct {
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(e.Message, &message) != nil {
			s.Evidence = "partial"
			continue
		}
		var blocks []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			IsError   json.RawMessage `json:"is_error"`
			Content   json.RawMessage `json:"content"`
		}
		// A message whose content is plain text has no calls.
		if json.Unmarshal(message.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			switch b.Type {
			case "tool_use":
				if b.ID == "" {
					tools++
					s.Evidence = "partial"
					continue
				}
				if calls[b.ID] != nil {
					continue // the same call emitted again
				}
				tools++
				c := &call{action: b.Name + "\x00" + callAction(b.Name, b.Input)}
				calls[b.ID] = c
				if waiting[c.action] > 0 {
					waiting[c.action]--
					s.Retried++
				}
			case "tool_result":
				c := calls[b.ToolUseID]
				if c == nil {
					s.Evidence = "partial"
					continue
				}
				if c.resolved {
					continue
				}
				success, valid := successfulClaudeToolResult(b.IsError, b.Content)
				if !valid {
					s.Evidence = "partial"
					continue
				}
				c.resolved = true
				if success {
					continue
				}
				// Only the hook's own error starts this way. A command that fails
				// after printing the marker, such as a grep, is not a block.
				text := resultText(b.Content)
				if !strings.HasPrefix(text, "PreToolUse:") {
					continue
				}
				switch {
				case strings.Contains(text, verificationMarker):
					s.Verification++
				case strings.Contains(text, routingMarker):
					s.Routing++
				default:
					continue // another plugin's hook
				}
				waiting[c.action]++
			}
		}
	}
	for _, c := range calls {
		if !c.resolved {
			s.Evidence = "partial"
		}
	}
	confirmed := s.Routing + s.Verification
	s.CauseUnknown = confirmed
	if hookBlocks > confirmed {
		s.Unlinked = hookBlocks - confirmed
		s.Evidence = "partial"
	}
	if tools == 0 && hookBlocks == 0 {
		return nil
	}
	return s
}

// callAction is what a call does: the command of a Bash call, whose
// description can change between attempts, or the whole input otherwise.
func callAction(tool string, input json.RawMessage) string {
	if tool == "Bash" {
		var in struct {
			Command string `json:"command"`
		}
		if json.Unmarshal(input, &in) == nil {
			return strings.TrimSpace(in.Command)
		}
	}
	var v any
	if json.Unmarshal(input, &v) != nil {
		return string(input)
	}
	canonical, _ := json.Marshal(v) // a decoded JSON value always encodes
	return string(canonical)
}

// resultText is the text of a tool result: a string or a list of text blocks.
func resultText(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}
	var blocks []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(content, &blocks) // the caller has validated the shape
	var b strings.Builder
	for _, block := range blocks {
		b.WriteString(block.Text)
	}
	return b.String()
}

// addBlocks folds a later turn's counts into an earlier turn's. A turn without
// a reading leaves the sum a lower bound.
func addBlocks(a, b *blockStats) *blockStats {
	if a == nil && b == nil {
		return nil
	}
	sum := blockStats{Evidence: "observed"}
	for _, s := range []*blockStats{a, b} {
		if s == nil {
			sum.Evidence = "partial"
			continue
		}
		if s.Evidence != "observed" {
			sum.Evidence = "partial"
		}
		sum.Routing += s.Routing
		sum.Verification += s.Verification
		sum.Retried += s.Retried
		sum.Unlinked += s.Unlinked
		sum.CauseUnknown += s.CauseUnknown
	}
	return &sum
}

// blocksLine renders an arm's gate blocks. The rate covers only fully read
// sessions; partial ones are a lower bound and unmeasured ones are named.
func blocksLine(rep report, armName string) string {
	var observed, partial blockStats
	var full, some, none int
	for _, r := range rep.Results {
		if r.Arm != armName {
			continue
		}
		var s *blockStats
		if r.Routing != nil && r.Routing.Confirmed != nil {
			s = r.Routing.Confirmed.Blocks
		}
		switch {
		case s == nil:
			none++
		case s.Evidence == "observed":
			full++
			observed = *addBlocks(&observed, s)
		default:
			some++
			partial = *addBlocks(&partial, s)
		}
	}
	if full+some == 0 {
		return fmt.Sprintf("gate blocks: unmeasured in %d session(s)", none)
	}
	line := "gate blocks: no fully read session"
	if full > 0 {
		blocks := observed.Routing + observed.Verification
		line = fmt.Sprintf("gate blocks: %.2f/session over %d session(s): routing %d, verification %d, repeated calls %d, cause unknown %d",
			float64(blocks)/float64(full), full, observed.Routing, observed.Verification, observed.Retried, observed.CauseUnknown)
	}
	if some > 0 {
		line += fmt.Sprintf("; partial traces %d: at least routing %d, verification %d, unlinked %d", some, partial.Routing, partial.Verification, partial.Unlinked)
	}
	if none > 0 {
		line += fmt.Sprintf("; unmeasured %d", none)
	}
	return line
}
