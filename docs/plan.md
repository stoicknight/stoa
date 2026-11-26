# Plan — execution order for open work

Status: drafted 2026-11-23. Built from the findings ledger
([todo.md](todo.md) — finding numbers are stable references), the two
drafted specs, the decisions ([ADD-0001](decisions/ADD-0001-duckdb-not-adopted.md),
[ADD-0002](decisions/ADD-0002-cv-theme-template.md),
[ADD-0003](decisions/ADD-0003-sqlite-index-store.md)) and the agent-friendly
CLI review ([review.md](reference/agent-friendly-cli/review.md)).

todo.md stays the findings ledger; this file is the execution order and
progress tracker. When a box is ticked, add the matching row to todo.md's
Completed table in the same commit (AGENTS.md: docs in sync with the change
they describe).

## MVP — active scope (DEC-001)

**Everything below this section is on hold** until the user accepts MVP
completion — the dogfood gate (AC-008 in the MVP spec). Lifting any hold
item requires explicit user direction; this includes #17 (own approved
spec; pulled forward only on explicit user direction) and parked #28
(stays parked regardless). Decision record:
[adr/20261126T140016.452Z-mvp-scope-cut.md](adr/20261126T140016.452Z-mvp-scope-cut.md).

Active MVP steps, per
[specs/20261126T135931.650Z-mvp-completion.md](specs/20261126T135931.650Z-mvp-completion.md)
(one commit per step, each verified before commit):

- [x] **STEP-001** lint gate — `just lint` runs the pinned linter
  (`go tool golangci-lint run`); first full-gate `just check` on record
