# Ralph Loop for PhonieGo Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax.

**Goal:** `ralph` works through PhonieGo's GitHub issues, and still supports Forgejo projects.

**Architecture:** Sandbox reads issues through one kit script, `tracker/cli.mjs`, same output for both trackers. Host opens PRs through `tracker/pr.mts`. Language specifics live in the project's `config.json`.

**Tech Stack:** Node, `@ai-hero/sandcastle` 0.20.0, zod, `node --test`, Docker

**Spec:** `docs/superpowers/specs/2026-12-27-ralph-loop-design.md`

## Global Constraints

- Tasks 1-4 in `~/Projekte/sandcastle-kit`, branch `github-tracker`. Task 5 in PhonieGO, branch `ralph-setup`.
- Forgejo unreachable: don't push the kit, don't call Forgejo. Test it with a stubbed `fetch`.
- Docker: 1 CPU, one build at a time.
- GitHub issues, comments and PRs: only those by the repo owner reach an agent.
- Host credentials never enter the sandbox.
- Conventional Commits.

## Review Focus

- Repo without any test yet: tick check reports, doesn't crash (Task 3)
- Tracker request fails: non-zero exit, never an empty list, which would end the loop as "done" (Task 2)
- Stranger comments on an issue: not shown (Task 2)
- More than 100 issues or comments: all pages read (Task 2)
- PR body over GitHub's 65,536 characters: shortened, issue links and review kept (Task 4)

---

### Task 1: Upgrade Sandcastle

**Files:** Modify `package.json`, `package-lock.json`, `main.mts`; create `tsconfig.json`

- [ ] Set `@ai-hero/sandcastle` to `^0.20.0`. Add dev deps `typescript`, `@types/node`. Scripts: `"typecheck": "tsc --noEmit"`, `"test": "node --test"`. `npm install`.
- [ ] `tsconfig.json`: strict, `module`/`moduleResolution` `nodenext`, `noEmit`, `allowImportingTsExtensions`, `skipLibCheck`.
- [ ] `npm run typecheck`: fix every error in `main.mts`. Expected: exit 0.
- [ ] `npm ls @ai-hero/sandcastle` shows 0.20.x. Commit `build: upgrade sandcastle to 0.20.0`.

### Task 2: Tracker script for the sandbox

**Files:** Create `tracker/cli.mjs`, `tracker/github.mjs`, `tracker/forgejo.mjs`, `tracker/tracker.test.mjs`

**Interfaces, produces:**
- Plain JS, no dependencies: runs on the sandbox's Node 22.
- `github.mjs` and `forgejo.mjs` each export `createTracker({ env, fetch })` returning:
  - `issues()`: `[{ number, title, assignees, part_of: number[], children: number[], blocked_by: number[] }]`, open `ready-for-agent` only, by number
  - `issue(n)`: `{ number, title, state, body, comments: [{ author, body }], blocked_by }`
  - `pulls()`: `[{ number, title, body, head }]`, open only
- CLI: `node cli.mjs issues | issue <n> | pulls`, JSON to stdout; on error, message to stderr and exit 1.
- Env: `TRACKER`, `OWNER`, `REPO`; `GITHUB_READ_TOKEN` or `FORGEJO_URL` + `FORGEJO_READ_TOKEN`.

- [ ] Write failing tests with stubbed `fetch`:
  - github `issues()`: blockers `[{4, OPEN}, {3, CLOSED}]` give `blocked_by: [4]`; parent 1 gives `part_of: [1]`; sub-issues give `children`
  - github: issue by another author is left out of `issues()`; `issue(n)` for it rejects
  - github: comment and PR by another author are left out
  - github: two pages of issues and of comments are all returned
  - github: HTTP 401, and HTTP 200 with GraphQL `errors`, both reject
  - forgejo: `Blocked by: #3`, a `## Blocked by` section, `Part of #1` and `- [ ] #7` parse as the current jq in `prompt.md` does; open entries from `/dependencies` are added to `issue(n).blocked_by`
  - cli: failing fetch gives exit 1 and empty stdout
- [ ] `npm test`: fails, modules missing.
- [ ] Implement. GitHub: GraphQL fields `parent`, `subIssues`, `blockedBy { number state }` (query verified against PhonieGo). Owner check: `author.login === OWNER`, ignoring case. Forgejo: port the jq, no author filter.
- [ ] `npm test`: passes. Commit `feat(tracker): read issues from GitHub or Forgejo`.

### Task 3: Language settings and CPU limit

**Files:** Create `config.mts`, `ticks.mts`, `config.test.mts`, `ticks.test.mts`; modify `main.mts`

**Interfaces, produces:**
- `config.mts`: `parseConfig(json: unknown): Config`. Existing fields plus:
  - `tracker: "forgejo" | "github"`, default `"forgejo"`
  - `cpus?: number`, positive
  - `testName`, default `"test_[A-Za-z0-9_]+"`
  - `testDeclaration`, default `"def "`: text right before the name
  - `testFiles: string[]`, git pathspecs, default `["tests"]`
  - `codePaths: string[]`, git pathspecs, default `["src/"]`
  - `testHint`, default ``"Put tests in `tests/`."``
- `ticks.mts`: `issueLinks(issues: number[], progress: string): string`, one line per issue: `Closes #n` only if its `## DONE #n` section exists and has no unticked box, else `Refs #n`
- `ticks.mts`: `findTests(ref: string, config: Config, cwd?: string): Set<string>` and `tickProblems(progress: string, tests: Set<string>, config: Config): string[]`

