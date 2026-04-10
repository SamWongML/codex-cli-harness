# `harness` Binary — Command Reference

A language-agnostic TDD enforcement and sprint contract gate. Single
static binary, no runtime dependencies.

## Build

```bash
cd tools/harness
go mod tidy
go build -o ../../harness
```

The binary lives at the project root as `./harness`.

## State

- `harness.toml` — language definitions (you write this)
- `.harness/state.json` — phase, sprint, test (binary manages this)
- `docs/sprints/<id>.md` — per-sprint contracts (binary creates templates)

## Commands

### Setup

```
harness init
```
Creates `.harness/state.json`, `docs/sprints/`. Requires `harness.toml`
to exist first.

### Inspection

```
harness status                      Show current phase, sprint, test, language
harness next                        Print next recommended action (used by hooks)
harness --help                      Full usage
```

### Sprint contracts

```
harness sprint propose <id>         Create docs/sprints/<id>.md from template
harness sprint approve <id>         Lock contract (verifies template is filled)
harness sprint complete             Mark current sprint COMPLETED
```

### TDD cycle

```
harness red <test-file> [test-name] Enter RED phase, declare target test
harness verify-red                  Run target test; must FAIL to advance to GREEN
harness verify-green                Run target test; must PASS to advance to REFACTOR
harness commit "<message>"          Run lint+types+tests, atomic git commit, back to idle
```

### Non-TDD commits (planning, docs)

```
harness commit-meta "<message>"     Commit non-source files (rejected if any
                                    file matches a language source_glob)
```

### Validation

```
harness validate [target]           Run lint + type-check + all-tests for the
                                    detected language, or for all languages if
                                    no target given
```

### Edit gate (used by hooks)

```
harness check-edit <file>           Exit 0 if file may be edited in current
                                    phase, exit 2 if blocked
```

### Reset

```
harness reset                       Reset state to idle (does not touch git)
```

## Phase Rules

| Phase | Allowed edits | Allowed transitions |
|-------|---------------|---------------------|
| `idle` | any file | `red` (with sprint) |
| `red` | only files matching `test_globs` | `verify-red` → `green` |
| `green` | only files NOT matching `test_globs` (and the locked test file) | `verify-green` → `refactor` |
| `refactor` | any file | `commit` → `idle` |

## Exit Codes

- `0` — success
- `1` — error (bad usage, missing config, command failure)
- `2` — phase rule violation (used by `check-edit` for hook integration)

## harness.toml Schema

```toml
[language.<name>]
test_globs   = ["pattern1", "pattern2"]    # globs for test files (basename match)
source_globs = ["pattern1"]                # globs for source files
test_run     = "command {file} {test}"     # run a single test
test_all     = "command"                   # run all tests
lint         = "command"                   # optional
type_check   = "command"                   # optional
working_dir  = ""                          # optional, runs commands from this dir
```

Substitutions in command templates:
- `{file}` → the test file path from `harness red <file>`
- `{test}` → the test name from `harness red <file> <name>` (may be empty)

## Example Session

```bash
# Setup
./harness init

# Plan a sprint
./harness sprint propose user-creation
# (edit docs/sprints/user-creation.md)
./harness sprint approve user-creation

# TDD cycle for first behavior
./harness red tests/test_users.py test_create_user
# (write the failing test)
./harness verify-red          # confirms test FAILS
# (write minimal implementation)
./harness verify-green        # confirms test PASSES
./harness commit "feat(users): add create user endpoint"

# Repeat for next behavior
./harness red tests/test_users.py test_duplicate_email_rejected
# ... etc

# Complete the sprint
./harness sprint complete
```

## Integration with Codex CLI

The hooks in `.codex/hooks/` call this binary:

- `session_start.py` calls `harness status` to load context
- `prompt_guard.py` calls `harness status` to surface current phase
- `turn_end.py` calls `harness next` to drive autonomous continuation
- `post_bash.py` parses harness error messages to surface remediation hints

The binary itself is independent — you can use it without Codex by
running the commands manually.
