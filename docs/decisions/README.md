# Architecture Decision Records

One ADD per file: `ADD-NNNN-short-name.md`. Format: bold-key header
(Status, Date), then Context, Decision, Consequences — terse, no MADR
frontmatter. Agents must read the relevant ADD before proposing related
changes; decisions are re-opened only by the user's explicit request.

| ADD | decision | status | evidence/details |
|---|---|---|---|
| [ADD-0001](ADD-0001-duckdb-not-adopted.md) | DuckDB is not adopted as stoa's storage engine — SQLite (modernc) only | Decided — rejected (not adopted), 2026-11 | [duckdb-evaluation.md](../duckdb-evaluation.md) |
| [ADD-0002](ADD-0002-cv-theme-template.md) | CV rendering: one `--theme` flag (built-in name or `.typ` file) with an explicit template contract; default theme `classic` | Decided — adopted, 2026-11-12 | commit `2471421`, [reference/cv-template.md](../reference/cv-template.md) |
| [ADD-0003](ADD-0003-sqlite-index-store.md) | SQLite index store: foreign keys always on; migration policy version-scoped (pre-1.0 baseline may move, post-1.0 append-only) | Decided — adopted, 2026-11-12 | commits `81e8fba` + squash, `internal/store/` |

## ADR records under `docs/adr/`

From 2026-11-26, decisions made through the spec-workflow skill are
recorded in the record tool's format under `docs/adr/` (one timestamped
file per decision, validated by `record -mode validate`) — a second
decision location alongside the ADDs above; the legacy ADDs stay here
(migrating them is a post-MVP candidate, OQ-004 in the MVP spec).
Agents must read the relevant record before proposing related changes,
same rule as for ADDs.

| ADR | decision | status |
|---|---|---|
| [20261126T140016.452Z-mvp-scope-cut.md](../adr/20261126T140016.452Z-mvp-scope-cut.md) | MVP scope cut: P0 fixes (#2, #3+#15, #4), goose-noise silencing (#29) and the #27 vault-init rework land before dogfooding; all other plan.md work on hold until the user accepts MVP completion | Approved, 2026-11-26 |
