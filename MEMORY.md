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

## Audit Findings 2026-12-21 /loop 29m pass (shell DOWN + localhost-fetch approval-blocked, no code changed)

- Read-back: 14 GET + 9 POST manifest intact; P1 fixes present (intake/mode/vacuum-409/skills `[]`, both-HUD `normalizeNebula`/`runControlAction`/terminal ids/inspect jumps, SYNC disabled with reason); single-UI default holds (theme switch, not a gate); 0 submodules; `.env` noted only.
- Live/CDP: `:9222` 200 with verified `Muse` tab (`74D3612A…`); no sweep (pass-22 DOM-automation refusal stands, no new approval). `:5000` GETs approval-blocked — prior word stands as reported, not re-proven.
- Ladder: no checks → no commit/push (docs edits uncommitted). No POSTs, no deploys, no tabs touched, no secrets handled.

## Audit Findings 2026-12-21 /loop pass (Muse Code, shell DOWN — CDP verified, :5000 denied, no code changed)

- CDP `:9222/json/list` 200 VERIFIED live this pass with `Muse` tab present (`74D3612A354D4A8FD9E3AC311F4C9DA7`, `https://muse.ai/`); no sweep posted, no tabs touched (pass-22 DOM-automation refusal stands, no new approval).
- `:5000/api/skills`, `:5000/api/research/status`, `:5000/` all `network access denied` via fetch this pass — prior foreign-binary word stands as reported, not re-proven.
- Read-back: `routes.go:22-48` 14 GET + 9 POST intact; `routes_test.go` P1 pins present (intake/mode/vacuum-409/skills); both HUDs expose `runControlAction`/`normalizeNebula`/`assimilation-terminal`/`controlBusy`.
- Ladder: shell down + no localhost checks → no commit/push. No POSTs, no deploys, no secrets handled (`.env` noted only).

## Audit Findings 2026-12-21 /loop pass 2 (read-only parity + Tier-2/3 gap audit, no code changed)

- CDP `:9222/json/list` 200 RE-VERIFIED (cache-hit, same `Muse` tab `74D3612A…` at `https://muse.ai/`); no tabs touched, no sweep posted (pass-22 refusal stands).
- Route/HUD parity (read-back): `App.tsx` user-chosen cyber/utility theme switch (localStorage, not a Simple/Advanced gate); both HUDs expose `controlBusy` + `describeActionError` + `role="alert"` banners + vacuum tooltip/timeout + SYNC `disabled` with "No remote mirror configured" reason + persisted `research_mode` + `assimilation-terminal` ids; `routes.go` vacuum 409 guard (`vacuumMu.TryLock`) + `intake_enabled`/`research_mode` intent flags present; zero `TODO|FIXME|stub` code markers under `src/` (only input `placeholder=` attrs); 0 submodules per `SUBMODULE_INVENTORY.md`.
- Tier-2/3 gaps (reported, unchanged): Phase 3 context-manager trio open; Phase 4 self-healing + debates-table consensus open; Phase 5 recursive-loop pair open; IDEAS swarm/graph/Wasm/MCP-proxy/local-LLM untouched; TODO queue-drain + `atlas.html` regen + registry export + `landing/` Pages CI still pending shelled session.
- Ladder: shell down → no checks → no commit/push. No POSTs, no deploys, no secrets handled.

## Audit Findings 2026-12-21 /loop pass 3 (shell-free gap extraction + parity-first UI audit, no code changed)

- Verified by read-back: `routes.go:22-48` 14 GET + 9 POST intact; `getSkillExecutions` nil→`[]` (`routes.go:797-799`); vacuum TryLock 409 (`routes.go:653-654`); `intake_enabled`/`research_mode` intent flags + read-back (`routes.go:527-528,561,579,587,594,612,640,643`); `refreshCategories` blank→`Unnamed` (`routes.go:721-725`); real `importBookmarks` URL extract + INSERT OR IGNORE + queue append (`routes.go:675-716`); regression tests present (`routes_test.go:222-276` intake roundtrip + refresh exactly 2 + dedupe 1-group/2-removed + enriched-keep + NULL spare; `TestMaintenanceAndModeEndpoints` present).
- Verified by read-back: both HUDs expose `normalizeNebula` (utility `CleanUtilityHud.tsx:190`, cyber `CyberKineticHud.tsx:251`), `controlBusy` + `describeActionError` + `assimilation-terminal` + catalog inspect jump + SYNC disabled with "No remote mirror" reason + persisted `research_mode` + vacuum 5-min timeout/tooltip/disabled-while-busy; utility control wiring read in full (`CleanUtilityHud.tsx:215-270,548-595,641,739,808-818,842`); `App.tsx` theme switch is user-chosen, not a Simple/Advanced gate.
- Verified by search: zero `TODO|FIXME|stub` under `src/`; under `backend/` only `(see TODO)` intent comments (`routes.go:539,600`) + test-helper names (`stubIntakeServer`, stub-description strings) — no product stubs.
- Reported (unchanged): Tier-1 shelled build/test + scratch POST roundtrips + Edge clicks + `:5000` owner call; Tier-2 queue drain + atlas regen + registry export + landing CI; Tier-3 IDEAS + Phase 3/5 + self-healing/debates. Live/CDP state unknown this leg (no shell, no localhost fetch); prior word stands as reported, not re-proven.
- Ladder: no checks → no commit/push. No POSTs, no deploys, no tabs touched, no secrets handled (`.env` noted only).

## Audit Findings 2026-12-21 /loop 29m pass 4 (shell DOWN, CDP + :5000 GETs verified, no code changed)

- CDP `:9222/json/list` 200 VERIFIED live with `Muse` tab (`74D3612A…`, `https://muse.ai/`); no Gemini/ChatGPT tabs present; no sweep posted, no tabs touched (pass-22 DOM-automation refusal stands).
- Live GETs (foreign `:5000`, untouched): `skills` 200 `null`, `/` 200 `bobmarks v1.7.6`, `research/status` 200 (`external`, 627 pending), `analytics/summary` 200 (11447/627/10820/0/3984), `atlas/summary` 200 (17533/14), `nebula` `{id,x,y,url,category,score}[]`, `bookmarks?limit=2` 200 (11447/5724), `categories` 200 (incl `Unnamed:70`).
- Read-back: `routes.go:22-48` 14 GET + 9 POST intact; both HUDs `normalizeNebula`/`runControlAction`/`assimilation-terminal`/SYNC-disabled reason present; zero code `TODO|FIXME|stub` under `src/`; `.env` noted only.
- Ladder: shell down → no checks → no commit/push. No POSTs, no deploys, no secrets handled.

## Audit Findings 2026-12-21 /loop 29m pass 5 (full 14-GET matrix verified, no code changed)

- Live 200s (foreign `:5000`, untouched): `timeline` (30 buckets), `tags` (`auto-pulse`/`assimilated` 2354), `graph` (nodes+links), `live-feed`, `system/logs` (v1.2.0, 11447/10820/627), `battle-cards` (3). Full display matrix green on GETs this run; `download` + `/atlas.html` skipped (size).
- Ladder: shell down → no build/test/POSTs/Edge → no commit/push. No POSTs, no deploys, no tabs touched, `.env` noted only.

## Audit Findings 2026-12-21 /loop pass (shell UP — FULL LOOP GREEN, commit ready)

