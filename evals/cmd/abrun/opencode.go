// The opencode runner exists because the plugin is published for every
// skills-aware agent, not only Claude Code, and a wording that helps one model
// is not yet evidence about the skill. Everything downstream of the session —
// the fixtures, the structural metrics, the hidden golden test — is shared with
// the claude runner, so the two differ only in which CLI writes the code.
package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// opencodeConfig is written into every arm home. It pins down what the arms are
// not allowed to differ in: no session sharing, no autoupdate mid-run, and the
// same step ceiling the claude runner passes as --max-turns. The %s slot holds
// the -shell permission line, empty without -shell.
const opencodeConfig = `{
  "$schema": "https://opencode.ai/config.json",
  "share": "disabled",
  "autoupdate": false,%s
  "agent": { "build": { "steps": %d } }
}
`

// opencodePermission returns the config line that limits bash to
// shellGoCommands under -shell go, or "" without -shell: the build agent then
// keeps opencode's default, where --auto approves every command. opencode
// applies the rules in written order, last match wins; json.Marshal sorts the
// keys and "*" sorts before every command, so the catch-all deny comes first.
func opencodePermission(shell string) string {
	if shell != shellGo {
		return ""
	}
	rules := map[string]string{"*": "deny"}
	for _, c := range shellGoCommands {
		rules[c] = "allow"
		rules[c+" *"] = "allow"
	}
	line, _ := json.Marshal(map[string]any{"bash": rules}) // a map of strings always marshals
	return "\n  \"permission\": " + string(line) + ","
}

// opencodeHomes gives every arm its own HOME and records it on the arm.
//
// opencode discovers skills from HOME-derived directories (~/.config/opencode,
// ~/.opencode, ~/.claude, ~/.agents), so the control arm needs an isolated home
// just as much as the skilled arms do: run under the operator's own home it
// would load whatever go-* skills they have installed globally and stop being a
// control. The returned cleanup removes every home and is safe to call on error.
func opencodeHomes(arms []arm, audit bool, shell, voteModel string, hooks bool) (func(), error) {
	var homes []string
	cleanup := func() {
		for _, home := range homes {
			_ = os.RemoveAll(home) // best-effort cleanup of temporary arm homes
		}
	}
	auth, err := opencodeAuth()
	if err != nil {
		return cleanup, err
	}
	for i, a := range arms {
		home, err := os.MkdirTemp("", "abrun-home-")
		if err != nil {
			return cleanup, err
		}
		homes = append(homes, home)
		if err := writeOpencodeHome(home, a.dir, auth, audit, shell, voteModel); err != nil {
			return cleanup, fmt.Errorf("prepare %s arm home: %w", a.Name, err)
		}
		if err := checkOpencodeSkills(home, a.Name, a.dir); err != nil {
			return cleanup, err
		}
		if hooks && a.dir != "" {
			if err := installOpencodePlugin(home, a.dir); err != nil {
				return cleanup, fmt.Errorf("%s arm: %w", a.Name, err)
			}
		}
		arms[i].home = home
	}
	return cleanup, nil
}

// opencodePlugin is the opencode v2 plugin that runs the plugin's Claude Code
// hooks (hooks/opencode/golang-skills.ts, hooks/helper/opencode.go).
const opencodePlugin = "hooks/opencode/golang-skills.ts"

// installOpencodePlugin links the arm's own plugin file into the home's
// global plugins directory. The plugin finds its tree by resolving the link,
// so every arm runs the hooks and helper of its own copy. An arm without the
// file fails: comparing hooked sessions with unhooked ones measures the hooks,
// not the skill text.
func installOpencodePlugin(home, armDir string) error {
	src := filepath.Join(armDir, opencodePlugin)
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("-opencode-hooks: no %s in the arm's tree: %w", opencodePlugin, err)
	}
	dir := filepath.Join(home, ".config", "opencode", "plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.Symlink(src, filepath.Join(dir, filepath.Base(src)))
}

// opencodeAuth reads the credentials opencode wrote at login. An arm home is a
// fresh HOME, so without this copy every run would fail unauthenticated. A
// missing file is not an error: the provider key can come from the environment.
func opencodeAuth() ([]byte, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("locate opencode credentials: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".local", "share", "opencode", "auth.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read opencode credentials: %w", err)
	}
	return data, nil
}

