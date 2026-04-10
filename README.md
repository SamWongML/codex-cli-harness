# TDD Harness for Codex CLI

A language-agnostic, TDD-enforcing harness that lets Codex CLI run
autonomously for hours while mechanically guaranteeing test-first
development and atomic commits.

The centerpiece is a small Go binary (`harness`) that maintains a TDD
state machine and gates every transition. The binary, hooks, and
subagents are language-agnostic — only `harness.toml` carries
language-specific commands.

## Why a Binary?

Models don't follow TDD reliably. Even with explicit instructions,
Codex defaults to writing implementation first, then tests. AGENTS.md
rules can be ignored. Hook scripts in Python work but lack persistent
state and can't enforce a real state machine.

A compiled binary solves all of this:

- **Deterministic state machine** — phase transitions are gated by
  actual command execution, not by what the agent claims.
- **Single source of truth** — `.harness/state.json` survives `/compact`,
  `codex resume`, crashes, and switching subagents.
- **Atomic commit gate** — `harness commit` runs lint + types + all-tests
  before committing. If any fail, no commit.
- **Edit gate** — `harness check-edit <file>` returns exit 2 if a file
  may not be edited in the current phase.
- **Cross-language** — one binary handles Python, TypeScript, Go, Rust,
  Ruby, Java — anything you put in harness.toml.

## Architecture

```
                  ┌──────────────────────────────────┐
                  │     Codex CLI TUI (you)           │
                  └────────────────┬─────────────────┘
                                   │
        ┌──────────────────────────┼──────────────────────────┐
        ▼                          ▼                          ▼
  ┌───────────┐             ┌───────────┐             ┌───────────┐
  │  planner  │             │  builder  │             │ reviewer  │
  │ gpt-5.4   │             │ gpt-5.2   │             │ gpt-5.4   │
  │ writes    │             │ uses      │             │ approves  │
  │ spec/plan │             │ harness   │             │ contracts │
  └───────────┘             │ binary    │             │ + reviews │
                            └─────┬─────┘             │ code      │
                                  │                   └───────────┘
                                  ▼
                      ┌─────────────────────┐
                      │   harness binary    │
                      │   ┌──────────────┐  │
                      │   │ state.json   │  │
                      │   ├──────────────┤  │
                      │   │ idle         │  │
                      │   │  ↓ red       │  │
                      │   │  ↓ verify-red│  │
                      │   │  ↓ green     │  │
                      │   │  ↓verify-grn │  │
                      │   │  ↓ refactor  │  │
                      │   │  ↓ commit    │  │
                      │   │ idle         │  │
                      │   └──────────────┘  │
                      └─────────────────────┘
                                  ▲
                                  │ uses
                      ┌───────────┴───────────┐
                      │     harness.toml      │
                      │  (only lang-specific  │
                      │   file in the system) │
                      └───────────────────────┘
```

The Stop hook closes the loop:

```
turn ends → Stop hook calls `harness next`
              ↓
          phase = idle, sprint = none, milestones remain?
              ↓ yes
          Stop hook injects: "Spawn builder for milestone N"
              ↓
          builder runs `harness sprint propose`
              ↓
          ... TDD cycles ...
              ↓
          phase = idle, sprint complete, more milestones?
              ↓ yes — loop continues
              ↓ no  — Stop hook injects: "Spawn reviewer"
                       ↓
                       review APPROVED → Stop hook: "Spawn qa"
                       ↓
                       qa complete → Stop hook: approve stop
```

## File Map

```
harness.toml                     ← Language definitions (the ONLY language-
│                                  specific file in the entire harness)
│
tools/harness/
├── main.go                      ← The Go binary source (~830 lines)
├── go.mod                       ← Single dep: BurntSushi/toml
└── README.md                    ← Binary command reference
│
AGENTS.md                        ← Root rules, references the binary
│
.codex/
├── config.toml                  ← Profiles (impl/quick/auto), subagent limits
├── hooks.json                   ← Event → script wiring
├── hooks/
│   ├── session_start.py         ← Loads `harness status` + docs/status.md
│   ├── prompt_guard.py          ← Blocks destructive ops, surfaces phase
│   ├── turn_end.py              ← Autonomous continuation driver
│   └── post_bash.py             ← Surfaces harness/test failure hints
└── agents/
    ├── planner.toml             ← Spec + milestone plan generation
    ├── builder.toml             ← TDD-driven implementation (uses binary)
    ├── reviewer.toml            ← Sprint contract approval + code review
    └── qa.toml                  ← Edge-case testing, regression tests
│
docs/                            ← Durable state (survives /compact + resume)
├── spec.md                      ← Product spec (frozen after planning)
├── plan.md                      ← Milestone checklist
├── sprints/<id>.md              ← Per-sprint contracts (managed by binary)
├── progress.md                  ← Append-only build log
├── status.md                    ← State snapshot — lifeline across resets
└── decisions.md                 ← Architecture Decision Records
│
.harness/                        ← Binary state (you usually gitignore this)
└── state.json                   ← Phase, sprint, test, language, last commit
│
bootstrap.sh                     ← One-time setup (builds binary, init dirs)
STARTER_PROMPTS.md               ← TUI playbook
README.md                        ← This file
```

## Quick Start

```bash
# 1. Install Codex CLI
npm i -g @openai/codex

# 2. Clone or copy this harness into your project root

# 3. Edit harness.toml — adjust language commands for your project

# 4. One-time setup: builds the Go binary, scaffolds dirs
bash bootstrap.sh

# 5. Verify
./harness status

# 6. Launch
codex                       # interactive
codex --profile auto        # autonomous

# 7. In the TUI:
> Spawn a planner subagent with this requirement: <your idea>
```