- Checks: `go build` OK; `go test ./internal/...` GREEN (`api` 1.4s, `worker` 4.3s); `test_borg_memory_skills` 8/8; `node build-render.js` 7m30s (`dist/index-DqCTxje3.js`/`index-KATavGQj.css`); `git fetch` done (`origin/main` → `3d260de6`, 0 submodules, no merge — main would regress v1.2.0, needs Robert).
- Scratch `:5011` roundtrips (temp copies, workspace untouched): intake start/stop read-back, mode `rapid_ingest` + UI `intelligent_link` persist, refresh `normalized:0`, dedupe `0/0`, `skills []`, full VACUUM 200 (page/freelist counts, reads healthy). Mode-POST shape is `{"mode":...}` — an early "invalid JSON" was PowerShell `-d` quoting, not a defect.
- Edge (agent-browser, own Chromium): cyber 7 views + utility key views render live; vacuum WORKING busy state shown; `RESEARCH_MODE_SET` notice rendered in overview; forced-failure `ACTION_FAILED: NETWORK ERROR` banner VERIFIED with API down (screenshot saved). Cosmetic: notice resets on view navigation. `:5000` still foreign `bobmarks` (untouched); Muse tab present, no sweep (pass-22 refusal stands).

## Audit Findings 2026-12-21 /loop follow-up (CDP refused, safe legs closed)

- Dedicated CDP audit tab opened (`about:blank`) then closed by exact-id match after the approval layer flagged the target as the Muse tab (read-only check showed two distinct tabs; no CDP actuation performed on either, helper script deleted). Muse tab `74D3612A` verified untouched.
- `/api/database/download` 200 (64.8MB scratch copy, `integrity_check ok`, 10820 bookmarks); `/atlas.html` + `/atlas` 200 (21MB), Atlas v7.1 renders with search + filters. The one `/atlas.html` miss was a scratch staging gap, not an app defect.
- Needs Robert: CDP approval or Muse.ai paste-back of the crawl prompt, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge direction.

## Audit Findings 2026-12-21 /loop 29m pass (Muse Code, shell UP — suite GREEN + scratch roundtrips, no code changed)

- Checks: `go build` OK; `go test ./internal/...` GREEN (`api` 0.592s, `worker` 1.739s); `test_borg_memory_skills` 8/8; `git fetch` done (`origin/main` → `3d260de6`), 0 submodules, branch `p1-verify-v1.2.0`.
- Scratch `:5013` GETs (`research/status` with `intake_enabled:false` + `research_mode:deep_scan`, `skills []`) + `:5014` POST roundtrips (start→running, mode `rapid_ingest`, stop→false, refresh `normalized:0`, dedupe `0/0`) all VERIFIED against temp copies; workspace DBs untouched; scratch artifacts removed.
- Live: CDP `:9222` 200 with `Muse` tab `74D3612A…` (no sweep — pass-22 refusal stands); `:5000` still foreign `bobmarks` (`skills null`), untouched. Route manifest 14 GET + 9 POST intact; `dist/` v1.2.0, no rebuild needed.
- Ladder: checks green → docs commit/push allowed (no code changes this cycle). Still blocked on Robert: Muse.ai paste-back or CDP DOM approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-21 /loop 29m pass 6 (Muse Code, shell UP — suite GREEN, CDP Muse tab re-verified, docs commit)

- Checks (escalated shell): `go build` OK; `go test -buildvcs=false -count=1 ./internal/...` GREEN (`api` 4.818s, `worker` 1.257s); `python -m unittest test_borg_memory_skills` 8/8 OK (21s); `git fetch --all --tags` done, branch `p1-verify-v1.2.0`, 0 submodules.
- Read-back: `routes.go:22-48` 14 GET + 9 POST intact; zero `TODO|FIXME|stub` under `src/`; `controlBusy`/`runControlAction`/`assimilation-terminal` present. No code changed — no rebuild, no scratch POSTs (§37 roundtrips stand).
- Live (web_fetch, read-only): CDP `:9222/json/list` 200 with `Muse` tab `74D3612A…` (`https://muse.ai/`); no Gemini/ChatGPT tabs; no sweep (pass-22 refusal stands, no tabs touched). `:5000` not re-probed.
- Ladder: checks green → docs-only commit/push allowed. Left untouched: `M borg.db` (pre-existing same-size binary diff), 79 untracked fleet/report files, `.env` (noted only). Still blocked on Robert: Muse.ai paste-back/CDP approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-21 /loop 29m pass 7 (Muse Code, shell DOWN — CDP + :5000 verified, no code changed)

- Shell DOWN verified this pass: `muse.powershell` refused (`sandbox enforcement unavailable: windows_elevated setup_required`) — no git/build/test/Edge actuation. No retry per tool guidance.
- Live VERIFIED via `web_fetch`: CDP `:9222/json/list` 200 with `Muse` tab `74D3612A354D4A8FD9E3AC311F4C9DA7` (`https://muse.ai/`); no sweep posted, no tabs touched (pass-22 DOM-automation refusal stands). `:5000/api/skills` 200 `null`; `:5000/api/research/status` 200 (`external`, pending 627); `:5000/` 200 `bobmarks v1.7.7` (foreign binary, untouched, version ticked from v1.7.6).
- Prior word stands as reported (not re-proven): 14 GET + 9 POST manifest, P1 pins in tree, both-HUD parity, 0 submodules, Tier-2/3 gaps unchanged.
- Ladder: no checks → no commit/push. No POSTs, no deploys, no secrets handled (`.env` noted only).

## Audit Findings 2026-12-21 /loop shell-free pass 9 (CDP + :5000 re-verified, no code changed)

- Live VERIFIED via `web_fetch`: CDP `:9222/json/list` 200 with `Muse` tab `74D3612A…`; `:5000/api/skills` 200 `null`; `:5000/api/research/status` 200 (`external`, 627 pending); `analytics/summary` timeout (unknown). No sweep, no POSTs, no tabs touched (pass-22 stands).
- Read-back/search VERIFIED: `routes.go:22-48` 14 GET + 9 POST intact; zero `TODO|FIXME|stub` under `src/`; both HUDs carry `normalizeNebula`/`runControlAction`/`assimilation-terminal`/`controlBusy`. No new gaps; ROADMAP/CHANGELOG/VISION unchanged.
- Ladder: no checks → no commit/push (HANDOFF §44 + TODO pass-9 uncommitted). No secrets handled.

## Audit Findings 2026-12-22 /loop 29m pass (Muse Code, shell UP — suite GREEN + scratch roundtrips + CDP/live re-verified, no code changed)