// writeOpencodeHome lays out one arm home: the shared config (with the -shell
// permission), the credentials, and the arm's skills — under audit also its
// agents, as opencode subagents.
// armDir is the materialized plugin tree, or empty for the control arm, which
// gets a home with no skills directory at all.
// opencodeCatalog reads the operator's cached model catalog; a missing one is
// not an error.
func opencodeCatalog() ([]byte, error) {
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("locate opencode model catalog: %w", err)
		}
		cache = filepath.Join(home, ".cache")
	}
	data, err := os.ReadFile(filepath.Join(cache, "opencode", "models.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

func writeOpencodeHome(home, armDir string, auth []byte, audit bool, shell, voteModel string) error {
	config := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(config, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(config, "opencode.json"), fmt.Appendf(nil, opencodeConfig, opencodePermission(shell), maxSteps), 0o644); err != nil {
		return err
	}
	// The model catalog opencode resolves -model against lives in its cache. A
	// fresh home falls back to the catalog bundled with the binary, which lacks
	// newer models, so the arm gets the one the operator's opencode has.
	if catalog, err := opencodeCatalog(); err != nil {
		return err
	} else if catalog != nil {
		cache := filepath.Join(home, ".cache", "opencode")
		if err := os.MkdirAll(cache, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(cache, "models.json"), catalog, 0o644); err != nil {
			return err
		}
	}
	data := filepath.Join(home, ".local", "share", "opencode")
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	if auth != nil {
		if err := os.WriteFile(filepath.Join(data, "auth.json"), auth, 0o600); err != nil {
			return err
		}
	}
	// opencode >=2 stores credentials in opencode.db (sqlite), not auth.json.
	// Without it an isolated home serves every model as unavailable
	// (provider.no-route), so copy the operator's database when present.
	// The -wal file goes with it: a fresh login stays there until a checkpoint,
	// and a copy without it carries stale credentials. -shm is rebuilt on open.
	if src, err := opencodeDbPath(); err == nil && src != "" {
		if _, err := copyOpencodeDb(src, data); err != nil {
			return err
		}
	}
	if armDir == "" {
		return nil
	}
	if audit {
		if err := writeOpencodeAgents(filepath.Join(config, "agent"), filepath.Join(armDir, "agents"), voteModel); err != nil {
			return err
		}
	}
	return os.CopyFS(filepath.Join(config, "skills"), os.DirFS(filepath.Join(armDir, "skills")))
}

// writeOpencodeAgents rewrites each Claude Code agent in src as an opencode
// subagent in dst. Only the description and the body carry over: the Claude
// tools list and model alias mean nothing to opencode, so the subagent runs on
// the session's model and is denied edits, as the auditor's own Limits ask.
// opencode's task tool takes no model, so a voteModel adds altValidator: the
// validator pinned to that model, for the deep mode's different-model vote.
func writeOpencodeAgents(dst, src, voteModel string) error {
	files, err := filepath.Glob(filepath.Join(src, "*.md"))
	if err != nil || len(files) == 0 {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		agent, err := opencodeAgent(data, "")
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		if err := os.WriteFile(filepath.Join(dst, filepath.Base(f)), agent, 0o644); err != nil {
			return err
		}
		if voteModel == "" || filepath.Base(f) != "go-security-validator.md" {
			continue
		}
		alt, err := opencodeAgent(data, voteModel)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		if err := os.WriteFile(filepath.Join(dst, altValidator+".md"), alt, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// altValidator is the opencode agent -vote-model adds beside go-security-validator.
const altValidator = "go-security-validator-alt"

// opencodeAgent converts one Claude Code agent file. The description is
// written as a JSON string, which YAML reads as a double-quoted scalar: the
// Claude descriptions carry ": " and backticks a plain scalar cannot hold.
// A non-empty model pins the agent to it and says so in the description.
func opencodeAgent(claude []byte, model string) ([]byte, error) {
	rest, ok := bytes.CutPrefix(claude, []byte("---\n"))
	if !ok {
		return nil, errors.New("no frontmatter")
	}
	front, body, ok := bytes.Cut(rest, []byte("\n---\n"))
	if !ok {
		return nil, errors.New("unterminated frontmatter")
	}
	var desc string
	for line := range strings.SplitSeq(string(front), "\n") {
		if v, found := strings.CutPrefix(line, "description:"); found {
			desc = strings.TrimSpace(v)
		}
	}
	if desc == "" {
		return nil, errors.New("no description")
	}
	pin := ""
	if model != "" {
		desc = "The same validator on " + model + ": start it for the vote that must come from a different model. " + desc
		pin = "model: " + model + "\n"
	}
	quoted, err := json.Marshal(desc)
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "---\ndescription: %s\n%smode: subagent\npermission:\n  edit: deny\n---\n%s", quoted, pin, body), nil
}

// opencodeDbPath returns the operator's credential database, or "" when there
// is none to copy. A missing file is not an error: the provider key can come
// from the environment.
func opencodeDbPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate opencode database: %w", err)
	}
	p := filepath.Join(home, ".local", "share", "opencode", "opencode.db")
	if _, err := os.Stat(p); err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return p, nil
}

// copyOpencodeDb copies the sqlite database file into the arm home's data
// directory. The copy preserves mode 0600 like the original.
func copyOpencodeDb(src, dstDir string) (string, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dstDir, "opencode.db")
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return "", err
	}
	wal, err := os.ReadFile(src + "-wal")
	if errors.Is(err, fs.ErrNotExist) {
		return dst, nil
	}
	if err != nil {
		return "", err
	}
	return dst, os.WriteFile(dst+"-wal", wal, 0o600)
}