- [ ] **STEP-002** docs re-cut — this change
- [x] **STEP-003** silence per-command goose logging (todo #29) — done:
  no-op logger; smoke confirms no `goose:` lines in init/new/list/search
- [x] **STEP-004** ref resolution sees the whole vault (todo #2) — done:
  SQL `CandidateNotes` (id prefix/title/path/basename, cap+1); tests
  resolve beyond the 10 newest by prefix, title, filename
- [x] **STEP-005** `link` preserves unknown frontmatter keys, bumps
  `updated` (todo #3 + #15) — done: `frontmatter.SpliceUpdated` targeted
  splice; tests pin unknown-key survival, `updated` bump, section append
- [x] **STEP-006** cv/letter notes index end-to-end (todo #4) — done:
  folder `gen/`; CHECK widened; baseline move via `PRAGMA user_version`
  rebuild in store.Open; reindex/list/search tests green
- [x] **STEP-007** vault layout & `init` rework (todo #27, per its
  approved spec) — done: `init [path]` matrix, no implicit vault,
  `STOA_VAULT` runtime-only, interim config rule; tests + docs in place
- [ ] **STEP-008** handover for dogfooding (MVP completes only on user
  acceptance)

## Standing constraints

- Vault files are the source of truth; `index.db` is a disposable index.
- ADD-0001 — SQLite (modernc) only; no DuckDB, no CGO dependencies.
- ADD-0002 — one `--theme` flag; template contract per
  [reference/cv-template.md](reference/cv-template.md).
- ADD-0003 — foreign keys always on; pre-1.0 the migration baseline may
  move (an old index.db is deleted and rebuilt, no upgrade paths).
- Every step lands green `just check` and its doc updates in the same
  commit.
- Calls marked **[decided]** are embedded in this plan; veto by reopening
  the item.

## Phase 0 — spec'd and ready — **on hold** (lifts with MVP acceptance)

- [ ] **#17 `stoa version` / `--version`** — per
  [specs/20261126T083940.709Z-version-command.md](specs/20261126T083940.709Z-version-command.md);
  its §Open Questions are already answered by the 2026-11-12 review block.
  Tiny and standalone — slot in any time.
- [ ] **#27 vault layout & `init` rework** — per
  [specs/20261126T084055.394Z-vault-init-rework.md](specs/20261126T084055.394Z-vault-init-rework.md)
  (draft v1). Breaking: no
  implicit vault, `init [path]`. Recommended slot: Phase 1 step 5 — before
  the CLI test battery pins behavior, and before #28 (which stays parked
  until its user decisions land).

## Phase 1 — harden the core — **on hold** (lifts with MVP acceptance)

Gate: all P0s closed; every command under test; vault/init behaviors
demonstrable per spec.

1. [ ] **#2 ref resolution sees all notes** — `CandidateNotes` SQL query
   (id-prefix LIKE / exact title / filename, `LIMIT 11`); Go keeps the
   ambiguity formatting. Tests: resolution beyond the 10 newest, prefix
   ties, ambiguity message.
2. [ ] **#3 + #15 `link` preserves frontmatter, bumps `updated`** —
   **[decided]** targeted body splice (todo's option b): the original
   frontmatter block stays verbatim; `meta.Touch()` rewrites only
   `updated`. Tests: unknown keys survive, `updated` changes.
3. [ ] **#4 `type: cv` / `type: letter` inside the vault** — **[decided]**
   allow end-to-end: `NoteType` entries + `Folder()`, widen migration 1's
   CHECK (ADD-0003 pre-1.0 baseline), index like notes (no FTS special
   cases). Test: a vault containing a cv/letter note reindexes.
4. [ ] **#9 `rm` robustness** — id-prefixed trash names (like `stoa new`);
   per-target error list with a `removed N, failed: …` summary.
5. [ ] **#27** — the Phase 0 spec lands here; see above.
6. [ ] **#20 command scaffolding** — `withStore(cfg, fn)` and
   `resolveNotes(ctx, st, refs…)` helpers; #24's `refTarget` naming rides
   along. Mechanical; unlocks the test battery.
7. [ ] **#6 CLI test battery** — table-driven per-command tests against
   temp vaults (`newVault` pattern): resolve ambiguity, config merge
   order, init idempotency, rm paths, link, list filters, search
   sanitization, new slug.

## Phase 2 — index & search quality — **on hold** (lifts with MVP acceptance)

Gate: reindex atomic and honest; search bounded and deterministic; parser
edge cases pinned.

1. [ ] **#11 reindex in one transaction** (mirror goose's
   tx-per-migration).
2. [x] **#12 duplicate ids** — done: post-`collect`, pre-write gate
   rejects every multi-claim id naming the id and all paths; a
   frontmatter id edit retires the stale row instead of tripping
   `notes.path` UNIQUE.
   [Spec](specs/20261126T083810.713Z-reject-duplicate-note-ids.md).
3. [ ] **#10 cap visibility** — report when `maxList` truncates; fold
   doctor-style warnings (dangling links, skipped files) into `reindex`
   output (seeds backlog #6, `stoa doctor`).
4. [ ] **#8 search fixes** — rename `sanitizeFTS` → `likePattern`; escape
   `%`/`_`; `--limit`; order by created DESC; truncation notice.
5. [ ] **#7 parser test batteries** — domain (`ParseNoteType`/`Folder`);
   frontmatter edges (CRLF, BOM, `:` in title, `[]` tag; pick and document
   one `#`-strip policy for `new` vs reindex); render (`stripMarkup`,
   `splitOrgLine`, empty-CV `YAML()`); markdown `escapeMarkup` `~`
   handling (+#24 nit) pinned in `TestInline`.
6. [ ] **#13 editor parsing** — quote-respecting split (no dependency);
   louder non-Linux editor warning.
7. [ ] **#14 + #16 small fixes** — drop `AppendLinkSection`'s dead `kind`
   param and pin insert order in tests; `O_EXCL` guard in `runNew`.

## Phase 3 — agent-facing surface — **on hold** (lifts with MVP acceptance)

From [review.md](reference/agent-friendly-cli/review.md) §4, ordered by
value/effort. Gate: an agent can resolve, read and parse output without
prose-parsing or context blowups.

1. [ ] **B — actionable errors** — hints at ref resolution (`run "stoa
   list"…`, `disambiguate with an id prefix…`); errors on stderr with the
   `stoa:` prefix and non-zero exit everywhere.
2. [ ] **C — bounded output** — `list` reports truncation; `search`
   snippet-only by default (`--full` opt-in); `reindex` progress only on
   a TTY.
3. [ ] **A — `--format json`** — NDJSON rows + `_meta {count, total,
   truncated}` on `list`/`search`/`backlinks`/`show`; formatter vars;
   explicit flag — data format never auto-switches on TTY (covers backlog
   #7).
4. [ ] **F — exit codes & misc** — usage error = 2 vs operation failure
   = 1; confirm `tty_other.go` uses x/term; `gen --watch` first error
   sets exit status.

## Phase 4 — big rocks (README roadmap) — **on hold** (lifts with MVP acceptance)

1. [ ] **FTS5 MATCH ranked search** — **[decided]** `queries_raw.go` with
   `// sqlc:skip` beside dbx (sqlc can't parse the hidden column); `stoa
   search` becomes ranked MATCH, old behavior behind `--substring`.
2. [ ] **LLM adapter** — plain `Summarizer` interface, an
   OpenAI-compatible adapter wired in main; `stoa summarize <ref>` and
   `stoa suggest <ref>` → proposed `[[links]]` for review. Invariant
   (review §E): tools never mutate beyond the command's contract.
3. [ ] **`stoa import <dir>`** — bulk import, per-file frontmatter error
   report instead of failing the walk (feeds #12's error UX).

## Phase 5 — polish & release — **on hold** (lifts with MVP acceptance)

1. [ ] **Release engineering** — `just release` (goreleaser or a pinned
   go build + checksums); GitHub Actions CI running `just check`.
2. [ ] **#18 config simplification** — **[decided]** hand-rolled flat
   TOML read/write (drops koanf + providers; surfaces malformed values).
   Do #21 (shared flat-parser helper) in the same step — this is the
   third parser.
3. [ ] **#19** — `failf`: inline, or make it a real user-error marker.
4. [ ] **#22 gen** — one YAML write path (Renderer owns it); `--pdf`
   becomes a comment in `fsBase`.
5. [ ] **#25 docs remainders** — land with their fixes: the
   gen-outside-vault note is inverted by #4; the `.trash` collision note
   goes with #9; the search-LIKE note with #8.
6. [ ] **#24 remainders** — `shortDate` comment/parse, usage column
   derived from command specs.

## Parked — do not implement

- **#28 multi-vault registry & targeting** — critical user decisions
  pending (todo #28; vault-init's "Deferred decisions"). Unblocks only on
  explicit approval. Until then: commands stay single-vault; no growth of
  the vault-targeting surface (`--vault`, `stoa use`, …).

## Backlog slots (feature ideas) — **on hold** (lifts with MVP acceptance)

Pull forward freely; each is small-batch. Default slots:

| idea | slot |
| --- | --- |
| #5 `stoa links <ref>` (query already exists) | Phase 2 |
| #6 `stoa doctor` | seeded by Phase 2 reindex warnings; command on demand |
| #12 `stoa watch` | after Phase 2 (#11's tx makes it nearly free) |
| #7 `--json` | covered by Phase 3 (A) |
| #1 rename, #2 tag, #3 open, #4 journal, #11 append, #9 templates, #10 config verify | unscheduled — grab as needed |