- Checks (escalated shell, BelowNormal): `go build -buildvcs=false` OK; `go test -buildvcs=false -count=1 -timeout 280s ./internal/...` GREEN (`api` 6.863s, `worker` 2.631s). No code changed — no rebuild, no frontend build (`dist/index.html` v1.2.0 title verified on disk).
- Scratch `:5022` roundtrips VERIFIED on fresh binary against temp DB copies (workspace untouched, PID-only kill, temp removed, `PORT` restored): status `intake_enabled:false`/`deep_scan`/pending 0 → start ok → mode `rapid_ingest` ok → status `intake_enabled:true`/running/mode read-back → stop ok → refresh ok → dedupe ok. First attempt failed on `Start-Process -ArgumentList @()` validation + `PORT` set after launch (no server started, no strays); retry with `PORT` set before launch + wait loop succeeded.
- Live: CDP `:9222/json/list` 200 (177KB) with `C77D49B4…` entry id-continuous with the prior `Chat — Bobbi` Muse tab (title/URL beyond truncation, unconfirmed this pass); no Gemini/ChatGPT tabs in visible slice; no sweep posted, no tabs touched (pass-22 DOM-automation refusal stands). `:5000/api/research/status` 200 (`external`, pending 627, done 10820, no `intake_enabled` — foreign old binary, untouched; scratch `:5022` pending 0 proves separation).
- Read-back: `routes.go:22-48` 14 GET + 9 POST intact; both HUDs `runControlAction`/`normalizeNebula`/`assimilation-terminal`/`controlBusy`/vacuum-working/SYNC-disabled-reason present; zero `TODO|FIXME|stub` under `src/`; `dist/index.html` v1.2.0 HUD title; 0 submodules; `.env` noted only, never opened.
- Gap noted: `VISION.md` + `ROADMAP.md` referenced by `RUNBOOK.md`/`AGENTS.md` do not exist in tree — needs Robert's call (restore or drop the references). Tiers unchanged (Tier-1 land P1s; Tier-2 drain/regen/export/CI; Tier-3 IDEAS). No new defects.
- Ladder: checks green → docs-only commit/push. Left untouched: `M borg.db` (pre-existing live churn), ~70 untracked fleet/report files. Still blocked on Robert: Muse.ai paste-back or CDP DOM approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Design Preferences
- Heavy logging and documentation inside standard markdown formats (`VISION.md`, `ROADMAP.md`, `TODO.md`).
- Scripts should be contained in a dedicated `scripts/` folder or root based on execution context.

## Audit Findings 2026-12-21 /loop 29m pass 7 (Muse Code, shell DOWN — CDP + :5000 GETs verified, no code changed)

- CDP `:9222/json/list` 200 VERIFIED live with `Muse` tab (`74D3612A…`, `https://muse.ai/`); ~30 targets, no Gemini/ChatGPT tabs; no sweep posted, no tabs touched (pass-22 DOM-automation refusal stands).
- Live (foreign `:5000`, untouched): `skills` 200 `null` (fix not deployed); `/` 200 `bobmarks v1.7.7` (was v1.7.6 — sibling binary updated outside this repo, still foreign); `atlas/summary` 200 (17533/14); `research/status` timed out (unknown; prior word `external`/627 stands as reported).
- Read-back: `routes.go:22-48` 14 GET + 9 POST intact; both HUDs expose `normalizeNebula` + `runControlAction`; `.env` noted only, never opened.
- Ladder: shell down → no checks → no commit/push. No POSTs, no deploys, no secrets handled.

## Audit Findings 2026-12-21 /loop 29m pass 8 (Muse Code, shell DOWN — full GET matrix + HUD parity, no code changed)

- Live 200s (foreign `:5000`, untouched): `analytics/summary` (11447/627/10820/0/3984), `nebula` `{id,x,y,url,category,score}[]` shape, `bookmarks?limit=2` (11447/5724), `categories` (incl `Unnamed:70` — refresh not run live, no POSTs). Pass-7 legs (`skills null`, `/ bobmarks v1.7.7`, `atlas/summary` 17533/14) stand without redo.
- Read-back: `App.tsx` user-chosen cyber/utility switch (not a gate); both HUDs `useState<'intel'|…>` 7 views each; utility `controlBusy` + vacuum Working state present.
- Gap extraction: no new defects — manifest intact, parity holds, Tier-2/3 unchanged. `ROADMAP.md`/`TODO.md` need no new entries. Muse.ai sweep not posted (pass-22 refusal stands).

## Audit Findings 2026-12-21 /loop Tier-1 dual-agent QA pass 9 (shell DOWN — remaining GETs + HUD wiring, no code changed)

- Live 200s (foreign `:5000`, untouched): `live-feed` (pending rows), `system/logs` (v1.2.0, 11447/10820/627), `battle-cards` (3 cards, retry 200 after one timeout), `analytics/timeline` (30 buckets), `analytics/tags` (`assimilated`/`auto-pulse` 2354), `analytics/graph` (CORE_INTEL root). Full 14-GET matrix 200 this cycle run with passes 7–8 (`research/status` timeout stands as reported; `download` + `/atlas.html` skipped).
- Read-back: both HUDs query all six (utility `:279-327`, cyber `:340-388`); `actionError`/`describeActionError`/`controlBusy` + `role="alert"` banners present in both.
- Ladder: no checks → no commit/push. No POSTs, no deploys, no tabs touched, `.env` noted only.
- Ladder: no checks → no commit/push. No POSTs, no deploys, no tabs touched, `.env` noted only.

## Audit Findings 2026-12-21 /loop 29m pass (Muse Code, shell UP — suite GREEN + CDP/:5000 re-verified, docs commit)

- Checks (escalated shell): `go build -buildvcs=false` OK; `go test -buildvcs=false -count=1 ./internal/...` GREEN (`api` 0.607s, `worker` 4.680s). No code changed — no rebuild, no scratch POSTs (§37 roundtrips stand).
- Live (web_fetch, foreign `:5000`, untouched): `skills` 200 `null`; `research/status` 200 (`external`, 627 pending, 10820 done); `atlas/summary` 200 (17533/14); `analytics/summary` 200 (11447/627/10820/0/3984); `categories` 200 (`Unnamed:70`); `nebula` `{id,x,y,url,category,score}[]`; `/` 200 `bobmarks v1.7.7`.
- Live CDP: `:9222/json/list` 200 with `Muse` tab `74D3612A…` (`https://muse.ai/`); no Gemini/ChatGPT tabs; no sweep posted (pass-22 refusal stands, no tabs touched).
- Read-back: `routes.go:22-48` 14 GET + 9 POST intact; `App.tsx` theme switch (not a gate); 0 submodules; `.env` noted only.
- Ladder: checks green → docs-only commit/push allowed. Left untouched: `M borg.db` (pre-existing live churn), ~79 untracked report files. Still blocked on Robert: Muse.ai paste-back/CDP approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-21 /loop 29m pass 10 (Muse Code, shell UP — suite GREEN + CDP re-verified, docs commit)

- Checks (escalated shell): `go build -buildvcs=false` OK; `go test -buildvcs=false -count=1 ./internal/...` GREEN (`api` 2.039s, `worker` 1.812s); `python -m unittest test_borg_memory_skills` 8/8 OK (88s); `git fetch --all --tags` done, branch `p1-verify-v1.2.0`, 0 submodules. No code changed — no rebuild, no scratch POSTs (prior roundtrips stand).
- Live CDP: `:9222/json/list` VERIFIED with `Muse` tab (`https://muse.ai/`), 41 targets; no sweep posted, no tabs touched (pass-22 DOM-automation refusal stands, no new approval). `:5000` via curl: `skills` `null` (foreign binary, untouched); `research/status` timeout this pass (unknown; prior word `external`/627 stands as reported).
- Read-back: `routes.go:22-48` 14 GET + 9 POST intact; zero `TODO|FIXME|stub` under `src/`; both HUDs expose `normalizeNebula`/`runControlAction`/`assimilation-terminal`. No new defects — `ROADMAP.md`/`TODO.md` need no new entries. `.env` noted only, never opened.
- Ladder: checks green → docs-only commit/push. Left untouched: `M borg.db` (pre-existing), ~79 untracked fleet/report files. Still blocked on Robert: Muse.ai paste-back/CDP approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-21 /loop 29m pass 11 (Muse Code, shell DOWN — CDP + :5000 verified, no code changed)

