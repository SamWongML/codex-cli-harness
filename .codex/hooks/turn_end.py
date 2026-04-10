#!/usr/bin/env python3
"""
Stop hook — autonomous continuation driver.

After every agent turn, this hook:
1. Calls `harness next` to read TDD phase state.
2. Parses docs/plan.md for remaining milestones.
3. Decides what should happen next:
   - Mid TDD cycle (red/green/refactor) → tell agent to continue the cycle
   - Idle with active sprint → tell agent to write next test or complete sprint
   - Idle, no sprint, milestones remain → spawn builder for next milestone
   - All milestones done, no review → spawn reviewer
   - Review done, no QA → spawn qa
   - Everything done → allow stop

Uses Codex Stop hook protocol: `decision: "block"` + `reason` injects a
new continuation prompt to drive the next turn.

Disable with: HARNESS_NO_CONTINUE=1
"""
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path

# Manual override
if os.environ.get("HARNESS_NO_CONTINUE") == "1":
    json.dump({"decision": "approve"}, sys.stdout)
    sys.exit(0)


def harness(args: list[str]) -> tuple[str, int]:
    try:
        r = subprocess.run(
            ["./harness"] + args, capture_output=True, text=True, timeout=10
        )
        return r.stdout + r.stderr, r.returncode
    except (FileNotFoundError, subprocess.TimeoutExpired):
        return "", 1


def get_phase() -> str:
    out, _ = harness(["status"])
    for line in out.splitlines():
        if line.startswith("Phase:"):
            return line.split(":", 1)[1].strip()
    return "unknown"


def get_sprint() -> tuple[str, bool]:
    out, _ = harness(["status"])
    sprint = ""
    approved = False
    for line in out.splitlines():
        if line.startswith("Sprint:"):
            m = re.match(r"Sprint:\s+(\S+)\s+\(approved=(\w+)\)", line)
            if m:
                sprint = m.group(1)
                approved = m.group(2) == "yes"
    return sprint, approved


def parse_plan() -> dict:
    plan = Path("docs/plan.md")
    if not plan.exists():
        return {"pending": 0, "done": 0, "next_milestone": ""}
    text = plan.read_text()
    pending = re.findall(r"^- \[ \] .+$", text, re.MULTILINE)
    done = re.findall(r"^- \[x\] .+$", text, re.MULTILINE)
    next_milestone = ""
    if pending:
        # First non-blocked pending
        for line in pending:
            if "[BLOCKED" not in line:
                next_milestone = line.strip()
                break
    return {
        "pending": len(pending),
        "done": len(done),
        "next_milestone": next_milestone,
    }


def status_is_stale() -> bool:
    s = Path("docs/status.md")
    if not s.exists():
        return True
    return (time.time() - s.stat().st_mtime) / 60 > 10


def review_done() -> bool:
    p = Path("docs/progress.md")
    if not p.exists():
        return False
    text = p.read_text()
    return "REVIEW APPROVED" in text or "Review: APPROVED" in text


def qa_done() -> bool:
    p = Path("docs/progress.md")
    if not p.exists():
        return False
    return "QA Complete" in p.read_text() or "QA Report" in p.read_text()


def block(reason: str) -> None:
    json.dump({"decision": "block", "reason": reason}, sys.stdout)
    sys.exit(0)


def approve() -> None:
    json.dump({"decision": "approve"}, sys.stdout)
    sys.exit(0)


def main() -> None:
    plan = parse_plan()
    phase = get_phase()
    sprint, approved = get_sprint()

    # ── No plan yet — let it stop ──
    if plan["pending"] == 0 and plan["done"] == 0:
        approve()

    # ── Mid TDD cycle — drive to completion ──
    if phase == "red":
        block(
            "TDD cycle in RED phase. Write the failing test, then run "
            "`./harness verify-red`. Do not stop until the cycle is complete."
        )
    if phase == "green":
        block(
            "TDD cycle in GREEN phase. Write minimal implementation, then run "
            "`./harness verify-green`. Do not stop until the cycle is complete."
        )
    if phase == "refactor":
        block(
            "TDD cycle in REFACTOR phase. Either improve the code or run "
            "`./harness commit \"<message>\"` to complete the cycle."
        )

    # ── Idle with active sprint — write next test or complete sprint ──
    if phase == "idle" and sprint:
        if not approved:
            block(
                f"Sprint {sprint} drafted but not approved. "
                f"Spawn a reviewer subagent to review docs/sprints/{sprint}.md "
                f"and run `./harness sprint approve {sprint}` if acceptable."
            )
        block(
            f"Sprint {sprint} active. Either:\n"
            f"  - Write the next failing test: `./harness red <test-file> [test-name]`\n"
            f"  - Or if all behaviors covered: `./harness sprint complete`"
        )

    # ── Idle, no sprint, milestones remain — start next milestone ──
    if phase == "idle" and not sprint and plan["pending"] > 0:
        if status_is_stale() and plan["done"] > 0:
            block(
                "docs/status.md is stale. Update it with current state "
                "(commit hash, last milestone, next steps) before continuing."
            )
        block(
            f"{plan['pending']} milestone(s) remaining. Next: {plan['next_milestone']}\n\n"
            "Spawn a builder subagent. The builder must:\n"
            f"  1. Run `./harness sprint propose <milestone-id>`\n"
            f"  2. Fill the contract in docs/sprints/<milestone-id>.md\n"
            f"  3. Spawn a reviewer subagent to approve the contract\n"
            f"  4. Run `./harness sprint approve <milestone-id>`\n"
            f"  5. Implement via TDD: red → verify-red → green → verify-green → commit\n"
            f"  6. Repeat for each behavior in the contract\n"
            f"  7. Run `./harness sprint complete` when done\n"
            f"  8. Update docs/status.md and docs/plan.md"
        )

    # ── All milestones done, no review yet ──
    if plan["pending"] == 0 and not review_done():
        block(
            "All milestones complete. Spawn a reviewer subagent to do a final "
            "review against docs/spec.md. Append the result to docs/progress.md "
            "with 'REVIEW APPROVED' or specific findings to fix."
        )

    # ── Review done, no QA yet ──
    if plan["pending"] == 0 and review_done() and not qa_done():
        block(
            "Review complete. Spawn a qa subagent to test all endpoints for "
            "edge cases. Write regression tests for any bugs. Append 'QA Complete' "
            "to docs/progress.md when done."
        )

    # ── Everything done ──
    approve()


if __name__ == "__main__":
    main()
