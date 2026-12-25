package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// blockStats counts the calls the plugin's gates blocked and the session
// repeated. A block is confirmed when an ID ties it to one call. A nil
// *blockStats means the trace held no tool calls to read or the report predates
// the field, never zero blocks.
type blockStats struct {
	// Evidence is "observed" when every call has a readable result and every
	// line parsed. "partial" makes each count a lower bound.
	Evidence     string `json:"evidence"`
	Routing      int    `json:"routing"`
	Verification int    `json:"verification"`
	// Retried counts blocked calls that the session sent again with the same
	// tool and the same action. A changed command or edit is not a retry.
	Retried int `json:"retried"`
	// Unlinked counts blocks that no ID ties to a call: which call they
	// stopped is unknown, so they are in no other count.
	Unlinked int `json:"unlinked"`
	// Events holds one entry per block, confirmed or not. A report that counts
	// blocks but has no events predates the field.
	Events []blockEvent `json:"events,omitempty"`
}

// blockEvent says why a call was blocked and, separately, whether the call is
// known. It keeps no command, path or hook text.
type blockEvent struct {
	Kind   string   `json:"kind"`             // routing, verification or unknown
	Cause  string   `json:"cause"`            // one of the cause constants
	Skills []string `json:"skills,omitempty"` // what the message says to load
	Linked bool     `json:"linked"`
}

const (
	routingMarker      = "golang-skills routing gate:"
	verificationMarker = "golang-skills verification gate:"

	gateRouting      = "routing"
	gateVerification = "verification"

	causeMissingSkill  = "missing_skill"
	causeCompacted     = "compacted_skill" // loaded once, then lost to a compaction
	causeVerifierFirst = "verifier_first"  // the receipt check must run alone first
	causeUnknown       = "unknown"
)

var skillName = regexp.MustCompile("`(?:[a-z0-9-]+:)?(go-[a-z-]+)`")

// gateBlock reads the cause from text that starts with a gate's message.
func gateBlock(text string) (blockEvent, bool) {
	text = strings.TrimSpace(text)
	e := blockEvent{Cause: causeUnknown}
	var need string // the part that names the missing skills
	switch {
	case strings.HasPrefix(text, routingMarker):
		e.Kind = gateRouting
		for _, before := range []string{"issing: ", "but not: "} {
			if _, after, ok := strings.Cut(text, before); ok {
				need, _, _ = strings.Cut(after, "\n")
				e.Cause = causeMissingSkill
				break
			}
		}
		if e.Cause != causeUnknown && strings.Contains(text, "this session was compacted") {
			e.Cause = causeCompacted
		}
	case strings.HasPrefix(text, verificationMarker):
		e.Kind = gateVerification
		switch {
		case strings.Contains(text, "before verifying Go work, load the "):
			_, after, _ := strings.Cut(text, "load the ")
			need, _, _ = strings.Cut(after, " skill")
			e.Cause = causeMissingSkill
		case strings.Contains(text, "before repeating checks for the last Go edit"):
			e.Cause = causeVerifierFirst
		}
	default:
		return blockEvent{}, false
	}
	for _, m := range skillName.FindAllStringSubmatch(need, -1) {
		e.Skills = append(e.Skills, m[1])
	}
	slices.Sort(e.Skills)
	return e, true
}

// resultBlock reads the error a blocked call returns:
// "PreToolUse:Bash hook error: [hook command]: message". Only the hook's own
// message counts, not a marker that it or a command quotes.
func resultBlock(text string) (blockEvent, bool) {
	if !strings.HasPrefix(text, "PreToolUse:") {
		return blockEvent{}, false
	}
	for _, before := range []string{"]: ", " hook error: "} {
		for _, marker := range []string{routingMarker, verificationMarker} {
			if _, message, ok := strings.Cut(text, before+marker); ok {
				return gateBlock(marker + message)
			}
		}
	}
	return blockEvent{}, false
}

// hookBlock reads a PreToolUse hook event that exited with 2. An event without
// any text can be any plugin's, so its cause stays unknown.
func hookBlock(texts ...string) (blockEvent, bool) {
	for _, text := range texts {
		if e, ok := gateBlock(text); ok {
			return e, true
		}
	}
	if strings.TrimSpace(strings.Join(texts, "")) == "" {
		return blockEvent{Kind: causeUnknown, Cause: causeUnknown}, true
	}
	return blockEvent{}, false
}

// class groups the blocks that a trace without IDs cannot tell apart.
func (e blockEvent) class() string {
	return e.Kind + " " + e.Cause + " " + strings.Join(e.Skills, ",")
}