## TDD State Machine

The binary enforces this state machine:

```
                ┌──────────┐
                │   idle   │◄────────────────┐
                └────┬─────┘                 │
                     │ harness red           │
                     ▼                       │
                ┌──────────┐                 │
                │   red    │                 │
                └────┬─────┘                 │
       only test      │                      │
       files allowed  │ harness verify-red   │
                     ▼ (test must FAIL)      │
                ┌──────────┐                 │
                │  green   │                 │
                └────┬─────┘                 │
       only source   │                       │
       files allowed │ harness verify-green  │
                     ▼ (test must PASS)      │
                ┌──────────┐                 │
                │ refactor │                 │
                └────┬─────┘                 │
                     │ harness commit        │
                     │ (lint+types+tests OK) │
                     └──────────────────────►┘
```

Each transition is mechanically gated:

- `harness red <test-file>` requires phase = idle or refactor.
- `harness verify-red` runs the test; if it passes, refuses to advance.
- `harness verify-green` runs the test; if it fails, refuses to advance.
- `harness commit` runs lint, type-check, all-tests; if any fail, no commit.

You cannot lie to the binary. The state machine is the law.

## Sprint Contract Pattern

From the Anthropic harness design article:

> Before each sprint, the generator and evaluator negotiated a sprint
> contract — agreeing on what 'done' looked like for that chunk of work
> before any code was written.

The harness implements this:

```
1. builder: harness sprint propose milestone-3
   → creates docs/sprints/milestone-3.md with template
2. builder: edits the contract — fills scope, criteria, done-when
3. builder: spawns reviewer
4. reviewer: reads docs/sprints/milestone-3.md, approves or rejects
5. builder: harness sprint approve milestone-3
   → binary verifies template placeholders are filled, locks state
6. builder: TDD cycles for each acceptance criterion
7. builder: harness sprint complete
   → marks contract COMPLETED in markdown
```

The contract is immutable once approved. Scope changes require a new
sprint. This forces decomposition discipline.

## Hook Detail

| Hook | Event | Mechanism | Purpose |
|------|-------|-----------|---------|
| `session_start.py` | SessionStart | `additionalContext` JSON stdout | Loads `harness status` + docs/status.md into first turn |
| `prompt_guard.py` | UserPromptSubmit | Exit 2 to block; JSON for context | Blocks `rm docs/`, `git commit -m`, etc. Surfaces phase. |
| `turn_end.py` | Stop | `decision: "block"` + `reason` | **Autonomous continuation driver** — calls `harness next`, parses plan, injects next step. |
| `post_bash.py` | PostToolUse(Bash) | `systemMessage` JSON stdout | Detects harness/test failures, surfaces remediation hints. |

## Adding a New Language

Add a section to `harness.toml`:

```toml
[language.rust]
test_globs   = ["*.rs"]
source_globs = ["*.rs"]
test_run     = "cargo test {test} -- --nocapture"
test_all     = "cargo test"
lint         = "cargo clippy -- -D warnings"
type_check   = "cargo check"
```

**That's it.** No code changes anywhere. The binary detects language by
matching globs against file basenames. The builder subagent picks up the
new language automatically.

## Design Sources

- **Anthropic — [Harness design for long-running apps][anthropic]**
  - GAN-inspired generator/evaluator separation → builder + reviewer subagents
  - Sprint contracts negotiated before implementation → `harness sprint propose/approve`
  - Hard per-criterion thresholds → reviewer scoring + commit gate
  - Durable memory via files → docs/ directory
  - Context resets with structured handoff → docs/status.md + SessionStart hook

- **OpenAI — [Run long-horizon tasks with Codex][openai]**
  - Durable project memory via markdown
  - Validation loops: implement → test → fix → commit
  - Milestone-based checkpoints with verification commands

- **TDD-Guard — [nizos/tdd-guard][tddguard]**
  - Binary enforcement of TDD phase rules
  - Language-specific test reporters
  - Hook integration for file modification gating

- **Codex CLI ecosystem**
  - [Codex hooks][codexhooks] — Stop hook `decision: "block"` for autonomous continuation
  - [Codex subagents][codexsub] — Custom agent TOMLs with per-agent model/sandbox
  - [Codex AGENTS.md guide][codexagents] — Project-level instructions
  - [shanraisshan/codex-cli-best-practice][bestpractice] — Community conventions

[anthropic]: https://www.anthropic.com/engineering/harness-design-long-running-apps
[openai]: https://developers.openai.com/blog/run-long-horizon-tasks-with-codex
[tddguard]: https://github.com/nizos/tdd-guard
[codexhooks]: https://developers.openai.com/codex/hooks
[codexsub]: https://developers.openai.com/codex/subagents
[codexagents]: https://developers.openai.com/codex/guides/agents-md
[bestpractice]: https://github.com/shanraisshan/codex-cli-best-practice

## Limitations

- **PreToolUse hooks only intercept Bash** in current Codex CLI, so the
  binary's edit gate is enforced via `harness verify-*` checks rather
  than blocking individual Edit tool calls. This is good enough — the
  agent learns quickly that out-of-phase edits cause verify failures.
- **Single concurrent TDD cycle per project**. The state machine assumes
  one builder is working at a time. For parallel monorepo work, run one
  harness instance per service directory.
- **Test failure heuristic is simple**: any non-zero exit from the test
  command counts as "failed". A test that fails because of a syntax
  error in the test itself will pass `verify-red`. The reviewer is
  the safety net for this.

## License

MIT.
