# Memory Observations

## Architectural Observations
- The codebase leverages dual-backend structure: Python handles background intelligence harvesting and database enrichment (`deep_research.py`, workers), while a Go backend provides high-speed API endpoints.
- SQLite is the preferred storage format, split across specialized domains (`bookmarks.db`, `atlas.db`, `borg.db`, `tormentnexus.db`).
- All sub-modules should seamlessly share configurations via unified `*.db` formats.
- Due to a data loss event, some intended system parts like `catalog.db` and the `.tormentnexus/skills/` tree were lost from the root workspace and required a documented handoff.
- The `go` implementation was verified to compile safely without vcs checks.

## Codebase Traits
- **Data Hygiene First:** Scripts frequently implement deduplication algorithms (like Jaccard) to prevent database bloat.
- **Fail-Safe Operation:** "Don't Stop the Party" ensures processes are highly resilient and autonomous.
- **Unified Standard:** Important versionings should always source back to `VERSION.md`.

## Audit Findings 2026-12-21 (Muse Code, shell down — read-back + live GETs only)
- `GET /api/skills` returns `null` on empty table (nil-slice `c.JSON`); nil → `[]` fix applied in working tree, UNVERIFIED (`go test` blocked).
- Four stub POSTs return `{"status":"ok"}` with no side effects: `research/start`, `research/stop`, `bookmarks/deduplicate`, `categories/refresh` (`routes.go:518-519,570-571`) — HUD buttons over-claim. Real `POST /api/bookmarks` ingestion (`importBookmarks`) is genuine (URL extract → INSERT OR IGNORE → queue append).
- Two dead ingest cards (`IMPORT_DATA`, `RAW_STREAM`, cursor-pointer, no `onClick`) mirrored in both HUDs; zero error-handling strings under `src/` (all POSTs fail silently).
- Live-verified 200s on :5000: analytics summary/timeline/categories/tags/graph/nebula, bookmarks pagination, live-feed, system/logs (kernel v1.2.0, 11447 nodes, 627 pending), battle-cards, research/status (`worker_mode: external`), atlas/summary (17533/14). `/atlas(.html)` >10MB fetch cap — presence only. POSTs + DB download untested. CDP `:9222` has no Muse.ai tab — dual-agent leg blocked.

## Implementation Pass 2026-12-21 (UNVERIFIED — no compiler/test/Edge this cycle)
- `routes.go`: `research/start|stop` persist `intake_enabled` in lazy `worker_control` table (BorgDB-first), read back by `research/status` (borg `running=1` when set; comment records external-supervision follow-up); `deduplicateBookmarks` deletes exact-URL dups (enriched-first keep, NULL/empty skipped, counts returned); `refreshCategories` normalizes blank → `'Unnamed'` (count returned). No POST fired against live DB.
- Both HUDs: `actionError`/`actionNotice` + `describeActionError` + `runControlAction` on all control buttons; `onError` on assimilate; `role="alert"` banners; `IMPORT_DATA` → terminal focus (`#assimilation-terminal`), stream card → `activity` view; zero fire-and-forget POSTs left. Read-back verified only.

## Audit Findings 2026-12-21 pass 9 (parity-first route/HUD audit, shell down — read-back only)

- Route manifest: 14 GET + 7 POST + static `/atlas.html`, `/atlas`, dist SPA (`routes.go:16-40`). Both HUDs query the same 12 display GETs across 7 views each; zero dead `onClick`s, zero TODO/FIXME/stub markers under `src/`; mode switch is a user-chosen theme, not a Simple/Advanced gate.
- Two new P1 backend-without-UI gaps (logged to `TODO.md`/`ROADMAP.md`, no code changed): `POST /api/categories/refresh` has no HUD button in either HUD; `GET /api/analytics/nebula` (3,942 pts) is queried by neither HUD. `POST /api/import` alias unused (HUDs use `/api/bookmarks`) — harmless.
- Tier 1 order for shelled session: build+test → POST roundtrips (incl. refresh-button + nebula wiring) → Edge checklist both modes → `/`-placeholder static-root fix → commit/push.

## Implementation Pass 2026-12-21 pass 10 (UNVERIFIED — no compiler/Edge this cycle)

- Both HUDs: refresh-categories button via `runControlAction` (+ tooltip; action now invalidates categories + bookmarks queries); live nebula projection via `normalizeNebula` helper (real x/y dots, tooltips, count, empty-state, working refresh). Removed cyber dead `OPEN_PROJECTION` button (no `onClick`) and utility static placeholder. Live `/api/analytics/nebula` shape verified `{id,x,y,url,category,score}[]`. Needs: `npm run build`, Edge click/visual check both modes, then commit/push.

## Implementation Pass 2026-12-21 pass 12 (UNVERIFIED — corrects pass-9 "zero dead onClicks" claim)

- Control views hid 8 dead controls (vacuum/sync/flush buttons + static mode toggles, both HUDs) + dead catalog-card arrow buttons. Fixed: new `POST /api/database/vacuum` + `POST /api/research/mode` (intent flag, status read-back) with `TestMaintenanceAndModeEndpoints`; HUDs wire vacuum/refetch/persisted-modes/inspect-jump; SYNC disabled-with-reason (no remote mirror exists — Robert to define or authorize removal). Zero handler-less buttons remain in `src/`. Needs shelled build/test + Edge clicks, then commit/push.

## Audit Findings 2026-12-21 pass 13 (Muse Code, shell UP — first green build+test+Edge this line)

- `go build` OK; `go -C backend test -buildvcs=false ./internal/...` OK (api incl. `TestControlAndHygieneEndpoints` + `TestMaintenanceAndModeEndpoints`, worker incl. native-intake suite); `npm ci` (vite install was corrupt — `dep-Dq2t6Dq0.js` missing) + `node build-render.js` OK, dist rebuilt v1.2.0.
- Fresh binary on `:5001` (repo root, `PORT=5001`): `research/status` 200 with `intake_enabled:false` + `research_mode:deep_scan`; `GET /api/skills` 200 `[]` (nil→`[]` fix VERIFIED live). `:5000` is owned by sibling `bobmarks` stale binary (PID 61664) — all earlier `:5000` anomalies (null skills, placeholder `/`) belong to it, not this tree. Never touched (not our child).
- agent-browser audit (`:5001`): cyber + utility all 7 views render, zero console/page errors; IMPORT_DATA focus card, RAW_STREAM nav, catalog inspect jump (search term set in intel), maintenance + mode + disabled-SYNC controls all present. Screenshots in `~/.agent-browser/tmp/screenshots/`.
- BLOCKED: mutating POST roundtrips denied by approval gate (dedupe/refresh write live rows — Robert's call). Forced-failure banner probe INCONCLUSIVE (no POST observed; likely stale-ref artifact in refetch storm) — banner code path sound by inspection, retry with server UP.
- ENV: `main` 3-ahead but regressed (v1.1.0 React 18 + `_archive/` renames); P1 stays on v1.2.0 base, merge pending review. `catalog.db` + `tormentnexus.db` were deleted on disk — restored via `git restore`; needs `PRAGMA integrity_check` next pass. `.env` at root noted, never opened.

## Design Preferences
- Heavy logging and documentation inside standard markdown formats (`VISION.md`, `ROADMAP.md`, `TODO.md`).
- Scripts should be contained in a dedicated `scripts/` folder or root based on execution context.
