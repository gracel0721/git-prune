# git-prune

`git-prune` is a production-quality Go CLI tool designed to safely identify and delete dead or stale remote Git branches.

**Motto:** *Detection can be aggressive; deletion must be conservative.*

## Features

- **Safety First**: Prevents accidental deletion of default branches (e.g., `main`, `master`) and protected branches via configurable globs.
- **Smart Discovery**: Efficiently identifies merged branches and stale branches (inactive for a specified threshold).
- **Safe Deletion**: Performs a pre-deletion SHA check to ensure a branch hasn't been updated between the scan and the delete operation.
- **Interactive Mode**: Provides a clear table of candidates and requires explicit confirmation.
- **Automation Friendly**: Supports a `--yes` flag for non-interactive runs and a `--json` flag for machine-readable reports.

## Installation

```bash
go install ./cmd/git-prune
```

## Usage

```bash
git-prune [flags]
```

### Example Commands

**Safe Dry Run (Recommended)**
See what would be deleted without actually doing it:
```bash
git-prune --dry-run
```

**Interactive Cleanup**
Identify merged/stale branches and select which ones to delete:
```bash
git-prune
```

**Automated Cleanup (Merged Only)**
Safely delete all merged branches without prompting:
```bash
git-prune --yes
```

**Aggressive Cleanup (Including Unmerged)**
Delete merged AND stale unmerged branches:
```bash
git-prune --yes --delete-unmerged
```

**Custom Protection**
Protect all release branches and the `develop` branch:
```bash
git-prune --protect "release/*" --protect "develop"
```

### Flags

| Flag | Description | Default |
|---|---|---|
| `--remote <name>` | Remote to operate on | `origin` |
| `--default-branch <name>` | Override auto-detected default branch | auto-detected |
| `--stale-days <n>` | Inactivity threshold in days | `90` |
| `--protect <pattern>` | Branch name or glob to protect (repeatable) | `main`, `master`, etc. |
| `--no-fetch` | Skip the pre-scan `git fetch --prune` | false |
| `--dry-run` | Detection only; never delete | false |
| `--yes` | Skip interactive confirmation | false |
| `--delete-unmerged` | Allow deletion of stale unmerged branches | false |
| `--json` | Emit machine-readable JSON on stdout | false |
| `--repo <path>` | Path to the Git repository | current directory |
| `--version` | Print version and exit | - |

## Exit Codes

- `0`: Success (or no branches to delete)
- `1`: Operational failure (Git error)
- `2`: Invalid CLI usage
- `3`: Not a Git repository
- `4`: Deletion partially failed
- `5`: Safety or confirmation failure

## Architecture

`git-prune` is built with a focus on testability and safety:
- **Git Abstraction**: All Git operations go through a `GitClient` interface, allowing full mocking in tests.
- **Pure Safety Engine**: The branch analyzer and safety policy are pure functions with no I/O, making them deterministically testable.
- **No Shell**: Uses `os/exec` with explicit argument slices to prevent shell injection.

## Development

### Testing

```bash
# Run all tests
go test ./...

# Run with race detector
go test -race ./...

# Check coverage
go test -cover ./...
```

### Building

```bash
make build
```
# git-prune