// claudeBlocks reads the gate blocks from a claude stream-json transcript.
// The hook event and the call's result describe one block, and usually only
// the result carries the call's ID.
func claudeBlocks(out []byte) *blockStats {
	type call struct {
		action            string
		resolved, blocked bool
	}
	s := &blockStats{Evidence: "observed"}
	calls := map[string]*call{}
	waiting := map[string]int{} // blocked actions not repeated yet
	early := map[string]blockEvent{}
	seen := map[string]bool{}
	// Blocks without a call ID: from hook events and from results.
	hooks, orphans := map[string][]blockEvent{}, map[string][]blockEvent{}
	fromResult := map[string]int{} // confirmed blocks whose hook event may lack the ID
	tools := 0
	once := func(uuid, line string) bool {
		key := uuid
		if key == "" {
			key = line
		}
		first := !seen[key]
		seen[key] = true
		return first
	}
	block := func(c *call, e blockEvent) {
		c.blocked = true
		e.Linked = true
		s.Events = append(s.Events, e)
		waiting[c.action]++
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e struct {
			Type      string `json:"type"`
			Subtype   string `json:"subtype"`
			HookEvent string `json:"hook_event"`
			HookName  string `json:"hook_name"`
			ToolUseID string `json:"tool_use_id"`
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
			pre := e.HookEvent == "PreToolUse" || strings.HasPrefix(e.HookName, "PreToolUse")
			if !pre || e.ExitCode == nil || *e.ExitCode != 2 {
				continue
			}
			ev, ok := hookBlock(e.Stderr, e.Output, e.Stdout)
			if !ok || !once(e.UUID, line) {
				continue
			}
			c := calls[e.ToolUseID]
			switch {
			case e.ToolUseID == "" || ev.Kind == causeUnknown:
				hooks[ev.class()] = append(hooks[ev.class()], ev)
			case c == nil:
				early[e.ToolUseID] = ev
			case !c.blocked:
				block(c, ev)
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
				if ev, ok := early[b.ID]; ok {
					block(c, ev)
					delete(early, b.ID)
				}
			case "tool_result":
				success, valid := successfulClaudeToolResult(b.IsError, b.Content)
				ev, blocked := blockEvent{}, false
				if valid && !success {
					ev, blocked = resultBlock(resultText(b.Content))
				}
				c := calls[b.ToolUseID]
				if c == nil {
					s.Evidence = "partial"
					if blocked && once(cmp.Or(b.ToolUseID, e.UUID), line) {
						orphans[ev.class()] = append(orphans[ev.class()], ev)
					}
					continue
				}
				if c.resolved {
					continue
				}
				if !valid {
					s.Evidence = "partial"
					continue
				}
				c.resolved = true
				if blocked && !c.blocked {
					block(c, ev)
					fromResult[ev.class()]++
				}
			}
		}
	}
	for _, c := range calls {
		if !c.resolved {
			s.Evidence = "partial"
		}
	}
	for _, ev := range s.Events {
		if ev.Kind == gateRouting {
			s.Routing++
		} else {
			s.Verification++
		}
	}
	for _, id := range slices.Sorted(maps.Keys(early)) {
		orphans[early[id].class()] = append(orphans[early[id].class()], early[id])
	}
	// A hook event and a result of one class can be the same block, so only
	// the larger surplus is certain to be further blocks.
	spare := 0 // confirmed blocks without a readable hook event of their own
	unknown := hooks[blockEvent{Kind: causeUnknown, Cause: causeUnknown}.class()]
	delete(hooks, blockEvent{Kind: causeUnknown, Cause: causeUnknown}.class())
	classes := map[string]bool{}
	for _, m := range []map[string][]blockEvent{hooks, orphans} {
		for class := range m {
			classes[class] = true
		}
	}
	for class := range fromResult {
		classes[class] = true
	}
	for _, class := range slices.Sorted(maps.Keys(classes)) {
		events, linked := hooks[class], fromResult[class]
		surplus := events[min(linked, len(events)):]
		if len(orphans[class]) > len(surplus) {
			spare += len(orphans[class]) - len(surplus)
			surplus = orphans[class]
		}
		spare += max(0, linked-len(events))
		s.Events = append(s.Events, surplus...)
		s.Unlinked += len(surplus)
	}
	unknown = unknown[min(spare, len(unknown)):]
	s.Events = append(s.Events, unknown...)
	s.Unlinked += len(unknown)
	if s.Unlinked > 0 {
		s.Evidence = "partial"
	}
	if tools == 0 && len(s.Events) == 0 {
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
		sum.Events = append(sum.Events, s.Events...)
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
		line = fmt.Sprintf("gate blocks: %.2f/session over %d session(s): routing %d, verification %d, repeated calls %d",
			float64(blocks)/float64(full), full, observed.Routing, observed.Verification, observed.Retried)
	}
	if some > 0 {
		line += fmt.Sprintf("; partial traces %d: at least routing %d, verification %d, unlinked %d", some, partial.Routing, partial.Verification, partial.Unlinked)
	}
	if none > 0 {
		line += fmt.Sprintf("; unmeasured %d", none)
	}
	return line + causesText(addBlocks(&observed, &partial))
}

// causesText lists each cause with its confirmed and unlinked blocks. Blocks
// without an event come from an older report, which kept no cause.
func causesText(s *blockStats) string {
	linked, unlinked := map[string]int{}, map[string]int{}
	known := 0
	for _, e := range s.Events {
		name := e.Kind + " " + e.Cause
		if len(e.Skills) > 0 {
			name += " (" + strings.Join(e.Skills, ", ") + ")"
		}
		linked[name] += 0 // the name is listed even without a confirmed block
		if e.Linked {
			linked[name]++
			known++
		} else {
			unlinked[name]++
		}
	}
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(linked)) {
		parts = append(parts, fmt.Sprintf("%s: %d confirmed, %d unlinked", name, linked[name], unlinked[name]))
	}
	if old := s.Routing + s.Verification - known; old > 0 {
		parts = append(parts, fmt.Sprintf("not recorded: %d confirmed", old))
	}
	if len(parts) == 0 {
		return ""
	}
	return "; causes: " + strings.Join(parts, "; ")
}
