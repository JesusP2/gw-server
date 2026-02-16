# Monorepo Migration Plan

This project currently has three nested git repositories:

- `auth/.git`
- `proxy/.git`
- `game-server/.git`

and shared code in `common/`.

## Goals

- One repo for all local server components.
- Shared CI/test/build at `my_server/stack/` level.
- Preserve existing per-project history (optional but recommended).

## What Is Already In Place

- Workspace file: `go.work`
- Root build/test entrypoints: `Makefile`
- Root ignores: `.gitignore`
- Stack build pinned to workspace: `run_local_stack.sh` uses `GOWORK`

## Migration Options

### Option A (Fast, No History Preservation)

Use this only if preserving old commit history is not important.

1. Backup nested git dirs.
2. Remove nested `.git` dirs.
3. `git init` in `my_server/stack`.
4. Add/commit current tree.

### Option B (Recommended, Preserve History)

Use subtree import to merge old repos into one.

1. Create a fresh git repo at `my_server/stack`.
2. Add each old repo as a remote.
3. `git subtree add --prefix=<dir> ...` for `auth`, `proxy`, `game-server`.
4. Commit root-level files (`common`, docs, scripts, etc.).
5. Remove nested `.git` dirs after verifying import.

## Recommended Execution Script (History-Preserving)

Run from `/home/lotus/dev/projects/godswar_origin_copy`:

```bash
cd my_server/stack

# Safety backups of nested repos
mkdir -p .git-migration-backup
cp -a auth/.git .git-migration-backup/auth.git
cp -a proxy/.git .git-migration-backup/proxy.git
cp -a game-server/.git .git-migration-backup/game-server.git

# Fresh monorepo init
git init

# Import histories as subtrees
git remote add auth-repo ./auth
git fetch auth-repo
git subtree add --prefix=auth auth-repo master

git remote add proxy-repo ./proxy
git fetch proxy-repo
git subtree add --prefix=proxy proxy-repo master

git remote add game-repo ./game-server
git fetch game-repo
git subtree add --prefix=game-server game-repo master

# Add workspace-level files and shared/common code
git add .gitignore go.work Makefile MONOREPO_MIGRATION.md TEST_MATRIX.md common run_local_stack.sh
git commit -m "monorepo: add workspace/common tooling and root orchestration"
```

## Post-Migration Cleanup

After verifying history and file tree:

```bash
cd my_server/stack
rm -rf auth/.git proxy/.git game-server/.git
git status
```

## Validation Checklist

```bash
cd my_server/stack
make test
make build
./run_local_stack.sh restart
```

If those pass, migration is complete.
