// Package main implements `harness`, a language-agnostic TDD enforcement
// and sprint contract gate for AI coding agents.
//
// The binary maintains a state machine in .harness/state.json:
//
//	idle → red → green → refactor → idle
//
// Each transition is gated by deterministic checks:
//
//   - red:      a target test file is declared
//   - verify-red:  the target test must FAIL (proves it's a real test)
//   - green:    transitions only after verify-red passes
//   - verify-green: the target test must PASS (proves implementation works)
//   - refactor: optional cleanup phase
//   - commit:   only allowed when full validation suite passes
//
// Sprint contracts (docs/sprints/<id>.md) are negotiated before any code is
// written, mirroring the pattern from Anthropic's harness design article.
// `sprint propose` writes a draft, `sprint approve` locks it in, and
// commits are tagged with the sprint id.
//
// The binary is language-agnostic. All language-specific commands live in
// harness.toml as templates with {file} and {test} substitutions.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

const (
	stateFile  = ".harness/state.json"
	configFile = "harness.toml"
	sprintsDir = "docs/sprints"
)

// Phase constants — single source of truth for the state machine.
const (
	PhaseIdle     = "idle"
	PhaseRed      = "red"
	PhaseGreen    = "green"
	PhaseRefactor = "refactor"
)

// State persisted to .harness/state.json. Survives session resets.
type State struct {
	Phase          string    `json:"phase"`
	Sprint         string    `json:"sprint"`
	SprintApproved bool      `json:"sprint_approved"`
	TestFile       string    `json:"test_file"`
	TestName       string    `json:"test_name"`
	Language       string    `json:"language"`
	PhaseEnteredAt time.Time `json:"phase_entered_at"`
	LastCommit     string    `json:"last_commit"`
	ConsecFails    int       `json:"consec_fails"`
}

// Language defines how to test, lint, and type-check files in one language.
// Loaded from harness.toml. {file} and {test} are substituted at runtime.
type Language struct {
	Name        string   `toml:"-"`
	TestGlobs   []string `toml:"test_globs"`
	SourceGlobs []string `toml:"source_globs"`
	TestRun     string   `toml:"test_run"`
	TestAll     string   `toml:"test_all"`
	Lint        string   `toml:"lint"`
	TypeCheck   string   `toml:"type_check"`
	WorkingDir  string   `toml:"working_dir"`
}

// Config maps language name → definition.
type Config struct {
	Languages map[string]Language `toml:"language"`
}

// ────────────────────────── Persistence ──────────────────────────

func loadConfig() (*Config, error) {
	var cfg Config
	if _, err := toml.DecodeFile(configFile, &cfg); err != nil {
		return nil, fmt.Errorf("read %s: %w", configFile, err)
	}
	for name, lang := range cfg.Languages {
		lang.Name = name
		cfg.Languages[name] = lang
	}
	return &cfg, nil
}