- [ ] Write failing tests:
  - Python defaults as listed; `cpus: 0` and `tracker: "gitlab"` rejected
  - `findTests` in a temp repo: finds `TestPlay` in `box/play_test.go` with Go settings; returns an empty set with no matching file
  - `tickProblems`: ticked `` `TestGone` `` reported; ticked `` `TestPlay/resume` `` accepted when `TestPlay` exists; ticked "partly" reported; unticked line ignored
  - `issueLinks`: all ticked gives `Closes #2`; one unticked box gives `Refs #2`; no section gives `Refs #2`; a section without boxes gives `Closes #2`; an unticked box in #4 doesn't affect #2
- [ ] `npm test`: fails.
- [ ] Implement by moving code out of `main.mts`. `git grep` exit 1 means no match; any other failure throws.
- [ ] In `main.mts`: one shared `docker({ mounts, cpus, env: { TRACKER, OWNER, REPO } })` for both runs; mount `tracker/` read-only at `/home/agent/tracker`.
- [ ] `npm test && npm run typecheck`: pass. Commit `feat: make test layout and CPU limit configurable`.

### Task 4: Prompts, pull request and README

**Files:** Create `tracker/pr.mts`, `tracker/pr.test.mts`, `prompts.test.mts`; modify `main.mts`, `prompt.md`, `review.md`, `README.md`, `.env.example`

**Interfaces, produces:** `tracker/pr.mts`:
- `checkAccess(config: Config): void` throws before the run starts if the host can't open PRs
- `openPr(config: Config, pr: { title: string; body: string; head: string; draft: boolean }): Promise<string>` returns the URL
- `fitBody(parts: { intro: string; progress: string; review: string }, limit: number): string` shortens only `progress`, and says so in the text

- [ ] Write failing tests:
  - `fitBody` with a 100,000-character progress log and limit 65,536: fits, intro (with `Closes #2`) and review intact; a short body stays unchanged
  - GitHub draft passes `--draft` and no `WIP:`; Forgejo draft gets the `WIP: ` title
  - both prompts contain none of: `Forgejo`, `FORGEJO`, `def test_`, `src/`, `tests/`
  - every `{{NAME}}` in a prompt has a value in `main.mts`'s prompt args
- [ ] `npm test`: fails.
- [ ] `pr.mts`: GitHub uses the host's `gh` (`gh auth status`; `gh pr create --body-file -`). Forgejo: move the existing code and credential lookup. Keep the `pr.md` fallback for both.
- [ ] Prompts: replace curl/jq with `node /home/agent/tracker/cli.mjs …`. Add `{{TEST_HINT}}` and `{{CODE_PATHS}}` (shell-quoted). "Forgejo" becomes "the issue tracker". Undo check restores with `git checkout -- .`. Skip `CHANGELOG.md` if the repo has none.
- [ ] README: new settings, a Go example, GitHub token setup. `.env.example`: `GITHUB_READ_TOKEN`.
- [ ] `npm test && npm run typecheck`: pass. Commit `feat: support GitHub projects and Go in the loop`.

### Task 5: PhonieGo setup and trial

**Files:** Create `.sandcastle/config.json`, `.sandcastle/Dockerfile`, `.sandcastle/.gitignore`

- [ ] `.gitignore`: `.env`, `host.env`, `logs/`, `runs/`, `worktrees/`.
- [ ] `config.json`:

```json
{
  "tracker": "github",
  "remote": "origin",
  "base": "main",
  "owner": "Jonny1797",
  "repo": "PhonieGo",
  "cpus": 1,
  "setup": "if [ -f go.mod ]; then go mod download; fi",
  "checks": [
    "test -z \"$(gofmt -l .)\"   # formatting",
    "go vet ./...",
    "go test ./..."
  ],
  "checkPattern": "go (test|vet)",
  "rules": ["CLAUDE.md"],
  "testName": "Test[A-Za-z0-9_]+",
  "testDeclaration": "func ",
  "testFiles": ["*_test.go"],
  "codePaths": [".", ":!*_test.go", ":!docs"],
  "testHint": "Put Go tests in `_test.go` files. Prefer whole-program tests with a real MPD, as the parent spec's testing decisions say."
}
```

- [ ] `Dockerfile`: Fritz's as the base, but `node:22-trixie`; apt `git curl jq mpd ffmpeg`; Go copied from `golang:1.27-trixie`; `GOFLAGS=-p=1`. No Qt, no uv.
- [ ] `ralph build-image`, then in the image: `go version`, `mpd --version`, `ffmpeg -version`, `node --version`, `claude --version` all exit 0.
- [ ] Commit `build: add Ralph sandbox for PhonieGo`, with the spec and this plan. Once the image works, merge into `main` and push (owner agreed): the loop needs the setup on `origin/main`.
- [ ] **Owner:** create a fine-grained GitHub token with "Public repositories" read-only access. Put it in `.sandcastle/.env` as `GITHUB_READ_TOKEN`, with `CLAUDE_CODE_OAUTH_TOKEN`.
- [ ] In the sandbox image, with `.env`: `cli.mjs issues` lists #2 with no blockers and #5 blocked by 3 and 4, and doesn't list #3.
- [ ] Trial after the owner's go-ahead: `ralph 1`. Expected: one commit with `Refs #2`, one PR with `Closes #2`, or `Refs #2` if a box is unticked. Watch CPU temperature.

## Open until Forgejo is back

- Push the kit.
- Live check of `issues`, `issue <n>`, `pulls` and opening a PR.

## Decided by the owner (2026-12-27)

- #5 and #6 are `ready-for-human`. #12, #24 and #25 wait for them.
- Issues with unticked boxes get `Refs`, not `Closes`.
- `ralph-setup` may be merged into `main` and pushed once the image works.
- Native execution.

## Unresolved questions

None.
