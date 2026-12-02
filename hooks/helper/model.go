package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"slices"
)

// transcriptTail bounds the read: the newest assistant message sits near
// the end, and a long session's transcript runs to megabytes.
const transcriptTail = 1 << 20

// skillModel is the model behind a Skill event, "" for any other tool or
// when nothing names one: the payload's model field, which Claude Code sends
// on SessionStart only and not always, else the model of the last assistant
// message in transcript_path, so a /model switch counts. An edit never pays
// for the transcript read.
func (e event) skillModel() string {
	if e.str("tool_name") != "Skill" {
		return ""
	}
	if m := e.str("model"); m != "" {
		return m
	}
	return transcriptModel(e.str("transcript_path"))
}

// transcriptModel is the model of the last assistant message in the JSONL
// transcript at path, read from its last transcriptTail bytes. Messages
// Claude Code writes itself carry the model "<synthetic>" and are skipped.
func transcriptModel(path string) string {
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }() // read only: a close error loses nothing
	if info, err := f.Stat(); err == nil && info.Size() > transcriptTail {
		if _, err := f.Seek(-transcriptTail, io.SeekEnd); err != nil {
			return ""
		}
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return ""
	}
	for _, line := range slices.Backward(bytes.Split(data, []byte("\n"))) {
		var entry struct {
			Type    string `json:"type"`
			Message struct {
				Model string `json:"model"`
			} `json:"message"`
		}
		// A line cut by the seek, or any other line that does not decode,
		// is passed over.
		if json.Unmarshal(line, &entry) != nil || entry.Type != "assistant" {
			continue
		}
		if m := entry.Message.Model; m != "" && m != "<synthetic>" {
			return m
		}
	}
	return ""
}
