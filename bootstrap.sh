#!/usr/bin/env bash
# bootstrap.sh — One-time setup for the TDD harness
set -euo pipefail

G='\033[0;32m' B='\033[0;34m' Y='\033[1;33m' R='\033[0;31m' N='\033[0m'
log() { echo -e "${B}[harness]${N} $*"; }
ok()  { echo -e "${G}[✓]${N} $*"; }
warn(){ echo -e "${Y}[!]${N} $*"; }
err() { echo -e "${R}[✗]${N} $*" >&2; }

# ── Pre-flight ──
log "Checking prerequisites..."
command -v codex &>/dev/null || { err "Codex CLI not found. Install: npm i -g @openai/codex"; exit 1; }
ok "codex $(codex --version 2>/dev/null || echo '?')"

command -v go &>/dev/null || { err "Go not found. Required for building the harness binary."; exit 1; }
ok "go $(go version | awk '{print $3}')"

command -v git &>/dev/null || { err "git required"; exit 1; }
ok "git $(git --version | awk '{print $3}')"

# ── Build the harness binary ──
log "Building harness binary..."
pushd tools/harness >/dev/null
go mod tidy
go build -o ../../harness ./
popd >/dev/null
ok "harness binary built at ./harness"

# ── State directories ──
log "Creating state directories..."
mkdir -p docs/sprints .harness

# ── State file templates ──
for f in spec plan progress status decisions; do
  [[ -f "docs/$f.md" ]] && continue
  printf "# %s\n\n_Updated by Codex._\n" "$(echo "$f" | sed 's/.*/\u&/')" > "docs/$f.md"
  ok "docs/$f.md"
done

# ── Initialize harness binary state ──
./harness init

# ── Make hooks executable ──
chmod +x .codex/hooks/*.py 2>/dev/null || true
ok "hooks executable"

# ── Git ──
if ! git rev-parse --is-inside-work-tree &>/dev/null; then
  log "Initializing git..."
  git init
  cat > .gitignore << 'EOF'
# Compiled binary
/harness

# Harness state (commit if you want to share state across machines)
.harness/

# Common ignores
__pycache__/
*.py[cod]
.venv/
.env
node_modules/
dist/
.mypy_cache/
.pytest_cache/
.ruff_cache/
.coverage
EOF
  git add -A
  git commit -m "chore: initial setup with TDD harness"
  ok "git initialized"
fi

# ── Summary ──
echo ""
echo -e "${G}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${N}"
echo -e "${G}  Harness ready${N}"
echo -e "${G}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${N}"
echo ""
echo "  Binary:    ./harness"
echo "  Config:    harness.toml"
echo "  Languages: $(grep -E '^\[language\.' harness.toml | sed 's/\[language\.//' | sed 's/\]//' | tr '\n' ' ')"
echo ""
echo "  Subagents:  planner · builder · reviewer · qa"
echo "  Hooks:      SessionStart · UserPromptSubmit · Stop · PostToolUse"
echo ""
echo "  Quick check:"
echo "    ./harness status"
echo "    ./harness --help"
echo ""
echo "  Start working:"
echo "    codex                    # interactive"
echo "    codex --profile auto     # autonomous"
echo ""
echo "  Then in the TUI:"
echo '    Spawn a planner subagent with this requirement: <your idea>'
echo ""
echo "  See STARTER_PROMPTS.md for the full TUI playbook."