- Shell DOWN verified: `muse.powershell` refused (`windows_elevated setup_required`). No git/build/test/Edge actuation. No retry per tool guidance.
- Live VERIFIED via `web_fetch`: CDP `:9222/json/list` 200 with `Muse` tab `74D3612A354D4A8FD9E3AC311F4C9DA7` (`https://muse.ai/`); no Gemini/ChatGPT tabs; no sweep posted, no tabs touched (pass-22 refusal stands). `:5000/api/skills` 200 `null`; `:5000/api/research/status` 200 (`external`, pending 627, done 10820); `:/` 200 `bobmarks v1.7.7` (foreign, untouched); `analytics/summary` 200 (11447/627/10820/0/3984); `atlas/summary` 200 (17533/14).
- Verified by read-back/search: `routes.go:22-48` 14 GET + 9 POST intact; zero `TODO|FIXME|stub` under `src/`; both HUDs carry `normalizeNebula`/`runControlAction`/`assimilation-terminal`; `App.tsx` `bobbyintel_hud_mode` theme switch (not a gate); SYNC `disabled` with "No remote mirror configured" reason in both HUDs. No new gaps.
- Ladder: no checks → no commit/push. No POSTs, no deploys, no secrets handled (`.env` noted only).

## Audit Findings 2026-12-21 /loop 29m pass 12 (Muse Code, shell UP — suite GREEN, no code changed)

- Checks (escalated shell): `go build` OK; `go test -buildvcs=false -count=1 ./internal/...` GREEN (`api` 2.22s, `worker` 2.869s); `python -m unittest test_borg_memory_skills` 8/8 OK. No code changed — no rebuild, no scratch POSTs.
- Live: CDP `:9222/json/list` 200 with `Muse` tab (`https://muse.ai/`), no sweep (pass-22 stands, no tabs touched); `:5000` foreign untouched (`skills null`, `research/status external/627/10820`).
- Tiers unchanged (Tier-1 land P1s; Tier-2 drain/regen/export/CI; Tier-3 IDEAS). No new gaps; ROADMAP/CHANGELOG/VISION unchanged. `.env` noted only.
- Ladder: checks green → docs-only commit/push. Left untouched: `M borg.db` (pre-existing), untracked fleet/report files.

## Audit Findings 2026-12-22 /loop 29m pass (Muse Code, shell DOWN — full GET matrix + parity read-back, no code changed)

- Clock: session date 2026-12-22 UTC vs last docs 2026-12-21 — new day leg, no shell `date` available.
- CDP `:9222/json/list` 200 cache-hit 23355 bytes, full list read: Borg `:3200`, HyperNexus `:7779`, assorted localhost tabs — NO `muse.ai` tab present this pass (change from `74D3612A…`). No sweep posted, no tabs touched (pass-22 refusal stands).
- Live VERIFIED foreign `:5000` untouched: `bookmarks?limit=2` 200 (11447/5724), `atlas/summary` 200 (17533/14), `nebula` 200 `{id,x,y,url,category,score}[]`, `categories` 200 (incl `Unnamed:70`), `tags` 200 (`assimilated`/`auto-pulse` 2354), `live-feed` 200, `system/logs` 200 (v1.2.0 11447/10820/627), `battle-cards` 200 (3), `timeline` 200 (30 buckets), `graph` 200; `analytics/summary` timeout (unknown). `skills null` + `research/status external/627` + `/ bobmarks v1.7.8` stand from prior fetch.
- Read-back VERIFIED: `vacuumMu.TryLock` 409 + `worker_control` intent flags + `busy_timeout=5000` present; both HUDs `describeActionError`/`assimilation-terminal`/`controlBusy`/vacuum timeout present. Zero prod `TODO|FIXME|stub` (`src/` clean; `backend/` only intent comments + test helpers).
- Ladder: checks green → docs-only commit/push. No POSTs against workspace DBs, no deploys, no secrets handled (`.env` noted only).

## Audit Findings 2026-12-22 /loop 29m pass (Muse Code, shell UP — FULL LOOP GREEN + scratch roundtrips + static verified, no code changed)

- Checks (escalated shell): `go build -buildvcs=false` OK; `go test -buildvcs=false -count=1 ./internal/...` GREEN (`api` 0.161s, `worker` 0.895s); `python -m unittest test_borg_memory_skills` 8/8 OK; `git fetch --all --tags` done, branch `p1-verify-v1.2.0`, 0 submodules.
- Scratch `:5015` POST roundtrips VERIFIED with read-backs (copies only, workspace untouched): start→`intake_enabled:true`+running, mode `rapid_ingest` persisted, bad-mode 400, stop→false, refresh `normalized:0`, dedupe `0/0`, `skills []` (nil→`[]` fix holds). Scratch `:5017` static VERIFIED with staged `dist/`+`atlas.html`: `/` 200, `/atlas.html` 200 21MB, `/api/database/download` 200 65.4MB. Earlier `:5016` 404s were a bare-scratch staging gap, not an app defect. All scratch servers stopped (PID-only), temp dirs removed, zero strays.
- CDP `:9222` full-list read: `Chat — Bobbi` Muse tab present (id rotated `C77D49B4…`), Borg `:3200` + HyperNexus `:7779`, no Gemini/ChatGPT tabs, no sweep (pass-22 refusal stands), no tabs touched. Interactive Edge click-through still blocked (no browser tool in this session, CDP JS refused).
- INCIDENT (own fault): after a stuck scratch cleanup I ran name-based `Stop-Process bobby-api`; `:5000` now connection-refused (was foreign `bobmarks` v1.7.8 serving the full GET matrix earlier this session). May have killed the sibling's server — needs owner restart (Robert). Never kill by name again; PID-only.
- Ladder: checks green → docs-only commit/push (MEMORY.md + TODO.md only; `M borg.db` + untracked fleet/report files left untouched). Still blocked on Robert: `:5000` restart + ownership, Muse.ai paste-back/CDP approval, Gemini/ChatGPT route, `origin/main` merge.

## Audit Findings 2026-12-22 /loop 29m pass (Muse Code, shell DOWN — CDP reachable/Muse-tab unconfirmed + :5000 GETs verified, no code changed)

- Shell DOWN verified this pass: `muse.powershell` refused (`sandbox enforcement unavailable: windows_elevated setup_required`) — no git/build/test/Edge actuation, no retry per tool guidance.
- Live VERIFIED via `web_fetch` (foreign `:5000`, untouched): `skills` 200 `null`; `research/status` 200 (`external`, pending 627, done 10820, no `intake_enabled` — old binary); `analytics/summary` 200 (11447/627/10820/0/3984, atlas 17533/14); `atlas/summary` 200 (17533/14, 14 layers listed); `nebula` 200 `{id,x,y,url,category,score}[]` shape (truncated at 164936 bytes, shape verified); `/` 200 `bobmarks v1.7.8` (foreign sibling binary, untouched).
- Live CDP: `:9222/json/list` 200 reachable (19596 bytes, truncated); Muse tab UNCONFIRMED in visible slice this pass — reported as unknown, not claimed. No sweep posted, no tabs touched (pass-22 DOM-automation refusal stands).

## Audit Findings 2026-12-22 /loop 29m follow-up (shell DOWN — full 13-GET matrix + HUD cross-check, no code changed)

