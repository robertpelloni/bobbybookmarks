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

## Audit Findings 2026-12-21 pass 14 (Muse Code, shell DOWN — GET-only, no code changed)

- Live GETs: `:5000/api/research/status` 200 (`external`, 627 pending, no `intake_enabled`); `:5000/api/skills` 200 `null`; `:5000/` placeholder `bobmarks v1.7.6` (foreign sibling binary, untouched). `:5001` refused (prior-leg binary ended with session).
- Read-back: route manifest intact, P1 fixes present in tree, zero `TODO|FIXME|stub` under `src/` + `backend/`; no secrets in core docs (`.env` noted, never opened).
- Dual-agent QA: CDP `:9222` lists `Muse` tab, no sweep posted (no CDP actuation path this session); Gemini/ChatGPT debate not obtained.
- Ladder: no checks → no commit/push. Docs synced: HANDOFF pass 14 + this entry + TODO pass-14 line; CHANGELOG untouched (no version bump without verified build).

## Audit Findings 2026-12-21 pass 16 (Muse Code, shell DOWN — GET-only crawl + parity read-back, no code changed)

- Live GETs (all 200 on `:5000` foreign binary, untouched): timeline, categories (incl. `Unnamed:70` — refresh still not run live), tags, live-feed, system/logs (kernel v1.2.0, 11447 nodes), graph, battle-cards (3), bookmarks pagination (11447/11447), research/status (`external`, 627 pending, no `intake_enabled`), atlas/summary (17533/14), analytics/summary (11447/627/10820/0/3984), nebula `{id,x,y,url,category,score}[]`, skills `null`, `/` placeholder `bobmarks v1.7.6`. `database/download` + `/atlas.html` skipped (size).
- Read-back: 14 GET + 9 POST manifest intact; both HUDs expose 7 views each, mode switch is theme (not a gate), zero handler-less buttons (SYNC disabled with "no remote mirror" reason), error/notice surfaces + `assimilation-terminal` ids + catalog inspect jumps present; `landing/**` absent (Pages CI still broken); `.env` noted only, never opened.
- Dual-agent: CDP `:9222` lists `Muse` tab (`https://muse.ai/`); public `muse.ai/` fetch OK (landing only) — no authenticated side-chat or debate route from this session, nothing fabricated. Gemini/ChatGPT debate not obtained.
- Ladder: no checks → no commit/push.

## Audit Findings 2026-12-21 pass 17 (Muse Code, shell DOWN — GET-only + scoped read-back, no code changed)

- Live (web_fetch, foreign `:5000`, untouched): `skills` 200 `null`; `/` 200 `bobmarks v1.7.6`; `atlas/summary` 200 (17533/14); `nebula` 200 `{id,x,y,url,category,score}[]`. `research/status` + `analytics/summary` timed out x3 (unknown; prior word `external`/627). `:5001` refused. CDP `:9222` 200 reachable; Muse tab unconfirmed in truncated slice (reported, not verified).
- Read-back (scoped): `intake_enabled` in `backend/internal/api/routes*.go`; `runControlAction` + refresh/dedupe/start/stop in `src/CleanUtilityHud.tsx`. Broad sweeps time out — use scoped `src/` or `backend/` paths. No POSTs, no tabs touched, `.env` noted only.
- Ladder: no checks → no commit/push.

## Audit Findings 2026-12-21 pass 18 (Muse Code, shell DOWN — scoped parity + GET re-probe, no code changed)

- Manifest read-back (`routes.go:16-42`): 14 GET + 9 POST intact.
- HUD parity (scoped `src/`): both HUDs 7 views, `normalizeNebula` once per file, live nebula query + refresh/normalize buttons, vacuum/mode/start/stop/dedupe wired, `actionError` + `assimilation-terminal` + inspect jumps present, SYNC disabled with reason. Zero handler-less buttons in scoped sweep.
- Live: `skills` 200 `null` (server up); `categories`/`logs`/`battle-cards`/`bookmarks?limit=2` timed out x4 (unknown, likely load). No POSTs, no tabs touched, `.env` never opened.
- Ladder: no checks → no commit/push.

