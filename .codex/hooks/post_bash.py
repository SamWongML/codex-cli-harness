#!/usr/bin/env python3
"""
PostToolUse(Bash) hook.
Detects failures from the harness binary and common test runners,
injects actionable remediation hints via systemMessage.
"""
import json
import sys


def main() -> None:
    raw = sys.stdin.read() if not sys.stdin.isatty() else "{}"
    inp = json.loads(raw) if raw.strip() else {}

    exit_code = inp.get("tool_result", {}).get("exit_code", 0)
    if exit_code == 0:
        sys.exit(0)

    stdout = inp.get("tool_result", {}).get("stdout", "")
    stderr = inp.get("tool_result", {}).get("stderr", "")
    command = inp.get("tool_input", {}).get("command", "")
    output = (stdout + stderr).lower()

    hints: list[str] = []

    # Harness binary errors
    if "harness" in command:
        if "verify-red failed" in output:
            hints.append(
                "RED phase verify failed. Your test passed but should have failed. "
                "Rewrite the test to exercise behavior that doesn't exist yet."
            )
        elif "verify-green failed" in output:
            hints.append(
                "GREEN phase verify failed. Your implementation is incomplete. "
                "Read the test failure message and fix the implementation."
            )
        elif "commit blocked" in output:
            hints.append(
                "Commit blocked by harness. Lint, type-check, or all-tests failed. "
                "Fix all errors and retry `./harness commit`."
            )
        elif "blocked: cannot edit" in output:
            hints.append(
                "Phase rule violation. Check `./harness status` to see which "
                "files you may edit in the current phase."
            )
        elif "no approved sprint" in output:
            hints.append(
                "No approved sprint. Run `./harness sprint propose <id>`, "
                "fill the contract, then `./harness sprint approve <id>`."
            )

    # Generic test/lint failures
    if "failed" in output and ("pytest" in command or "vitest" in command or "go test" in command):
        hints.append(
            "Test failures. Read the output, identify root cause, fix, re-run."
        )
    if "race" in output and "go test" in command:
        hints.append("DATA RACE detected. Critical concurrency bug — fix immediately.")
    if "merge conflict" in output:
        hints.append("Merge conflict. Resolve manually before continuing.")
    if "nothing to commit" in output:
        hints.append("Nothing to commit. Verify edits were saved to disk.")

    if hints:
        json.dump({"systemMessage": " | ".join(hints)}, sys.stdout)


if __name__ == "__main__":
    main()