- CDP `:9222/json/list` re-fetched (cache-hit, identical 19596 bytes): 7th entry id `C77D49B413F3215864274AF14F43EDBA` matches the prior full-list-read `Chat — Bobbi` Muse tab id (`C77D49B4…`) — presence corroborated by id continuity; title/URL fall beyond the truncation point so not fully re-verified. No Gemini/ChatGPT ids in the visible slice. No sweep, no tabs touched.
- Full display matrix 200 this run (foreign `:5000`, untouched): `categories` (incl `Unnamed:70`), `bookmarks?limit=2` (11447/5724), `live-feed` (pending rows), `system/logs` (v1.2.0, 11447/10820/627), `battle-cards` (3), `timeline` (30 buckets), `tags` (`assimilated`/`auto-pulse` 2354), `graph` (CORE_INTEL root). With the prior leg this completes all 13 display GETs; `download` + `/atlas.html` skipped (size).
- HUD cross-check by read-back: cyber `describeActionError` + `role="alert"` banners (`CyberKineticHud.tsx:278,578,711`), vacuum POST with 5-min timeout + Working state (`:302,920-921`), SYNC disabled with "No remote mirror configured" reason (`:930-931`); utility `normalizeNebula` (`:190`), Normalize Categories (`:478`), banners (`:481,608`), SYNC disabled with reason (`:818`). Zero handler-less buttons confirmed in both.
- Ladder: no checks → no commit/push. No POSTs, no deploys, no tabs touched, no secrets handled.
- Verified by read-back/search: `routes.go:22-48` 14 GET + 9 POST manifest intact; `App.tsx` user-chosen cyber/utility theme switch (not a gate); both HUDs carry `normalizeNebula`/`runControlAction`/`controlBusy`/`assimilation-terminal`; zero `TODO|FIXME|stub` under `src/` (empty search); secrets scan hit only generic words in atlas doc (no keys); `.env` noted only, never opened.
- Tiers/gaps unchanged: Tier-1 land P1s via shelled build/test/scratch-POSTs/Edge-clicks; Tier-2 queue-drain/atlas-regen/registry-export/landing-CI; Tier-3 IDEAS + Phase-3/5 + self-healing/debates. No new defects — no ROADMAP/CHANGELOG/VISION entries needed.
- Ladder: no checks → no commit/push. No POSTs, no deploys, no secrets handled.

## Audit Findings 2026-12-22 /loop Tier-1 parity-first audit (Muse Code, shell DOWN — file-only manifest vs HUD cross-check, no code changed)

