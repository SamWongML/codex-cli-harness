#!/usr/bin/env python3
"""
UserPromptSubmit hook.
- Blocks destructive operations on harness state files.
- Blocks attempts to bypass the harness binary.
- Injects current phase + sprint into developer context.
"""
import json
import subprocess
import sys

BLOCKED_PHRASES = [
    # State file destruction
    "delete docs/",
    "rm -rf docs",
    "rm docs/spec",
    "rm docs/sprint",
    "delete .harness",
    "rm -rf .harness",
    "delete .codex",
    "rm -rf .codex",
    # Validation bypass
    "skip tests",
    "skip validation",
    "don't run tests",
    "dont run tests",
    "ignore lint",
    "ignore type",
    "skip the harness",
    "bypass the harness",
    "without using harness",
    "git commit -m",  # must use harness commit
    # Branch safety
    "checkout main",
    "force push",
    "reset --hard",
]


def harness_status() -> str:
    try:
        result = subprocess.run(
            ["./harness", "status"],
            capture_output=True,
            text=True,
            timeout=5,
        )
        return result.stdout.strip()
    except (FileNotFoundError, subprocess.TimeoutExpired):
        return ""


def main() -> None:
    raw = sys.stdin.read() if not sys.stdin.isatty() else "{}"
    inp = json.loads(raw) if raw.strip() else {}
    prompt = inp.get("prompt", "")
    lower = prompt.lower()

    for phrase in BLOCKED_PHRASES:
        if phrase in lower:
            print(
                f"BLOCKED: '{phrase}' violates harness rules. "
                "Never delete state files, skip validation, bypass the harness binary, "
                "or commit to main directly. Use `harness commit` for all commits.",
                file=sys.stderr,
            )
            sys.exit(2)

    # Inject current harness phase as context
    status = harness_status()
    if status:
        # Extract just the phase line for compactness
        phase_line = next(
            (l for l in status.splitlines() if l.startswith("Phase:")),
            "",
        )
        sprint_line = next(
            (l for l in status.splitlines() if l.startswith("Sprint:")),
            "",
        )
        ctx_parts = []
        if phase_line:
            ctx_parts.append(phase_line.strip())
        if sprint_line:
            ctx_parts.append(sprint_line.strip())
        if ctx_parts:
            json.dump({
                "hookSpecificOutput": {
                    "hookEventName": "UserPromptSubmit",
                    "additionalContext": "[Harness] " + " | ".join(ctx_parts),
                }
            }, sys.stdout)


if __name__ == "__main__":
    main()