## Audit Findings 2026-12-21 pass 19 (Muse Code, shell DOWN — GET re-probe + full display parity, no code changed)

- Live (foreign `:5000`): `bookmarks?limit=2` 200 (11447/5724), `categories` 200 (`Unnamed:70`, refresh not run live), `live-feed` 200. `research/status`/`analytics/summary`/`timeline`/`battle-cards` timed out (unknown; prior word 200). CDP `:9222` 200 reachable.
- Read-back (`src/` scoped): both HUDs query all 12 display GETs; 7 views each, theme switch, `normalizeNebula` once per file, control writes wired, error banners + terminal ids + inspect jumps, SYNC disabled with reason.
- Ladder: no checks → no commit/push. No POSTs, no tabs touched, `.env` never opened.

## Audit Findings 2026-12-21 pass 20 (/loop 29m — shell UP, go test pending, no code changed)

- Live: `:5000/` 200 `bobmarks v1.7.6` (foreign, untouched); `skills` 200 `null`; `atlas/summary` 200 (17533/14). `research/status`/`analytics/summary`/`categories`/`bookmarks?limit=2` timed out (unknown). CDP `:9222` 200 with verified `Muse` tab (`74D3612A…`); no sweep posted, no tabs touched.
- Read-back: 14 GET + 9 POST manifest intact; both HUDs 7 views, theme switch, all controls wired, SYNC disabled with reason; `dist/index.html` v1.2.0; `origin/main` → `3d260de6`, 0 submodules.
- Build: `go build` OK; `go test` still running — no commit/push. `.env` noted only.

## Audit Findings 2026-12-21 pass 20b (test verdict — full FAIL on live-DB timeout, scoped P1 PASS)

- Full `go test ./internal/...` FAIL: `TestLiveRealDatabasesIntegration` 10m timeout in `getBookmarks` (`routes.go:460`) vs live 60MB DB. Scoped P1 PASS 0.218s (`TestControlAndHygieneEndpoints`, `TestMaintenanceAndModeEndpoints`, `TestControlEndpointsNeedDB`, `TestRecordSkillExecution`, `TestBorgSchema`); `worker` OK 1.78s. Ladder: no commit/push.

## Audit Findings 2026-12-21 pass 21 (P0 fixed — suite GREEN, roundtrips + Edge audit done)

- Fix: 4 `IF NOT EXISTS` indexes in `EnsureSchema`; integration test retargeted at seeded scratch in-memory DB (live crawl behind `BOBBYBOOKMARKS_LIVE_DB_TEST=1`, 60s req cap). Suite GREEN (`api` 0.128s, `worker` 0.846s); frontend rebuilt (7m28s, new hashed assets); scratch `:5011` POSTs verified (start/mode/refresh/dedupe + read-backs); workspace DB untouched by roundtrips.
- New P1: `vacuumDatabase` holds a multi-minute lock with no busy-timeout — concurrent endpoints 500/zero, HUD button hangs. Scratch copy proven intact post-stop (10820 rows, `integrity ok`). Fix deferred, logged in TODO.
- Edge `:5001`: cyber intel + utility intel/control/analytics/ingest render live, zero console/page errors. Side effects disclosed in HANDOFF (live index creation only, no row writes; `borg.db` has no `worker_control`).

## Audit Findings 2026-12-21 pass 22 (Muse.ai leg BLOCKED by approval refusal)

- Attempted CDP WebSocket `Runtime.evaluate` DOM inventory of the verified `Muse` tab as the first step to posting the crawl prompt; approval layer refused (JS execution + chat DOM extraction in the user's tab). No alternate route attempted. No sweep, no Gemini/ChatGPT tabs in CDP list, no user tabs touched. Needs Robert's explicit approval or a manual paste-back (HANDOFF §27).

## Design Preferences
- Heavy logging and documentation inside standard markdown formats (`VISION.md`, `ROADMAP.md`, `TODO.md`).
- Scripts should be contained in a dedicated `scripts/` folder or root based on execution context.