// checkOpencodeSkills asserts that an arm home loads exactly the skills that arm
// is supposed to have, which is the one precondition the whole comparison rests
// on; checkArmSkills owns the comparison. It doubles as a warm-up: opencode
// installs its plugin dependencies into a fresh home on first use, and doing that
// once here keeps concurrent runs from racing on the same install.
func checkOpencodeSkills(home, armName, armDir string) error {
	out, err := opencodeCmd(opencodeSetupTimeout, home, home, "debug", "skill")
	if err == nil {
		var skills []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(out, &skills); err != nil {
			return fmt.Errorf("decode skills for %s arm: %w", armName, err)
		}
		var loaded []string
		for _, s := range skills {
			if strings.HasPrefix(s.Name, "go-") {
				loaded = append(loaded, s.Name)
			}
		}
		return checkArmSkills(armName, armDir, loaded, "")
	}
	// opencode >=2.1 removed `debug skill`; fall back to the filesystem the
	// runner itself reads (~/.config/opencode/skills) and warm the home up
	// with a cheap command so concurrent runs do not race on first install.
	if !strings.Contains(err.Error(), "Unknown subcommand") {
		return fmt.Errorf("list skills for %s arm: %w", armName, err)
	}
	loaded, ferr := homeSkillNames(home)
	if ferr != nil {
		return fmt.Errorf("list skills for %s arm: %w (fallback: %v)", armName, err, ferr)
	}
	if werr := warmOpencodeHome(home); werr != nil {
		return fmt.Errorf("warm up %s arm home: %w", armName, werr)
	}
	return checkArmSkills(armName, armDir, loaded, "")
}

// homeSkillNames lists the go-* skills present in one arm home, the same
// directory layout writeOpencodeHome creates. A directory counts only if it
// holds a SKILL.md, mirroring armSkillNames.
func homeSkillNames(home string) ([]string, error) {
	root := filepath.Join(home, ".config", "opencode", "skills")
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "go-") {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, e.Name(), "SKILL.md")); err != nil {
			continue
		}
		names = append(names, e.Name())
	}
	return names, nil
}

// warmOpencodeHome triggers opencode's first-use install in a fresh home so
// the parallel runs sharing it do not race on it.
func warmOpencodeHome(home string) error {
	_, err := opencodeCmd(opencodeSetupTimeout, home, home, "debug", "paths")
	return err
}

// opencodeSetupTimeout bounds the per-home warm-up, which downloads and installs
// opencode's plugin dependencies into a fresh HOME.
const opencodeSetupTimeout = 5 * time.Minute

