# Project Rules

This project uses a TDD-enforcing harness. The `harness` binary is the
single source of truth for state, phase transitions, and validation.
**Use it for every TDD cycle. Every commit goes through `harness commit`.**

## TDD Cycle — Mandatory

```
harness sprint propose <id>     ← draft a contract
harness sprint approve <id>     ← lock it in
harness red <test-file> [test]  ← enter RED phase
   ↓ write a failing test
harness verify-red              ← test must FAIL
   ↓ (auto-transitions to GREEN)
   ↓ write minimal implementation
harness verify-green            ← test must PASS
   ↓ (auto-transitions to REFACTOR)
   ↓ optional cleanup
harness commit "<message>"      ← runs full validation, atomic commit
   ↓ (back to idle, repeat for next test)
harness sprint complete         ← when all behaviors done
```

The binary blocks any out-of-order action with a clear error message.
You cannot:
- Edit source files in RED phase
- Edit test files in GREEN phase
- Commit from any phase except GREEN or REFACTOR
- Commit if lint/type-check/tests fail

If `harness verify-red` says the test passed, you wrote a bad test
(it doesn't exercise new behavior). Rewrite it.

If `harness verify-green` says the test still fails, your implementation
is incomplete or wrong.

## State Files — `docs/`

These survive `/compact` and `codex resume`. Read at turn start.
Update after every commit.

| File | Content |
|------|---------|
| `docs/spec.md` | Product spec, frozen after planning |
| `docs/plan.md` | Milestone checklist `- [ ]` / `- [x]` |
| `docs/sprints/<id>.md` | Per-sprint contracts (managed by harness binary) |
| `docs/progress.md` | Append-only build log |
| `docs/status.md` | **Lifeline.** Full snapshot for the next context window |
| `docs/decisions.md` | Architecture Decision Records |

`docs/status.md` is critical. Write it as if the next reader has zero
history: last commit hash, current sprint, current phase, what's next,
any blockers.

## Subagents

Spawn by name with explicit instructions:

| Agent | Role | Model |
|-------|------|-------|
| `planner` | Spec + milestone plan | gpt-5.4 high |
| `builder` | TDD implementation (uses harness binary) | gpt-5.2 med |
| `reviewer` | Code review, sprint contract approval | gpt-5.4 high (read-only) |
| `qa` | Edge-case testing, regression tests | gpt-5.2 med |

The reviewer is also the one who **approves sprint contracts** before
implementation begins. Builder proposes → reviewer approves → builder
implements. This mirrors the GAN-inspired pattern from Anthropic's
harness design article.

## Adding a New Language

The harness is language-agnostic. To support a new language, add a
section to `harness.toml`:

```toml
[language.foo]
test_globs   = ["*_test.foo"]
source_globs = ["*.foo"]
test_run     = "foo test {file} {test}"
test_all     = "foo test ./..."
lint         = "foo lint"
type_check   = "foo check"
```

No other files change. The binary detects language from file paths.

## Commit Format

`harness commit` automatically appends the sprint id. Provide just the
summary line:

```bash
harness commit "feat(api): add user creation endpoint"
```

Becomes:
```
feat(api): add user creation endpoint

Sprint: milestone-3
```

## Autonomous Loop

The Stop hook reads harness state via `harness next` after every turn.
If the cycle is incomplete (in any non-idle phase) or sprints/milestones
remain, it injects a continuation prompt. The loop runs until all
milestones are checked off and final review/QA passes.

To pause: set `HARNESS_NO_CONTINUE=1` or interrupt with Ctrl+C.
Resume with `codex resume --last`.
