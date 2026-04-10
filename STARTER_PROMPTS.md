# Starter Prompts — TUI Playbook

The harness binary handles the mechanics. These prompts get the agents
to drive it correctly.

---

## Full Autonomous Mode

```bash
codex --profile auto
```

```
Spawn a planner subagent with this requirement:

<YOUR REQUIREMENT — be specific>

After the planner finishes, follow this loop autonomously:
1. Read docs/plan.md, find the next unchecked milestone.
2. Spawn a builder subagent. The builder will:
   a. Run `./harness sprint propose <milestone-id>`
   b. Fill the contract in docs/sprints/<milestone-id>.md
   c. Spawn a reviewer subagent to approve the contract
   d. Run `./harness sprint approve <milestone-id>`
   e. Implement each acceptance criterion via TDD (red → verify-red →
      green → verify-green → commit)
   f. Run `./harness sprint complete`
   g. Update docs/plan.md, docs/progress.md, docs/status.md
3. Continue to the next milestone.
4. After all milestones, spawn a reviewer for final review.
5. Then spawn a qa subagent for edge-case testing.
6. Mark docs/status.md as COMPLETE.
```

The Stop hook drives the loop. After every turn it calls `harness next`,
parses docs/plan.md, and injects the next continuation prompt. To pause:
`HARNESS_NO_CONTINUE=1 codex` or just Ctrl+C.

---

## Interactive Mode

### 1. Plan

```
Spawn a planner subagent with this requirement: <YOUR REQUIREMENT>
```

Inspect the plan:
```
!cat docs/plan.md
```

Adjust if needed:
```
Spawn a planner subagent: revise the plan to add OAuth at milestone 5.
```

### 2. Implement One Milestone

```
Spawn a builder subagent to implement milestone-1.

The builder must:
1. Run `./harness sprint propose milestone-1`
2. Fill the contract in docs/sprints/milestone-1.md
3. Spawn a reviewer subagent to approve the contract
4. Run `./harness sprint approve milestone-1`
5. Implement via TDD: red → verify-red → green → verify-green → commit
6. Run `./harness sprint complete`
```

### 3. Inspect Sprint Contract

```
!cat docs/sprints/milestone-1.md
```

### 4. Manual Review of an In-Progress Sprint

```
Spawn a reviewer subagent to check the current sprint's progress against
its contract.
```

### 5. Final Review

```
Spawn a reviewer subagent for a full review of all changes on this branch
against docs/spec.md.
```

### 6. QA

```
Spawn a qa subagent to test all endpoints and components for edge cases.
For every bug, write a regression test using the harness TDD cycle.
```

---

## Recovery Workflows

### Stuck in a phase

```
!./harness status
```

If stuck in RED with a test that won't fail correctly:
```
Read the current test file. Rewrite it so it actually exercises behavior
that doesn't exist yet. Then run `./harness verify-red`.
```

If stuck in GREEN with a test that won't pass:
```
Read the test failure output carefully. Identify what's missing in the
implementation. Make the minimal change needed. Run `./harness verify-green`.
```

### Reset state machine (preserves git history)

```
!./harness reset
```

### Skip a blocked milestone

```
Mark milestone-N in docs/plan.md as [BLOCKED: <reason>].
Then spawn a builder for the next independent milestone.
```

---

## Inspection

```bash
!./harness status              # current phase, sprint, test
!./harness next                # what should happen next
!cat docs/plan.md              # milestone progress
!cat docs/status.md            # state snapshot
!cat docs/sprints/<id>.md      # current sprint contract
!git log --oneline -20         # recent commits
```

In the TUI:

| Command | Use |
|---------|-----|
| `/agent` | Switch between subagent threads |
| `/status` | Session model, tokens, context |
| `/diff` | Uncommitted changes |
| `/review` | Built-in review against base branch |
| `Enter` mid-turn | Inject steering |
| `Tab` mid-turn | Queue follow-up |
| `@path` | Attach file to prompt |
| `!cmd` | Run shell command |

---

## Context Management

Before `/compact`:
```
Update docs/status.md with full state: current sprint, current phase,
last commit hash, what's done, what's next, any blockers. Then I'll /compact.
```

Then: `/compact`

After compact (or `codex resume`):
```
Read docs/status.md and ./harness status. Continue from where we left off.
```

The SessionStart hook automatically loads `harness status` and
`docs/status.md` into the first turn's context, so resuming is usually
seamless.

---

## Adding a New Language

Edit `harness.toml` and add a section:

```toml
[language.rust]
test_globs   = ["*.rs"]
source_globs = ["*.rs"]
test_run     = "cargo test {test} -- --nocapture"
test_all     = "cargo test"
lint         = "cargo clippy -- -D warnings"
type_check   = "cargo check"
```

No other files change. The binary, hooks, and agents work with any
language defined in harness.toml.

---

## Disable Autonomous Loop

```bash
HARNESS_NO_CONTINUE=1 codex
```

This stops the Stop hook from injecting continuations, giving you full
manual control. Useful for debugging or carefully steered work.