func runOpencodeTurn(o options, a arm, work, prompt string) sessionTurn {
	var events string
	var log *os.File
	if o.opencodeHooks && a.Name != controlArm {
		f, err := os.CreateTemp("", "abrun-hooks-")
		if err != nil {
			return sessionTurn{err: err}
		}
		log = f
		events = f.Name()
		defer func() {
			_ = log.Close()       // read-only handle after the adapter exits
			_ = os.Remove(events) // best-effort cleanup of the event log
		}()
	}
	start := time.Now()
	out, err := opencodeSession(o, a.home, work, prompt, events)
	elapsed := time.Since(start)
	t := parseOpencodeStream(out)
	if t.steps != nil {
		t.steps.SessionMillis = elapsed.Milliseconds()
	}
	t.err = err
	if log != nil {
		// Read the original descriptor even if the workspace process replaced
		// the path. Treat telemetry as observational, never as verification.
		const limit = 1 << 20
		data, readErr := io.ReadAll(io.LimitReader(log, limit+1))
		if readErr != nil || len(data) > limit {
			t.recordHooks("unavailable")
		} else {
			t.recordHooks(string(data))
		}
	}
	return t
}

// opencodeSession runs one headless refactoring session in work under the arm's
// home. --auto approves the edits the prompt asks for, the same role
// --permission-mode acceptEdits plays for the claude runner.
func opencodeSession(o options, home, work, prompt, events string) ([]byte, error) {
	args := []string{"run", "--standalone", "--format", "json", "--auto"}
	if o.model != "" {
		args = append(args, "--model", o.model)
	}
	if o.effort != "" {
		args = append(args, "--variant", o.effort)
	}
	args = append(args, prompt)
	return opencodeRun(o.timeout, work, home, events, args...)
}

// checkOpencodeVariant confirms the model declares variant. opencode accepts
// any --variant without complaint and serves an unknown one at the model's
// default, which would make the effort recorded in the report a lie.
func checkOpencodeVariant(model, variant string) error {
	provider, _, _ := strings.Cut(model, "/")
	out, err := exec.CommandContext(context.Background(), "opencode", "models", provider, "--verbose").Output()
	if err != nil {
		return fmt.Errorf("list opencode models for %s: %w", provider, err)
	}
	variants, ok := opencodeVariants(out, model)
	if !ok {
		return exitError{2, fmt.Sprintf("opencode lists no model %q", model)}
	}
	if !slices.Contains(variants, variant) {
		return exitError{2, fmt.Sprintf("-effort %q: opencode model %s declares variants [%s]", variant, model, strings.Join(variants, ", "))}
	}
	return nil
}

// checkOpencodeModel confirms opencode lists model. opencode 2 prints one
// provider/model per line and takes no provider argument.
func checkOpencodeModel(model string) error {
	out, err := exec.CommandContext(context.Background(), "opencode", "models").Output()
	if err != nil {
		return fmt.Errorf("list opencode models: %w", err)
	}
	if !slices.Contains(strings.Fields(string(out)), model) {
		return exitError{2, fmt.Sprintf("opencode lists no model %q", model)}
	}
	return nil
}

// opencodeVariants reads the variants of model from `opencode models
// --verbose`, which prints each model's name on its own line followed by its
// metadata as a JSON object.
func opencodeVariants(listing []byte, model string) ([]string, bool) {
	_, rest, ok := bytes.Cut(append([]byte("\n"), listing...), []byte("\n"+model+"\n"))
	if !ok {
		return nil, false
	}
	var meta struct {
		Variants map[string]json.RawMessage `json:"variants"`
	}
	if err := json.NewDecoder(bytes.NewReader(rest)).Decode(&meta); err != nil {
		return nil, false
	}
	return slices.Sorted(maps.Keys(meta.Variants)), true
}

// opencodeCmd runs one opencode invocation and returns everything it wrote to
// stdout.
//
// The transcript is captured through a temporary file rather than a pipe on
// purpose: opencode exits without draining stdout, so a pipe truncates it at the
// first full buffer — 64 KiB, well under one session — and the tail that goes
// missing is exactly the part this harness reads, the final message and the last
// cost lines. The truncation is silent and still parses as NDJSON, so nothing
// downstream would notice.
func opencodeCmd(timeout time.Duration, dir, home string, args ...string) ([]byte, error) {
	return opencodeRun(timeout, dir, home, "", args...)
}