func loadState() (*State, error) {
	data, err := os.ReadFile(stateFile)
	if err != nil {
		if os.IsNotExist(err) {
			return &State{Phase: PhaseIdle, PhaseEnteredAt: time.Now()}, nil
		}
		return nil, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func saveState(s *State) error {
	if err := os.MkdirAll(".harness", 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(stateFile, data, 0o644)
}

// ────────────────────────── Language detection ──────────────────────────

func detectLanguage(cfg *Config, path string) *Language {
	base := filepath.Base(path)
	for name := range cfg.Languages {
		lang := cfg.Languages[name]
		for _, g := range lang.TestGlobs {
			if matched, _ := filepath.Match(g, base); matched {
				return &lang
			}
		}
		for _, g := range lang.SourceGlobs {
			if matched, _ := filepath.Match(g, base); matched {
				return &lang
			}
		}
	}
	return nil
}

func isTestFile(cfg *Config, path string) bool {
	base := filepath.Base(path)
	for _, lang := range cfg.Languages {
		for _, g := range lang.TestGlobs {
			if matched, _ := filepath.Match(g, base); matched {
				return true
			}
		}
	}
	return false
}

// ────────────────────────── Shell exec ──────────────────────────

func runShell(cmdStr, workdir string) (output string, exitCode int) {
	cmd := exec.Command("sh", "-c", cmdStr)
	if workdir != "" {
		cmd.Dir = workdir
	}
	out, err := cmd.CombinedOutput()
	if exitErr, ok := err.(*exec.ExitError); ok {
		exitCode = exitErr.ExitCode()
	} else if err != nil {
		exitCode = 1
		out = append(out, []byte("\n"+err.Error())...)
	}
	return string(out), exitCode
}

func substitute(cmd, file, test string) string {
	cmd = strings.ReplaceAll(cmd, "{file}", file)
	cmd = strings.ReplaceAll(cmd, "{test}", test)
	return cmd
}

// ────────────────────────── Commands ──────────────────────────

func cmdInit() error {
	if _, err := os.Stat(configFile); os.IsNotExist(err) {
		return fmt.Errorf("%s not found — create language definitions first", configFile)
	}
	if err := os.MkdirAll(sprintsDir, 0o755); err != nil {
		return err
	}
	state := &State{Phase: PhaseIdle, PhaseEnteredAt: time.Now()}
	if err := saveState(state); err != nil {
		return err
	}
	fmt.Println("✓ Harness initialized")
	fmt.Println("  State: idle")
	fmt.Println("  Next:  harness sprint propose <id>")
	return nil
}

func cmdStatus() error {
	state, err := loadState()
	if err != nil {
		return err
	}
	fmt.Printf("Phase:    %s\n", state.Phase)
	if state.Sprint != "" {
		approved := "no"
		if state.SprintApproved {
			approved = "yes"
		}
		fmt.Printf("Sprint:   %s (approved=%s)\n", state.Sprint, approved)
	}
	if state.TestFile != "" {
		fmt.Printf("Test:     %s", state.TestFile)
		if state.TestName != "" {
			fmt.Printf("::%s", state.TestName)
		}
		fmt.Println()
	}
	if state.Language != "" {
		fmt.Printf("Language: %s\n", state.Language)
	}
	if !state.PhaseEnteredAt.IsZero() {
		fmt.Printf("Since:    %s ago\n", time.Since(state.PhaseEnteredAt).Round(time.Second))
	}
	if state.ConsecFails > 0 {
		fmt.Printf("Fails:    %d consecutive\n", state.ConsecFails)
	}
	return nil
}

// next prints the next recommended action — used by the Stop hook to drive
// the autonomous continuation loop.
func cmdNext() error {
	state, err := loadState()
	if err != nil {
		return err
	}
	switch state.Phase {
	case PhaseIdle:
		if state.Sprint == "" {
			fmt.Println("Read docs/plan.md and pick the next unchecked milestone.")
			fmt.Println("Then: harness sprint propose <milestone-id>")
			return nil
		}
		if !state.SprintApproved {
			fmt.Printf("Sprint %s awaiting approval. Review docs/sprints/%s.md.\n", state.Sprint, state.Sprint)
			fmt.Println("Then: harness sprint approve " + state.Sprint)
			return nil
		}
		fmt.Println("Sprint approved. Pick the first behavior to test.")
		fmt.Println("Then: harness red <test-file> [test-name]")
	case PhaseRed:
		fmt.Println("RED phase. Write a failing test in:", state.TestFile)
		fmt.Println("Then: harness verify-red")
	case PhaseGreen:
		fmt.Println("GREEN phase. Write minimal implementation to pass:", state.TestFile)
		if state.TestName != "" {
			fmt.Println("Test:", state.TestName)
		}
		fmt.Println("Then: harness verify-green")
	case PhaseRefactor:
		fmt.Println("REFACTOR phase. Improve code while keeping tests green.")
		fmt.Println("Then: harness commit \"<message>\"")
	}
	return nil
}

// ────────────────────────── Sprint commands ──────────────────────────

func cmdSprintPropose(id string) error {
	state, err := loadState()
	if err != nil {
		return err
	}
	if state.Phase != PhaseIdle {
		return fmt.Errorf("cannot start sprint while in %s phase — finish or reset first", state.Phase)
	}
	if id == "" {
		return fmt.Errorf("sprint id required")
	}
	if err := os.MkdirAll(sprintsDir, 0o755); err != nil {
		return err
	}
	contractPath := filepath.Join(sprintsDir, id+".md")
	if _, err := os.Stat(contractPath); os.IsNotExist(err) {
		template := fmt.Sprintf(`# Sprint: %s

## Scope
<files to create or modify>

## Acceptance Criteria
1. <criterion 1>
2. <criterion 2>

## Done-when
<single command or test that proves completion>

## Status
PROPOSED — awaiting reviewer approval
`, id)
		if err := os.WriteFile(contractPath, []byte(template), 0o644); err != nil {
			return err
		}
	}
	state.Sprint = id
	state.SprintApproved = false
	if err := saveState(state); err != nil {
		return err
	}
	fmt.Printf("✓ Sprint %s proposed.\n", id)
	fmt.Printf("  Contract: %s\n", contractPath)
	fmt.Println("  Fill in the contract, then: harness sprint approve " + id)
	return nil
}

func cmdSprintApprove(id string) error {
	state, err := loadState()
	if err != nil {
		return err
	}
	if state.Sprint != id {
		return fmt.Errorf("sprint mismatch: current=%s, requested=%s", state.Sprint, id)
	}
	contractPath := filepath.Join(sprintsDir, id+".md")
	data, err := os.ReadFile(contractPath)
	if err != nil {
		return fmt.Errorf("read contract: %w", err)
	}
	content := string(data)
	if strings.Contains(content, "<files to create") || strings.Contains(content, "<criterion") {
		return fmt.Errorf("contract still has placeholder text — fill it in first")
	}
	if !strings.Contains(content, "## Acceptance Criteria") || !strings.Contains(content, "## Done-when") {
		return fmt.Errorf("contract missing required sections")
	}
	state.SprintApproved = true
	state.PhaseEnteredAt = time.Now()
	updated := strings.ReplaceAll(content, "PROPOSED — awaiting reviewer approval", "APPROVED — implementation in progress")
	if err := os.WriteFile(contractPath, []byte(updated), 0o644); err != nil {
		return err
	}
	if err := saveState(state); err != nil {
		return err
	}
	fmt.Printf("✓ Sprint %s approved. Begin TDD: harness red <test-file>\n", id)
	return nil
}

// ────────────────────────── TDD phase commands ──────────────────────────

func cmdRed(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: harness red <test-file> [test-name]")
	}
	state, err := loadState()
	if err != nil {
		return err
	}
	if state.Sprint == "" || !state.SprintApproved {
		return fmt.Errorf("no approved sprint — run `harness sprint propose` first")
	}
	if state.Phase != PhaseIdle && state.Phase != PhaseRefactor {
		return fmt.Errorf("cannot start RED from %s phase — commit or reset first", state.Phase)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	testFile := args[0]
	if !isTestFile(cfg, testFile) {
		return fmt.Errorf("%s does not match any language's test_globs in %s", testFile, configFile)
	}
	lang := detectLanguage(cfg, testFile)
	if lang == nil {
		return fmt.Errorf("could not detect language for %s", testFile)
	}
	state.Phase = PhaseRed
	state.TestFile = testFile
	state.TestName = ""
	if len(args) > 1 {
		state.TestName = args[1]
	}
	state.Language = lang.Name
	state.PhaseEnteredAt = time.Now()
	if err := saveState(state); err != nil {
		return err
	}
	fmt.Printf("✓ Phase: RED\n")
	fmt.Printf("  Language: %s\n", lang.Name)
	fmt.Printf("  Test:     %s", testFile)
	if state.TestName != "" {
		fmt.Printf("::%s", state.TestName)
	}
	fmt.Println()
	fmt.Println("\nWrite a failing test now. Only test files may be modified.")
	fmt.Println("When done: harness verify-red")
	return nil
}

func cmdVerifyRed() error {
	state, err := loadState()
	if err != nil {
		return err
	}
	if state.Phase != PhaseRed {
		return fmt.Errorf("not in RED phase — current: %s", state.Phase)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	lang, ok := cfg.Languages[state.Language]
	if !ok {
		return fmt.Errorf("language %q not in config", state.Language)
	}
	cmd := substitute(lang.TestRun, state.TestFile, state.TestName)
	fmt.Printf("Running: %s\n", cmd)
	output, code := runShell(cmd, lang.WorkingDir)
	fmt.Println(output)
	if code == 0 {
		state.ConsecFails++
		_ = saveState(state)
		return fmt.Errorf("verify-red FAILED: test passed unexpectedly. " +
			"In RED phase, the test MUST fail to prove it exercises behavior that doesn't exist yet")
	}
	state.Phase = PhaseGreen
	state.PhaseEnteredAt = time.Now()
	state.ConsecFails = 0
	if err := saveState(state); err != nil {
		return err
	}
	fmt.Println("\n✓ Test failed as expected. Phase: GREEN")
	fmt.Println("  Write minimal implementation. Only source files may be modified.")
	fmt.Println("  When done: harness verify-green")
	return nil
}

func cmdVerifyGreen() error {
	state, err := loadState()
	if err != nil {
		return err
	}
	if state.Phase != PhaseGreen {
		return fmt.Errorf("not in GREEN phase — current: %s", state.Phase)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	lang, ok := cfg.Languages[state.Language]
	if !ok {
		return fmt.Errorf("language %q not in config", state.Language)
	}
	cmd := substitute(lang.TestRun, state.TestFile, state.TestName)
	fmt.Printf("Running: %s\n", cmd)
	output, code := runShell(cmd, lang.WorkingDir)
	fmt.Println(output)
	if code != 0 {
		state.ConsecFails++
		_ = saveState(state)
		return fmt.Errorf("verify-green FAILED: test still failing. Implementation incomplete")
	}
	state.Phase = PhaseRefactor
	state.PhaseEnteredAt = time.Now()
	state.ConsecFails = 0
	if err := saveState(state); err != nil {
		return err
	}
	fmt.Println("\n✓ Test passed. Phase: REFACTOR")
	fmt.Println("  Optionally improve the code. Tests must stay green.")
	fmt.Println("  When done: harness commit \"<message>\"")
	return nil
}

// ────────────────────────── Commit gate ──────────────────────────

func cmdCommit(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: harness commit \"<message>\"")
	}
	state, err := loadState()
	if err != nil {
		return err
	}
	if state.Phase != PhaseGreen && state.Phase != PhaseRefactor {
		return fmt.Errorf("cannot commit from %s phase. Complete the TDD cycle first", state.Phase)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	lang, ok := cfg.Languages[state.Language]
	if !ok {
		return fmt.Errorf("language %q not in config", state.Language)
	}

	// Run full validation: lint → type-check → all tests
	checks := []struct {
		name string
		cmd  string
	}{
		{"lint", lang.Lint},
		{"type-check", lang.TypeCheck},
		{"tests", lang.TestAll},
	}
	for _, c := range checks {
		if c.cmd == "" {
			continue
		}
		fmt.Printf("→ %s: %s\n", c.name, c.cmd)
		output, code := runShell(c.cmd, lang.WorkingDir)
		if code != 0 {
			fmt.Println(output)
			state.ConsecFails++
			_ = saveState(state)
			return fmt.Errorf("commit BLOCKED: %s failed", c.name)
		}
		fmt.Printf("  ✓ %s passed\n", c.name)
	}

	// Stage and commit
	if _, code := runShell("git add -A", ""); code != 0 {
		return fmt.Errorf("git add failed")
	}
	msg := args[0]
	if state.Sprint != "" {
		msg = fmt.Sprintf("%s\n\nSprint: %s", msg, state.Sprint)
	}
	commitCmd := fmt.Sprintf("git commit -m %q", msg)
	output, code := runShell(commitCmd, "")
	if code != 0 {
		fmt.Println(output)
		return fmt.Errorf("git commit failed")
	}
	hashOut, _ := runShell("git rev-parse HEAD", "")
	state.LastCommit = strings.TrimSpace(hashOut)
	state.Phase = PhaseIdle
	state.TestFile = ""
	state.TestName = ""
	state.PhaseEnteredAt = time.Now()
	state.ConsecFails = 0
	if err := saveState(state); err != nil {
		return err
	}
	fmt.Printf("\n✓ Committed %s\n", state.LastCommit[:8])
	fmt.Println("  Phase: idle")
	fmt.Println("  Next:  harness red <test-file> (next behavior)")
	fmt.Println("    or:  harness sprint complete (if all behaviors done)")
	return nil
}

// cmdCommitMeta commits non-code files (docs, config, planning artifacts)
// without going through the TDD cycle. Verifies that no source files
// matching any language's source_globs are staged.
func cmdCommitMeta(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: harness commit-meta \"<message>\"")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	// Check what's staged
	stagedOut, code := runShell("git diff --cached --name-only", "")
	if code != 0 {
		// Stage everything if nothing is staged yet
		if _, c := runShell("git add -A", ""); c != 0 {
			return fmt.Errorf("git add failed")
		}
		stagedOut, _ = runShell("git diff --cached --name-only", "")
	}
	if strings.TrimSpace(stagedOut) == "" {
		// Try staging again
		_, _ = runShell("git add -A", "")
		stagedOut, _ = runShell("git diff --cached --name-only", "")
	}
	for _, f := range strings.Split(strings.TrimSpace(stagedOut), "\n") {
		if f == "" {
			continue
		}
		// Reject if file matches any language's source_globs
		base := filepath.Base(f)
		for _, lang := range cfg.Languages {
			for _, g := range lang.SourceGlobs {
				if matched, _ := filepath.Match(g, base); matched {
					return fmt.Errorf(
						"commit-meta BLOCKED: %s is a source file. "+
							"Use the TDD cycle (harness red → green → commit) for code changes",
						f,
					)
				}
			}
		}
	}
	msg := args[0]
	commitCmd := fmt.Sprintf("git commit -m %q", msg)
	output, code := runShell(commitCmd, "")
	if code != 0 {
		fmt.Println(output)
		return fmt.Errorf("git commit failed")
	}
	hashOut, _ := runShell("git rev-parse HEAD", "")
	fmt.Printf("✓ Meta-commit %s\n", strings.TrimSpace(hashOut)[:8])
	return nil
}

func cmdSprintComplete() error {
	state, err := loadState()
	if err != nil {
		return err
	}
	if state.Sprint == "" {
		return fmt.Errorf("no active sprint")
	}
	if state.Phase != PhaseIdle {
		return fmt.Errorf("finish current TDD cycle before completing sprint")
	}
	contractPath := filepath.Join(sprintsDir, state.Sprint+".md")
	if data, err := os.ReadFile(contractPath); err == nil {
		updated := strings.ReplaceAll(string(data),
			"APPROVED — implementation in progress",
			"COMPLETED")
		_ = os.WriteFile(contractPath, []byte(updated), 0o644)
	}
	completed := state.Sprint
	state.Sprint = ""
	state.SprintApproved = false
	if err := saveState(state); err != nil {
		return err
	}
	fmt.Printf("✓ Sprint %s completed.\n", completed)
	fmt.Println("  Next: harness sprint propose <next-id>")
	return nil
}

// ────────────────────────── Edit gate ──────────────────────────

// check-edit returns exit 0 if the file may be edited in the current phase,
// exit 2 if blocked. Used by hooks to enforce phase rules.
func cmdCheckEdit(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: harness check-edit <file>")
	}
	state, err := loadState()
	if err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	file := args[0]
	isTest := isTestFile(cfg, file)

	// In RED phase, only test files allowed
	if state.Phase == PhaseRed && !isTest {
		fmt.Fprintf(os.Stderr,
			"BLOCKED: cannot edit non-test file %s in RED phase. "+
				"Write the failing test first, then run `harness verify-red`.\n", file)
		os.Exit(2)
	}
	// In GREEN phase, test files locked
	if state.Phase == PhaseGreen && isTest && file != state.TestFile {
		fmt.Fprintf(os.Stderr,
			"BLOCKED: cannot edit test file %s in GREEN phase. "+
				"Write minimal implementation in source files only.\n", file)
		os.Exit(2)
	}
	return nil
}

// ────────────────────────── Validation ──────────────────────────

func cmdValidate(args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	target := "."
	if len(args) > 0 {
		target = args[0]
	}
	lang := detectLanguage(cfg, target)
	if lang == nil {
		// Run all configured languages
		var failed []string
		for name, l := range cfg.Languages {
			fmt.Printf("\n=== %s ===\n", name)
			if !runChecks(l) {
				failed = append(failed, name)
			}
		}
		if len(failed) > 0 {
			return fmt.Errorf("validation failed for: %s", strings.Join(failed, ", "))
		}
		fmt.Println("\n✓ All languages validated")
		return nil
	}
	if !runChecks(*lang) {
		return fmt.Errorf("validation failed for %s", lang.Name)
	}
	return nil
}

func runChecks(lang Language) bool {
	for _, c := range []struct {
		name string
		cmd  string
	}{
		{"lint", lang.Lint},
		{"type-check", lang.TypeCheck},
		{"tests", lang.TestAll},
	} {
		if c.cmd == "" {
			continue
		}
		fmt.Printf("→ %s\n", c.name)
		output, code := runShell(c.cmd, lang.WorkingDir)
		fmt.Println(output)
		if code != 0 {
			fmt.Printf("  ✗ %s failed\n", c.name)
			return false
		}
		fmt.Printf("  ✓ %s\n", c.name)
	}
	return true
}

// ────────────────────────── Reset ──────────────────────────

func cmdReset() error {
	state := &State{Phase: PhaseIdle, PhaseEnteredAt: time.Now()}
	return saveState(state)
}

// ────────────────────────── Main ──────────────────────────

func usage() {
	fmt.Fprintln(os.Stderr, `harness — TDD-enforcing language-agnostic build harness

Setup:
  harness init                       Initialize state file

Sprint contracts:
  harness sprint propose <id>        Draft a sprint contract
  harness sprint approve <id>        Lock in a contract (must be filled)
  harness sprint complete            Mark current sprint done

TDD cycle:
  harness red <test-file> [test]     Enter RED phase
  harness verify-red                 Run test, must FAIL
  harness verify-green               Run test, must PASS (auto-enters refactor)
  harness commit "<msg>"             Run full validation, atomic commit

Inspection:
  harness status                     Show current state
  harness next                       Recommend next action (used by hooks)
  harness check-edit <file>          Check if a file may be edited (exit 2 if not)
  harness validate [target]          Run lint + types + tests

Reset:
  harness reset                      Reset state to idle (does not touch git)`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "init":
		err = cmdInit()
	case "status":
		err = cmdStatus()
	case "next":
		err = cmdNext()
	case "sprint":
		if len(args) < 1 {
			err = fmt.Errorf("usage: harness sprint <propose|approve|complete> [id]")
			break
		}
		switch args[0] {
		case "propose":
			if len(args) < 2 {
				err = fmt.Errorf("usage: harness sprint propose <id>")
				break
			}
			err = cmdSprintPropose(args[1])
		case "approve":
			if len(args) < 2 {
				err = fmt.Errorf("usage: harness sprint approve <id>")
				break
			}
			err = cmdSprintApprove(args[1])
		case "complete":
			err = cmdSprintComplete()
		default:
			err = fmt.Errorf("unknown sprint command: %s", args[0])
		}
	case "red":
		err = cmdRed(args)
	case "verify-red":
		err = cmdVerifyRed()
	case "verify-green":
		err = cmdVerifyGreen()
	case "commit":
		err = cmdCommit(args)
	case "commit-meta":
		err = cmdCommitMeta(args)
	case "check-edit":
		err = cmdCheckEdit(args)
	case "validate":
		err = cmdValidate(args)
	case "reset":
		err = cmdReset()
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		usage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
