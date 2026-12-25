#!/usr/bin/env bash
# Idempotent, resumable setup script for monochrome-cli (macOS / Linux).
# Safe to re-run if interrupted — completed steps are skipped.
set -euo pipefail

REPO_URL="https://github.com/boldbug1/monochrome-cli.git"
REPO_DIR="monochrome-cli"
STATE_FILE=".setup-state"
BIN_NAME="monochrome"
TMP_BIN="monochrome.tmp"
RESET=0

if [[ "${1:-}" == "--reset" ]]; then
  RESET=1
fi

step() { printf '\n==> %s\n' "$1"; }
ok()   { printf '  [ok] %s\n' "$1"; }
info() { printf '  [..] %s\n' "$1"; }
err()  { printf '  [!!] %s\n' "$1" >&2; }

has_cmd() { command -v "$1" >/dev/null 2>&1; }

state_has() {
  [[ -f "$STATE_FILE" ]] && grep -Fxq "$1" "$STATE_FILE"
}

state_done() {
  if ! state_has "$1"; then
    printf '%s\n' "$1" >> "$STATE_FILE"
  fi
}

install_missing() {
  local missing=()
  for tool in "$@"; do
    if has_cmd "$tool"; then
      ok "$tool already installed"
    else
      missing+=("$tool")
    fi
  done

  if [[ ${#missing[@]} -eq 0 ]]; then
    return 0
  fi

  info "Installing missing packages: ${missing[*]}"
  if has_cmd brew; then
    brew install "${missing[@]}"
  elif has_cmd apt-get; then
    local pkgs=()
    for t in "${missing[@]}"; do
      if [[ "$t" == "go" ]]; then pkgs+=("golang-go"); else pkgs+=("$t"); fi
    done
    sudo apt-get update && sudo apt-get install -y "${pkgs[@]}"
  elif has_cmd dnf; then
    local pkgs=()
    for t in "${missing[@]}"; do
      if [[ "$t" == "go" ]]; then pkgs+=("golang"); else pkgs+=("$t"); fi
    done
    sudo dnf install -y "${pkgs[@]}"
  elif has_cmd pacman; then
    sudo pacman -S --needed --noconfirm "${missing[@]}"
  else
    err "Could not detect a supported package manager. Please install: ${missing[*]}"
    return 1
  fi
}

# 1. Locate or clone repository without touching existing files.
if [[ ! -f "./go.mod" || ! -f "./cmd/monochrome/main.go" ]]; then
  step "Repository"
  if [[ -f "./$REPO_DIR/go.mod" ]]; then
    ok "Found existing $REPO_DIR directory"
  else
    if ! has_cmd git; then
      install_missing git
    fi
    info "Cloning $REPO_URL..."
    git clone "$REPO_URL" "$REPO_DIR"
    ok "Cloned $REPO_DIR"
  fi
  cd "$REPO_DIR"
fi

if [[ "$RESET" -eq 1 && -f "$STATE_FILE" ]]; then
  rm -f "$STATE_FILE"
  info "Cleared previous setup state"
fi

# 2. Check & install dependencies.
step "Dependencies"
install_missing mpv ffmpeg go
state_done "deps"

# 3. Download Go modules (resumable via Go module cache).
step "Go modules"
if state_has "deps_go_mod" && [[ -f "./go.sum" && "$RESET" -eq 0 ]]; then
  ok "Modules already downloaded"
else
  info "Downloading dependencies (resumable via Go cache)..."
  go mod download
  state_done "deps_go_mod"
  ok "Modules ready"
fi

# 4. Atomic build (temp binary renamed only on success).
step "Build"
if state_has "build" && [[ -x "./$BIN_NAME" && "$RESET" -eq 0 ]]; then
  ok "$BIN_NAME already built (use ./setup.sh --reset to rebuild)"
else
  rm -f "./$TMP_BIN"
  trap 'rm -f "./$TMP_BIN"' EXIT
  info "Building $BIN_NAME..."
  go build -o "./$TMP_BIN" ./cmd/monochrome
  mv -f "./$TMP_BIN" "./$BIN_NAME"
  trap - EXIT
  state_done "build"
  ok "Built $BIN_NAME"
fi

printf '\nSetup complete.\n'
printf '  Run:       ./%s\n' "$BIN_NAME"
printf '  Extension: load unpacked folder -> %s/extension\n\n' "$(pwd)"
