# git-prune Specification

`git-prune` is a CLI tool to identify and safely delete dead remote Git branches.

## Goals
- Safety: "Detection can be aggressive; deletion must be conservative."
- Reliability: Prevent accidental deletion of protected or default branches.
- Transparency: Explicit confirmation and reporting for destructive operations.

## Requirements

### 1. Core Functionality
- Identify remote branches that are either:
    - **Merged**: Their tip is reachable from the default branch.
    - **Stale**: No commits for a configurable number of days (default 90).
- Provide a way to delete these branches from the remote.

### 2. Safety Guards
- **Default Branch**: Never delete the remote's default branch.
- **Protection List**: Never delete branches matching a provided list of names or globs (e.g., `release/*`).
- **Unmerged Gate**: Stale branches that are NOT merged must not be deleted unless the `--delete-unmerged` flag is passed AND explicitly confirmed.
- **Race Condition Guard**: Immediately before calling `git push --delete`, the tool must re-verify the SHA of the branch to ensure it hasn't changed since the scan.
- **Dry Run**: A `--dry-run` flag must exist to show the plan without executing deletions.

### 3. CLI Interface
- **Interactive Mode**:
    - Show a table of candidates with their category (Merged/Stale), age, and reason.
    - Prompt user to select branches (comma-separated, ranges, "all", "none").
    - Final "Delete N branches? [y/N]" confirmation.
- **Non-Interactive Mode**:
    - `--yes` skips confirmations.
    - requires both `--yes` and `--delete-unmerged` to delete unmerged branches.
- **JSON Output**:
    - `--json` emits a machine-readable report to stdout.
    - Human progress messages go to stderr.

### 4. Technical Constraints
- **Language**: Go.
- **Dependencies**: Minimize external dependencies; prioritize stdlib.
- **Git Access**: Use `os/exec` with explicit arguments; no `sh -c`.
- **Performance**: Use `git for-each-ref` for efficient discovery.

### 5. Exit Codes
- 0: Success
- 1: Operational failure
- 2: Invalid usage
- 3: Not a git repository
- 4: Partial deletion failure
- 5: Safety/Confirmation failure