func opencodeRun(timeout time.Duration, dir, home, events string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	stdout, err := os.CreateTemp("", "abrun-transcript-")
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = stdout.Close()           // best-effort cleanup of the transcript buffer
		_ = os.Remove(stdout.Name()) // best-effort cleanup of the transcript buffer
	}()
	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, "opencode", args...)
	cmd.Dir = dir
	cmd.Env = opencodeEnv(home, dir)
	if events != "" {
		cmd.Env = append(cmd.Env, "GOLANG_SKILLS_AB_EVENTS="+events)
	}
	cmd.Stdout = stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	out, err := os.ReadFile(stdout.Name())
	if err != nil {
		return nil, fmt.Errorf("read opencode transcript: %w", err)
	}
	if ctx.Err() != nil {
		return out, fmt.Errorf("timed out after %s", timeout)
	}
	if runErr != nil {
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return out, fmt.Errorf("opencode: %w: %s", runErr, message)
		}
		if message := opencodeErrorEvent(out); message != "" {
			return out, fmt.Errorf("opencode: %w: %s", runErr, message)
		}
		return out, fmt.Errorf("opencode: %w", runErr)
	}
	return out, nil
}

// opencodeErrorEvent returns the message of the first error event in a JSON
// transcript. opencode run reports a failed session there and leaves stderr
// empty, so without it the run's error says only "exit status 1".
func opencodeErrorEvent(out []byte) string {
	for line := range bytes.Lines(out) {
		var ev struct {
			Type  string `json:"type"`
			Error struct {
				Name string `json:"name"`
				Type string `json:"type"`
				Data struct {
					Message string `json:"message"`
				} `json:"data"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(line, &ev) != nil || ev.Type != "error" {
			continue
		}
		name := ev.Error.Name
		if name == "" {
			name = ev.Error.Type
		}
		msg := ev.Error.Data.Message
		if msg == "" {
			msg = ev.Error.Message
		}
		if strings.TrimSpace(name+msg) == "" {
			continue
		}
		return strings.TrimSpace(name + ": " + msg)
	}
	return ""
}

// opencodeEnv points every path opencode derives from the environment at the
// arm's own home and the run's own scratch tree.
//
// The XDG variables are overridden alongside HOME so that an operator who sets
// them cannot leak their own config or skills into a run. PWD has to be set too,
// and it is not a formality: opencode takes its working directory from PWD and
// ignores the working directory of its own process, so with the inherited value
// left in place every session edits the repository the harness was launched from
// instead of the scratch copy — including, if it goes looking, the golden test
// it is being measured against.
func opencodeEnv(home, dir string) []string {
	return append(os.Environ(),
		"HOME="+home,
		"PWD="+dir,
		// OLDPWD would otherwise hand the session a path back to the repository.
		"OLDPWD="+dir,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"XDG_DATA_HOME="+filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME="+filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME="+filepath.Join(home, ".cache"),
		// Hook state and the usage log of -opencode-hooks stay in the arm home.
		"CLAUDE_PLUGIN_DATA="+filepath.Join(home, ".local", "share", "golang-skills"),
	)
}

// opencodeEvent is the part of one line of `opencode run --format json` the
// benchmark reads. Input stays raw because it is a different shape per tool and
// a decode failure on one tool must not drop the rest of the transcript.
type opencodeEvent struct {
	Type string `json:"type"`
	Part struct {
		CallID string                                 `json:"callID"`
		Tool   string                                 `json:"tool"`
		Text   string                                 `json:"text"`
		Cost   float64                                `json:"cost"`
		Tokens struct{ Input, Output, Reasoning int } `json:"tokens"`
		State  struct {
			Time   struct{ Start, End int64 } `json:"time"`
			Status string                     `json:"status"`
			Input  json.RawMessage            `json:"input"`
		} `json:"state"`
	} `json:"part"`
}

// OpenCode emits tool results in completion order. Calls in a single step
// can overlap, so stream order alone cannot prove a skill preceded an edit.
type opencodeCall struct {
	step        int
	start, end  int64
	skill, edit string
	success     bool
}

func parseOpencodeStream(out []byte) sessionTurn {
	t := sessionTurn{out: out}
	steps := stepStats{Tools: map[string]int{}}
	seen, fired := map[string]bool{}, map[string]bool{}
	var calls []opencodeCall
	partial := false
	for line := range bytes.Lines(out) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var ev opencodeEvent
		if json.Unmarshal(line, &ev) != nil {
			partial = true
			continue
		}
		p := ev.Part
		switch ev.Type {
		case "text":
			if p.Text != "" {
				t.final = p.Text
			}
		case "step_finish":
			steps.Turns++
			if p.Tokens.Input > 0 && p.Tokens.Output > 0 {
				steps.MeteredTurns++
				steps.InputTokens += p.Tokens.Input
				steps.OutputTokens += p.Tokens.Output
				steps.ThinkingTokens += p.Tokens.Reasoning
			}
			t.cost += p.Cost
		case "tool_use":
			if p.State.Status != "completed" && p.State.Status != "error" || seen[p.CallID] {
				continue
			}
			if p.CallID != "" {
				seen[p.CallID] = true
			}
			steps.Tools[p.Tool]++
			c := opencodeCall{step: steps.Turns, start: p.State.Time.Start, end: p.State.Time.End, success: p.State.Status == "completed"}
			var in struct{ ID, Name, Path, FilePath string }
			switch p.Tool {
			case "execute":
				partial = true // opaque code may invoke other tools
				var input struct{ Command string }
				if json.Unmarshal(p.State.Input, &input) == nil && input.Command != "" {
					t.commands++
				}
			case "bash", "shell":
				t.commands++
			case "skill", "edit", "write", "multiedit", "read":
				if json.Unmarshal(p.State.Input, &in) != nil {
					partial = true
				}
				path := cmp.Or(in.FilePath, in.Path)
				switch p.Tool {
				case "skill":
					if c.success {
						id := cmp.Or(in.ID, in.Name)
						if id == "" {
							partial = true
						}
						if c.skill = normalizeSkill(id); c.skill != "" {
							fired[c.skill] = true
						}
					}
				case "read":
					// A read alone cannot confirm the whole skill was returned.
					if filepath.Base(path) == "SKILL.md" && normalizeSkill(filepath.Base(filepath.Dir(path))) != "" {
						partial = true
					}
				default:
					if path == "" {
						partial = true
					}
					if strings.HasSuffix(path, ".go") {
						c.edit = path
					}
				}
			case "apply_patch":
				// No per-file result in this tool's input.
				partial = true
			}
			calls = append(calls, c)
		}
	}
	t.skills = sortedKeys(fired)
	if steps.Turns > 0 || len(calls) > 0 {
		t.steps = &steps
		t.routing = opencodeRouting(calls, &steps, partial)
	}
	return t
}

// earlier reports whether a call started (or a skill finished) before the
// edit. Ties at the clock's resolution leave the order unknown.
func (c opencodeCall) earlier(edit opencodeCall, finished bool) (before, known bool) {
	if c.step != edit.step {
		return c.step < edit.step, true
	}
	when := c.start
	if finished {
		when = c.end
	}
	return when < edit.start, when > 0 && edit.start > 0 && when != edit.start
}

func opencodeRouting(calls []opencodeCall, steps *stepStats, partial bool) *routingStats {
	e := routingEvidence{Version: 1, ToolEvidence: "observed", HookEvidence: "unmeasured", BeforeFirstGoEditEvidence: "not_applicable"}
	st := &routingStats{Confirmed: &e}
	first := -1
	var loads []opencodeCall
	for i, c := range calls {
		if c.skill != "" {
			loads = append(loads, c)
		}
		if c.edit == "" {
			continue
		}
		e.GoEditAttempts++
		if c.success {
			e.SuccessfulGoEdits++
		}
		if first < 0 || c.step == calls[first].step && c.start < calls[first].start {
			first = i
		}
	}
	if len(loads) > 0 {
		batch := map[string]bool{}
		for _, l := range loads {
			if l.step == loads[0].step {
				batch[l.skill] = true
			}
		}
		e.FirstLoads = sortedKeys(batch)
	}
	if partial {
		e.ToolEvidence = "partial"
	}
	if first < 0 {
		return st
	}
	if !partial {
		firstSuccessfulEdit(calls, loads, &e)
	}
	before := 0
	orderKnown, countKnown := !partial, !partial
	for i, c := range calls {
		if i == first {
			continue
		}
		earlier, known := c.earlier(calls[first], false)
		if !known {
			countKnown = false
			if c.edit != "" {
				orderKnown = false
			}
		} else if earlier {
			before++
		}
	}
	if countKnown {
		steps.BeforeFirstGoEdit = new(before)
	}
	if orderKnown {
		st.ContractFirst = new(strings.HasSuffix(calls[first].edit, "_test.go"))
	}
	for i, c := range calls {
		if c.edit == "" {
			continue
		}
		loaded := map[string]bool{}
		known := orderKnown
		for _, l := range loads {
			if earlier, ok := l.earlier(c, true); !ok {
				known = false
			} else if earlier {
				loaded[l.skill] = true
			}
		}
		if c.success && len(loaded) == 0 && known {
			e.SuccessfulGoEditsAttemptedBeforeLoad++
		}
		if !known {
			e.ToolEvidence = "partial"
		}
		if i != first {
			continue
		}
		e.BeforeFirstGoEditEvidence = "partial"
		if known {
			e.BeforeFirstGoEditEvidence = "observed"
			e.LoadsBeforeFirstGoEdit = sortedKeys(loaded)
			e.RouterBeforeFirstGoEdit = new(loaded["go-code"] || loaded["go-code-refactor"] || loaded["go-code-review"])
			e.StyleCoreBeforeFirstGoEdit = new(loaded["go-style-core"])
		}
	}
	return st
}

// Order successful operations by start time, skipping rejected attempts.
// Overlapping writes cannot establish a test-first contract.
func firstSuccessfulEdit(calls, loads []opencodeCall, e *routingEvidence) {
	var first *opencodeCall
	for i, c := range calls {
		if c.edit == "" || !c.success {
			continue
		}
		if first == nil || c.step < first.step || c.step == first.step && c.start < first.start {
			first = &calls[i]
		}
	}
	if first == nil {
		return
	}
	for i, c := range calls {
		if &calls[i] == first || c.edit == "" || !c.success {
			continue
		}
		if earlier, known := first.earlier(c, true); !known || !earlier {
			return
		}
	}
	e.TestFirstSuccess = new(strings.HasSuffix(first.edit, "_test.go"))
	loaded, unknown := false, false
	for _, l := range loads {
		switch l.skill {
		case "go-code", "go-code-refactor", "go-code-review":
			earlier, known := l.earlier(*first, true)
			loaded = loaded || known && earlier
			unknown = unknown || !known
		}
	}
	if loaded || !unknown {
		e.RouterBeforeFirstSuccess = new(loaded)
	}
}

// Use the separate adapter log. Never infer a block from
// an error message or a tool result supplied by the model.
func (t *sessionTurn) recordHooks(log string) {
	if log == "" {
		return
	}
	if t.routing == nil {
		t.routing = opencodeRouting(nil, &stepStats{}, false)
	}
	e := t.routing.Confirmed
	e.HookEvidence = "observed"
	for line := range strings.Lines(log) {
		switch strings.TrimSpace(line) {
		case "test-removed":
			e.TestRemovals++
		case "confirmed":
			e.Confirmations++
		case "before", "after", "prompt", "start", "status":
			e.HookEvents++
		case "shell-go":
			e.ToolEvidence = "partial"
			e.BeforeFirstGoEditEvidence = "partial"
			e.TestFirstSuccess, e.RouterBeforeFirstSuccess = nil, nil
			e.RouterBeforeFirstGoEdit, e.StyleCoreBeforeFirstGoEdit = nil, nil
			e.LoadsBeforeFirstGoEdit = nil
			t.routing.ContractFirst = nil
			if t.steps != nil {
				t.steps.BeforeFirstGoEdit = nil
			}
		case "route-block":
			e.AttributedGateBlocks++
		case "verify-block":
			e.VerificationBlocks++
		case "context":
			e.HookContexts++
		default:
			e.HookEvidence = "partial"
		}
	}
	if e.HookEvents == 0 {
		e.HookEvidence = "partial"
	}
}
