#!/usr/bin/env python3
"""
SessionStart hook — fires on startup and resume.
Loads harness state and milestone summary into the agent's first-turn context.
"""
import json
import subprocess
import sys
from pathlib import Path


def harness(args: list[str]) -> str:
    try:
        result = subprocess.run(
            ["./harness"] + args,
            capture_output=True,
            text=True,
            timeout=5,
        )
        return result.stdout.strip()
    except (FileNotFoundError, subprocess.TimeoutExpired):
        return ""


def main() -> None:
    parts: list[str] = []

    # 1. Harness state from binary
    status = harness(["status"])
    if status:
        parts.append(f"## Harness State\n{status}")

    # 2. Status snapshot
    status_md = Path("docs/status.md")
    if status_md.exists():
        text = status_md.read_text().strip()
        if text and not text.startswith("_Updated"):
            parts.append(f"## docs/status.md\n{text[:1500]}")

    # 3. Milestone summary
    plan = Path("docs/plan.md")
    if plan.exists():
        lines = plan.read_text().splitlines()
        pending = [l.strip() for l in lines if l.strip().startswith("- [ ]")]
        done = [l.strip() for l in lines if l.strip().startswith("- [x]")]
        blocked = [l for l in pending if "[BLOCKED" in l]
        summary = f"Milestones: {len(done)} done, {len(pending)} pending"
        if blocked:
            summary += f", {len(blocked)} blocked"
        parts.append(summary)
        if pending:
            parts.append("Next pending:\n" + "\n".join(pending[:3]))

    if parts:
        json.dump({
            "hookSpecificOutput": {
                "hookEventName": "SessionStart",
                "additionalContext": "\n\n".join(parts),
            }
        }, sys.stdout)


if __name__ == "__main__":
    main()