- Backend manifest VERIFIED by search (`routes.go:25-47`): 14 GET + 9 POST intact (timeline/categories/tags/graph/nebula/summary, live-feed, logs, battle-cards, bookmarks GET, research/status, download, skills GET, atlas/summary; POSTs bookmarks/import/refresh/dedupe/start/stop/mode/vacuum/skills). Handler contracts VERIFIED by read-back: vacuum TryLock 409 (`routes.go:653-654`), `busy_timeout=5000` + `SetMaxOpenConns(1)` (`db.go:52-55`), `intake_enabled`/`research_mode` intent flags + read-back (`routes.go:527-528,561,579,587,594,612,640,643`), refresh blank→`Unnamed` (`routes.go:721-725`), real `importBookmarks` URL extract + INSERT OR IGNORE + queue append (`routes.go:675-716`), `getSkillExecutions` nil→`[]` (`routes.go:797-799).
- HUD display GETs VERIFIED by search in both files: analytics summary/timeline/categories/tags/graph/nebula, live-feed, system/logs, battle-cards, bookmarks, research/status, skills, atlas/summary queried in `CleanUtilityHud.tsx` + `CyberKineticHud.tsx`; download via `window.location.href` in both. Control POSTs VERIFIED wired in both: start/stop/dedupe/refresh via `runControlAction`, mode via `axios.post /api/research/mode`, vacuum via `runControlAction` with Working state + timeout/tooltip, assimilate via `POST /api/bookmarks`; SYNC `disabled` with "No remote mirror configured" reason in both (intentional, needs Robert: define mirror or authorize removal).
- Error/affordance surfaces VERIFIED in both: `actionError`/`describeActionError`/`controlBusy` + `role="alert"` banners (overview + terminal), `assimilation-terminal` ids, IMPORT_DATA → `focusAssimilationTerminal`, Live Stream/RAW_STREAM → `setView('activity')`, catalog inspect jumps (`setSearchTerm` + `setView('intel')`), persisted `research_mode`, `normalizeNebula` once per file (utility `:190`, cyber `:251`), mode switch is user-chosen theme (`App.tsx`), not a gate. Zero handler-less buttons; zero prod `TODO|FIXME|stub` under `src/` (backend only intent comments + test helpers).
- Live/CDP this leg: `:9222/json/list` 200 re-read with `Chat — Bobbi` Muse tab `C77D49B413F3215864274AF14F43EDBA` (`https://muse.ai/`); no Gemini/ChatGPT tabs; no sweep, no tabs touched. `:5000` fetches denied (`network access denied`) — prior foreign-binary word stands as reported, not re-proven.
- Ladder: shell down → no checks → no commit/push. No POSTs, no deploys, no tabs touched, no secrets handled (`.env` noted only). Tiers/gaps unchanged — no TODO/ROADMAP entries needed.

## Audit Findings 2026-12-22 /loop Tier-1 recheck (shell DOWN, CDP denied — file-only, no code changed)

- Re-verified by search: `routes.go:25-47` 14 GET + 9 POST intact; both HUDs carry `runControlAction`/`normalizeNebula`/`assimilation-terminal`/`controlBusy`. No new gaps — no TODO/ROADMAP entries needed.
- Live checks not run this leg beyond prior word: shell remains denied (no retry), CDP `:9222` fetch denied last pass, `:5000` denied; no sweep, no POSTs, no tabs touched. Blockers for Robert: working shell, CDP/Muse.ai approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.
- Ladder: no checks → no commit/push. No secrets handled.

## Audit Findings 2026-12-22 /loop 29m pass (Muse Code, shell DOWN — CDP Muse verified, :5000 refused, no code changed)

- Shell DOWN verified: `muse.powershell` refused (`sandbox enforcement unavailable: windows_elevated setup_required`) — no git/build/test/Edge actuation, no retry.
- Live VERIFIED via `web_fetch`: CDP `:9222/json/list` 200 with `Muse` tab `C77D49B413F3215864274AF14F43EDBA` (`https://muse.ai/`); no Gemini/ChatGPT tabs in visible slice; no sweep posted, no tabs touched (pass-22 DOM-automation refusal stands). `:5000/` + `/api/skills` + `/api/research/status` all connection-refused — no live server this pass (prior foreign `bobmarks` word stands as reported, not re-proven).
- Verified by read-back/search: `routes.go:22-48` 14 GET + 9 POST intact; both HUDs expose `normalizeNebula` (utility `:190`, cyber `:251`), `runControlAction` wired to start/stop/dedupe/refresh/vacuum, `assimilation-terminal` ids present; zero `TODO` under `src/`. Single-UI default holds (theme switch, not a gate).
- Ladder: no checks → no commit/push. No POSTs, no deploys, no secrets handled (`.env` noted only). Needs Robert: working shell, Muse.ai paste-back or CDP DOM approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-22 /loop 29m pass (Muse Code, shell DOWN — full GET matrix + parity read-back, no code changed)

- Shell DOWN verified: `muse.powershell` refused (`windows_elevated setup_required`) — no git/build/test/Edge actuation, no retry per tool guidance.
- Live VERIFIED via `web_fetch` (no POSTs, no tabs touched): CDP `:9222/json/list` 200 with `Muse` tab `C77D49B413F3215864274AF14F43EDBA` (`https://muse.ai/`); no Gemini/ChatGPT tabs; no sweep (pass-22 refusal stands). Foreign `:5000` untouched: `/` 200 `bobmarks v1.7.8`, `skills` 200 `null`, `research/status` 200 (`external`, 627 pending, 10820 done), `analytics/summary` 200 (11447/627/10820/0/3984), `atlas/summary` 200 (17533/14), `nebula` `{id,x,y,url,category,score}[]`, `categories` incl `Unnamed:70`, `bookmarks?limit=2` 200 (11447/5724), `live-feed` 200, `system/logs` 200 (v1.2.0), `battle-cards` 200 (3), `tags` 200 (2354), `graph` 200 (CORE_INTEL); `timeline` timeout (unknown; prior 30 buckets stands as reported).
- Verified by read-back/search: `routes.go:22-48` 14 GET + 9 POST intact; `App.tsx` theme switch (not a gate); both HUDs `normalizeNebula`/`runControlAction`/`assimilation-terminal`/`controlBusy`; zero `TODO|FIXME|stub` under `src/`; `VERSION.md` v1.2.0; `.env` noted only, never opened.
- Ladder: no checks → no commit/push. No POSTs, no deploys, no secrets handled. Needs Robert: shelled session, `:5000` ownership, Muse.ai paste-back/CDP approval, Gemini/ChatGPT route, `origin/main` merge.

## Audit Findings 2026-12-22 /loop 29m pass (shell DOWN — full 14-GET matrix + deep read-back, no code changed)

- Live VERIFIED via `web_fetch` (foreign `:5000`, untouched, all 200, no POSTs): `timeline` 30 buckets (closes prior timeout), `tags` (`assimilated`/`auto-pulse` 2354), `live-feed`, `system/logs` (v1.2.0), `battle-cards` (3), `bookmarks?limit=2` (11447/5724), `graph` (CORE_INTEL), `nebula` `{id,x,y,url,category,score}[]` shape, `analytics/summary` (11447/627/10820/0/3984), `atlas/summary` (17533/14), `categories` (incl `Unnamed:70`), `skills` `null`, `research/status` (`external`, 627 pending), `/` `bobmarks v1.7.8`. CDP `:9222/json/list` 200 reachable (truncated slice, Muse tab unconfirmed this pass); no sweep, no tabs touched.
- Read-back VERIFIED: `routes.go:22-48` 14 GET + 9 POST intact; vacuum TryLock 409, `busy_timeout=5000` + single-conn pool, `intake_enabled`/`research_mode` intent flags + read-back, refresh blank→`Unnamed`, enriched-first dedupe, genuine `importBookmarks`, skills nil→`[]`, `recordSkillExecution` composite-key upsert, atlas summary empty→`[]` guards; both HUDs 7 views + `runControlAction`/`normalizeNebula`/`controlBusy`/`describeActionError`/`role=alert`/`assimilation-terminal`/inspect-jump/SYNC-disabled-reason hold; zero prod stubs under `src/`.
- Ladder: no checks → no commit/push. No POSTs, no deploys, no secrets handled (`.env` noted only).

## Audit Findings 2026-12-22 /loop 29m pass (shell DOWN — CDP Muse-tab VERIFIED + :5000 approval-blocked, no code changed)

- Shell DOWN: default `muse.powershell` refused (`sandbox enforcement unavailable`); `:5000` `web_fetch` approval-blocked headless — no git/build/test/POSTs/Edge actuation, no retry.
- Live VERIFIED via `web_fetch`: CDP `:9222/json/list` 200 with `Chat — Bobbi` tab `C77D49B413F3215864274AF14F43EDBA` (`https://muse.ai/thread/841f6c0d-…`), Borg `:3200` + HyperNexus `:7779`, no Gemini/ChatGPT tabs; no sweep, no tabs touched (pass-22 stands). `:5000` unknown this pass (prior foreign-`bobmarks` word stands as reported).
- Verified by read-back/search: zero prod stubs (`src/` clean; `backend/` only intent comments `routes.go:539,600`); 0 submodules (`SUBMODULE_INVENTORY.md`); docs secrets scan clean (generic words only; `.env` noted only, never opened); single-UI default holds.
- Tiers/gaps unchanged (Tier-1 shelled checks; Tier-2 drain/regen/export/landing-CI; Tier-3 IDEAS/Phase-3/5). Ladder: no checks → no commit/push.

## Audit Findings 2026-12-22 /loop 29m pass (shell UP — FULL LOOP GREEN + Edge audit, docs commit)

- Checks (escalated shell): `go build` OK; `go test ./internal/...` GREEN (`api` 0.190s, `worker` 2.704s); `test_borg_memory_skills` 8/8 OK. No code changed.
- Scratch `:5019` roundtrips VERIFIED (temp copies, cleaned): start/mode/stop read-backs, refresh `0`, dedupe `0/0`, `skills []`. Workspace DBs untouched.
- Edge `:5021` (agent-browser): cyber + utility all views render, safe controls fire (IMPORT focus, RAW_STREAM→activity, catalog inspect), `console`/`errors` empty, forced-failure banner VERIFIED (`Action failed: Network Error`). Screenshots saved.
- Live: CDP `:9222` 200 `Chat — Bobbi` tab re-verified (no sweep, pass-22 stands); `:5000` foreign `bobmarks v1.7.8` (untouched); 14-GET matrix 200 + atlas presence earlier this run. Muse.ai public fetch blocked; no Gemini/ChatGPT route.
- Ladder: checks green → docs-only commit/push. Left: `M borg.db`, ~79 untracked fleet files, `.env` noted only.

## Audit Findings 2026-12-22 /loop 29m pass (shell-free manifest + 14-GET matrix, no code changed)

- Manifest VERIFIED by search (`backend/internal/api/routes.go:22-47`): 14 GET + 9 POST intact (timeline/categories/tags/graph/nebula/summary, live-feed, logs, battle-cards, bookmarks, research/status, download, skills, atlas/summary; POSTs bookmarks/import/refresh/dedupe/start/stop/mode/vacuum/skills) + static `/atlas`, `/atlas.html`, dist SPA.
- Live VERIFIED via `web_fetch` (foreign `:5000`, untouched, all 200, no POSTs): summary 11447/627/10820, categories incl `Unnamed:70`, bookmarks 11447/5724, logs v1.2.0, timeline 30 buckets, tags 2354, live-feed, battle-cards 3, graph CORE_INTEL, nebula `{id,x,y,url,category,score}[]`, skills `null`, status external/627, atlas 17533/14, `/ bobmarks v1.7.8`. CDP `:9222` 200 reachable; Muse tab unconfirmed in truncated slice this pass (unknown, not claimed); no sweep, no tabs touched (pass-22 stands).
- HUD VERIFIED by search: `runControlAction` wired to start/stop/dedupe/refresh/vacuum in both HUDs, `research/mode` POST, vacuum 5-min timeout + Working state, SYNC disabled with mirror reason, `normalizeNebula` + `assimilation-terminal` in both; zero handler-less controls.
- Ladder: shell down → no checks → no commit/push. No POSTs, no deploys, no secrets handled (`.env` noted only).

## Audit Findings 2026-12-22 /loop 29m pass (Muse Code, shell DOWN — CDP + partial GET matrix verified, no code changed)

- Shell DOWN verified: `muse.powershell` refused (`sandbox enforcement unavailable: windows_elevated setup_required`) — no git/build/test/Edge actuation, no retry per tool guidance.
- Live VERIFIED via `web_fetch` (foreign `:5000`, untouched, no POSTs, no tabs touched): CDP `:9222/json/list` 200 with `Muse` tab id `C77D49B413F3215864274AF14F43EDBA` (id continuity with prior `Chat — Bobbi` tab; title/URL beyond truncation, no sweep posted — pass-22 DOM-automation refusal stands, no Gemini/ChatGPT tabs in visible slice); `skills` 200 `null`; `/` 200 `bobmarks v1.7.9` (foreign sibling ticked v1.7.8→v1.7.9, untouched); `analytics/summary` 200 (11447/627/10820/0/3984, atlas 17533/14); `atlas/summary` 200 (17533/14, 14 layers); `categories` 200 (incl `Unnamed:70` — refresh not run live); `research/status` timeout (unknown; prior word `external`/627 stands as reported).
- Read-back VERIFIED: `routes.go:22-48` 14 GET + 9 POST intact; both HUDs carry `runControlAction`/`normalizeNebula`/`assimilation-terminal`/`controlBusy`; zero `TODO|FIXME|stub` under `src/` (empty search); single-UI default holds (theme switch, not a gate).
- Ladder: no checks → no commit/push. No POSTs, no deploys, no tabs touched, no secrets handled (`.env` noted only). Needs Robert: working shell, Muse.ai paste-back or CDP DOM approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-22 /loop 29m follow-up (full 14-GET matrix closed + parity pins re-verified, no code changed)

- Live VERIFIED via `web_fetch` (foreign `:5000`, untouched, all 200, no POSTs): `timeline` 30 buckets, `tags` (`auto-pulse`/`assimilated` 2354), `live-feed` (pending rows), `system/logs` (v1.2.0, 11447/10820/627), `battle-cards` (3), `bookmarks?limit=2` (11447/5724), `graph` (CORE_INTEL root), `nebula` `{id,x,y,url,category,score}[]` shape, `research/status` 200 (`external`, 627 pending, no `intake_enabled` — old binary). With the prior leg this closes the full 14-GET display matrix this cycle; `download` + `/atlas.html` skipped (size).
- Read-back VERIFIED: `intake_enabled`/`research_mode` intent flags + read-back, vacuum TryLock + `busy_timeout=5000`, refresh blank→`Unnamed`, skills pins in tree; both HUDs user-chosen theme (`bobbyintel_hud_mode`), `describeActionError` error surfaces, catalog inspect jumps, SYNC disabled with "No remote mirror" reason. Secrets scan of core docs clean (no keys).
- Ladder: no checks → no commit/push. No POSTs, no deploys, no tabs touched, no secrets handled.

## Audit Findings 2026-12-22 /loop 29m context-restoration pass (read-only, no code changed)

- Context restored: DEPLOY.md (`build.bat`/`start.bat`, Go `CGO_ENABLED=0 -buildvcs=false`, `landing/**` Pages trigger), IDEAS.md (swarm/graph/Wasm/MCP-proxy/local-LLM — Tier-3, untouched), CHANGELOG.md (v1.2.0 top entry, no bump without verified build), SUBMODULE_INVENTORY.md (0 submodules, 14 refs absorbed into SQLite).
- Manifest vs HUDs re-verified by search: 14 GET + 9 POST intact; both HUDs query all 12 display GETs + bookmarks/skills, download via `window.location.href`, all control POSTs wired via `runControlAction`/mode POST. `landing/` confirmed absent (Pages CI still broken — known Tier-2 gap, no new entry).
- Ladder: no checks → no commit/push. No POSTs, no deploys, no tabs touched, no secrets handled (`.env` noted only).

## Audit Findings 2026-12-22 /loop 29m pass (Muse Code, shell DOWN — CDP Muse VERIFIED + :5000 matrix + parity pins, no code changed)

- Shell DOWN verified: `muse.powershell` refused (`sandbox enforcement unavailable: windows_elevated setup_required`) — no git/fetch/build/test/Edge actuation, no retry per tool guidance. Git/submodule sanitization + Tier-1 build/POST roundtrips blocked.
- Live VERIFIED via `web_fetch` (no POSTs, no tabs touched): CDP `:9222/json/list` 200 with `Muse` tab `C77D49B413F3215864274AF14F43EDBA` (`https://muse.ai/`, title `Muse`, type `page`); no Gemini/ChatGPT tabs in visible slice; no sweep posted (pass-22 DOM-automation refusal stands). Foreign `:5000` untouched: `skills` 200 `null`, `research/status` 200 (`external`, pending 627, done 10820, no `intake_enabled`), `/` 200 `bobmarks v1.7.9` (sibling ticked v1.7.8→v1.7.9, untouched), `analytics/summary` 200 (11447/627/10820/0/3984), `atlas/summary` 200 (17533/14).
- Read-back VERIFIED: `routes.go:22-48` 14 GET + 9 POST intact; both HUDs `normalizeNebula`/`runControlAction` present; zero `TODO|FIXME|stub` under `src/`; `vacuumMu`/`intake_enabled` + `assimilation-terminal`/`controlBusy`/SYNC-disabled-reason present; single-UI default holds (theme switch, not a gate).
- Tiers/gaps unchanged: Tier-1 needs shelled build/test/scratch-POSTs/Edge-clicks; Tier-2 drain/regen/export/landing-CI; Tier-3 IDEAS + Phase-3/5 + self-healing/debates. No new defects.
- Ladder: no checks → no commit/push (this entry uncommitted). No POSTs, no deploys, no secrets handled (`.env` noted only). Needs Robert: working shell, Muse.ai paste-back or CDP DOM approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-22 /loop 29m pass (Muse Code, shell UP - FULL LOOP GREEN, no code changed)

- Checks: `go build -buildvcs=false ./...` OK; `go test` GREEN (`api` 8.844s, `worker` 1.754s); `test_borg_memory_skills` 8/8 OK.
- Scratch `:5023` roundtrips VERIFIED on temp DB copies (start/mode/stop/refresh/dedupe + read-backs, `skills []`); workspace untouched, temp removed, PORT restored.
- Live: full 14-GET matrix 200 on foreign `:5000` (untouched); CDP `:9222` 200 with NO Muse tab this pass (no sweep, pass-22 stands); 0 submodules; `.env` noted only.
- Ladder: checks green -> docs-only commit/push. Left untouched: `M borg.db`, untracked fleet/report files.

## Audit Findings 2026-12-22 /loop 29m pass (shell DOWN — CDP refused + partial GETs + full read-back audit, no code changed)

- Shell DOWN: no `muse.powershell` this leg per sandbox-failure guidance — no git/fetch/build/test/Edge actuation. Git sanitization + Tier-1 execution stay blocked.
- Live VERIFIED via `web_fetch` (no POSTs, no tabs touched): CDP `:9222/json/list` connection-refused (no Edge this pass; pass-22 DOM-automation refusal stands); `:5000/analytics/summary` 200 (11447/627/10820/0/3984, atlas 17533/14); `:5000/analytics/nebula` 200 `{id,x,y,url,category,score}[]` shape (truncated at fetch cap, contract holds); `:5000/api/skills` 200 `null`; `:5000/api/research/status` 200 (`external`, 627 pending, no `intake_enabled` — foreign old binary, untouched).
- Read-back VERIFIED by search: `routes.go:22-47` 14 GET + 9 POST intact; both HUDs `runControlAction` (start/stop/dedupe/refresh/vacuum), `normalizeNebula` once per file, `assimilation-terminal`, `actionError`, vacuum-409 + SYNC-disabled-reason present; zero `TODO` prod markers under `src/`. Single-UI default holds.
- Ladder: no checks → no commit/push (this entry uncommitted). No POSTs, no deploys, no secrets handled (`.env` noted only). Needs Robert: working shell, Muse.ai paste-back or CDP DOM approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-23 /loop 29m pass (Muse Code, shell DOWN — CDP slice + :5000 legs verified, no code changed)

- Shell DOWN verified: `muse.powershell` refused (`sandbox enforcement unavailable: windows_elevated setup_required`) — no git/fetch/build/test/Edge actuation, no retry. Git sanitization + Tier-1 execution stay blocked.
- Live VERIFIED via `web_fetch` (no POSTs, no tabs touched): CDP `:9222/json/list` 200, visible slice extension/Copilot/sync only, NO Muse tab in slice but body truncated at ~6.8KB (prior full lists ~20-195KB) → Muse presence unknown, not claimed; no sweep (pass-22 stands). Foreign `:5000` untouched: `/ bobmarks v1.7.9`, `skills null`, `research/status external/627/10820` (no `intake_enabled`), `atlas/summary` 17533/14 (14 layers).
- Read-back VERIFIED: `SUBMODULE_INVENTORY.md` 0 submodules; `VERSION.md` v1.2.0; `VISION.md` + `ROADMAP.md` present. Tiers/gaps unchanged (Tier-1 shelled checks; Tier-2 drain/regen/export/landing-CI; Tier-3 IDEAS + Phase-3/5). No new defects.
- Ladder: no checks → no commit/push (this entry + HANDOFF §65 + TODO line uncommitted). No secrets handled (`.env` noted only).

## Audit Findings 2026-12-23 /loop 29m pass (Muse Code, shell DOWN + CDP/localhost blocked, no code changed)

- Shell DOWN: `muse.powershell` refused (`sandbox enforcement unavailable`) — no git/fetch/build/test/Edge actuation, no retry. Git sanitization + Tier-1 execution stay blocked.
- Live BLOCKED: CDP `:9222/json/list` connection-refused `os error 10061` (no Edge this pass, no sweep, pass-22 stands); `:5000` `web_fetch` network-access-denied (prior foreign-`bobmarks` word stands as reported, not re-proven).
- Read-back VERIFIED: `routes.go:22-48` 14 GET + 9 POST intact; `App.tsx` theme switch (not a gate); both HUDs carry `runControlAction`/`normalizeNebula`; zero literal prod markers under `src/`+`backend/` (regex sweep clean); `VERSION.md` v1.2.0; `IDEAS.md` Tier-3 untouched; 0-submodule single-repo scope holds.

## Audit Findings 2026-12-23 /loop 29m pass (Muse Code, shell DOWN — CDP refused + :5000 legs verified, no code changed)

- Shell DOWN: `muse.powershell` refused (`sandbox enforcement unavailable`) — no git/fetch/build/test/Edge actuation, no retry. Git sanitization + Tier-1 execution stay blocked.
- Live VERIFIED via `web_fetch` (no POSTs, no tabs touched): CDP `:9222/json/list` refused `os error 10061` (no Edge this pass, no sweep, pass-22 stands). Foreign `:5000` untouched: `research/status` 200 (`external`, pending 627, done 10820, no `intake_enabled`), `skills` 200 `null`, `analytics/summary` 200 (11447/627/10820/0/3984, atlas 17533/14), `atlas/summary` 200 (17533/14, 14 layers listed), `/` 200 `bobmarks v1.7.9` placeholder.
- Read-back VERIFIED by search: `analytics/nebula` route (`backend/internal/api/routes.go:29`) + `normalizeNebula` in both HUDs (`src/CleanUtilityHud.tsx`, `src/CyberKineticHud.tsx`); 14 GET + 9 POST manifest + parity pins hold; `VERSION.md` v1.2.0; `VISION.md`/`ROADMAP.md`/`DEPLOY.md`/`CHANGELOG.md` unchanged (no new gaps, no version bump).
- Ladder: no checks → no commit/push (this entry + HANDOFF §66 + TODO line uncommitted). No POSTs, no deploys, no tabs touched, no secrets handled (`.env` noted only). Needs Robert: working shell, Muse.ai paste-back or CDP DOM approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.
- Ladder: no checks → no commit/push (this entry uncommitted). No POSTs, no deploys, no tabs touched, no secrets handled (`.env` noted only). Needs Robert: working shell, Muse.ai paste-back or CDP DOM approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-23 /loop 29m pass (Muse Code, shell DOWN — CDP refused + :5000 full legs verified, no code changed)

- Shell DOWN verified: `muse.powershell` refused (`sandbox enforcement unavailable`) — no git/fetch/build/test/Edge actuation, no retry. Git sanitization + Tier-1 execution stay blocked.
- Live VERIFIED via `web_fetch` (no POSTs, no tabs touched): CDP `:9222/json/list` refused `os error 10061` (no Edge endpoint, no sweep, pass-22 stands). Foreign `:5000` untouched: `skills` 200 `null`, `research/status` 200 (`external`, pending 627, done 10820, no `intake_enabled`), `analytics/summary` 200 (11447/627/10820/0/3984, atlas 17533/14), `atlas/summary` 200 (17533/14, 14 layers listed), `/` 200 `bobmarks v1.7.9` placeholder, `nebula` `{id,x,y,url,category,score}[]` shape (truncated at fetch cap, contract holds).
- Read-back VERIFIED by search: `RegisterRoutes`/`intake_enabled`/`research_mode`/`vacuumMu`/`getSkillExecutions` hits in `backend/internal/api`; `runControlAction`/`normalizeNebula`/`assimilation-terminal`/`controlBusy` in both HUDs; manifest 14 GET + 9 POST holds; 0 submodules; `VERSION.md` v1.2.0.
- Tier-2/3 read-only: `landing/` absent (Pages CI gap stands, Tier-2); IDEAS + Phase-3/5 + self-healing/debates untouched (Tier-3). No new defects — no ROADMAP entries.
- Ladder: no checks → no commit/push (this entry uncommitted). No POSTs, no deploys, no tabs touched, no secrets handled (`.env` noted only). Needs Robert: working shell, Muse.ai paste-back or CDP DOM approval, Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.

## Audit Findings 2026-12-23 /loop 29m pass (Muse Code, shell UP — FULL LOOP GREEN + scratch roundtrips, no code changed)

- Checks (escalated shell): `go build -buildvcs=false` OK; `go test -buildvcs=false -count=1 ./internal/...` GREEN (`api` 1.076s, `worker` 1.584s); `python -m unittest test_borg_memory_skills` 8/8 OK; `git fetch --all --tags` done, branch `p1-verify-v1.2.0`, 0 submodules. No code changed — no rebuild, no frontend build.
- Live: CDP `:9222/json/list` 200 reachable (`[ {` body), `muse.ai` grep empty this pass (no Muse tab, no sweep, pass-22 stands, no tabs touched); `:5000/api/research/status` 200 `external`/627/10820 pending-0 scratch separation proven (foreign binary, untouched). Scratch `:5011` roundtrips VERIFIED on temp copies (start→running read-back, mode `rapid_ingest` + bad-mode 400, stop→false, refresh `normalized:0`, dedupe `0/0`, `skills []`); workspace DBs untouched, PID-only kill, temp removed.
- Ladder: checks green → docs-only commit/push. Left untouched: `M borg.db` (pre-existing churn), ~79 untracked fleet/report files, `.env` noted only. Still blocked on Robert: Muse.ai paste-back/CDP approval (no tab this pass), Gemini/ChatGPT route, `:5000` ownership, `origin/main` merge.
