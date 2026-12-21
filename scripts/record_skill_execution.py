#!/usr/bin/env python3
"""
Record one Phase 2 Skill Engine execution outcome into skill_executions.

Prefers the live Go API write path (POST /api/skills, added 2026-12-13);
falls back to a direct SQLite upsert in borg.db when the API is unreachable.
Win-rate math mirrors backend/internal/api/routes.go::recordSkillExecution.

Usage:
    python scripts/record_skill_execution.py <skill_name> <strategy> --success
    python scripts/record_skill_execution.py <skill_name> <strategy> --failure --status retired
    python scripts/record_skill_execution.py <skill_name> <strategy> --success --api-url http://localhost:5000
"""

import argparse
import json
import sqlite3
import sys
import urllib.request
import urllib.error
from pathlib import Path
from typing import List, Optional

ROOT_DIR = Path(__file__).resolve().parent.parent
DEFAULT_API_URL = "http://localhost:5000"
DEFAULT_DB_PATH = ROOT_DIR / "borg.db"


def post_via_api(api_url: str, skill_name: str, strategy: str, success: bool, status: Optional[str]) -> dict:
    payload: dict = {"skill_name": skill_name, "strategy": strategy, "success": success}
    if status:
        payload["status"] = status
    req = urllib.request.Request(
        api_url.rstrip("/") + "/api/skills",
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        return json.loads(resp.read().decode("utf-8"))


def upsert_direct(db_path: Path, skill_name: str, strategy: str, success: bool, status: Optional[str]) -> dict:
    conn = sqlite3.connect(db_path)
    conn.row_factory = sqlite3.Row
    try:
        cur = conn.cursor()
        cur.execute(
            "CREATE TABLE IF NOT EXISTS skill_executions ("
            " id INTEGER PRIMARY KEY AUTOINCREMENT,"
            " skill_name TEXT NOT NULL,"
            " strategy TEXT NOT NULL,"
            " execution_count INTEGER DEFAULT 0,"
            " success_count INTEGER DEFAULT 0,"
            " win_rate REAL DEFAULT 0.0,"
            " status TEXT DEFAULT 'active')",
        )
        cur.execute(
            "SELECT id, skill_name, strategy, execution_count, success_count, win_rate, status"
            " FROM skill_executions WHERE skill_name = ? AND strategy = ? LIMIT 1",
            (skill_name, strategy),
        )
        row = cur.fetchone()
        if row is None:
            execution_count = 1
            success_count = 1 if success else 0
            win_rate = 1.0 if success else 0.0
            cur.execute(
                "INSERT INTO skill_executions"
                " (skill_name, strategy, execution_count, success_count, win_rate, status)"
                " VALUES (?, ?, ?, ?, ?, ?)",
                (skill_name, strategy, execution_count, success_count, win_rate, status or "active"),
            )
            skill_id = cur.lastrowid
            stored_status = status or "active"
        else:
            execution_count = (row["execution_count"] or 0) + 1
            success_count = (row["success_count"] or 0) + (1 if success else 0)
            win_rate = success_count / execution_count if execution_count else 0.0
            stored_status = status if status else row["status"]
            cur.execute(
                "UPDATE skill_executions SET execution_count = ?, success_count = ?,"
                " win_rate = ?, status = ? WHERE id = ?",
                (execution_count, success_count, win_rate, stored_status, row["id"]),
            )
            skill_id = row["id"]
        conn.commit()
    finally:
        conn.close()
    return {
        "id": skill_id,
        "skill_name": skill_name,
        "strategy": strategy,
        "execution_count": execution_count,
        "success_count": success_count,
        "win_rate": win_rate,
        "status": stored_status,
    }


def main(argv: Optional[List[str]] = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("skill_name", help="Skill identifier, e.g. github_repo")
    parser.add_argument("strategy", help="Strategy identifier, e.g. ast_readme_extract")
    outcome = parser.add_mutually_exclusive_group(required=True)
    outcome.add_argument("--success", action="store_true", help="Record a successful execution")
    outcome.add_argument("--failure", action="store_true", help="Record a failed execution")
    parser.add_argument("--status", default=None, help="Explicit status override (default: keep existing)")
    parser.add_argument("--api-url", default=DEFAULT_API_URL, help="Go API base URL (default: %(default)s)")
    parser.add_argument("--db-path", type=Path, default=DEFAULT_DB_PATH,
                        help="Direct-sqlite fallback path (default: %(default)s)")
    parser.add_argument("--no-fallback", action="store_true",
                        help="Fail instead of falling back to direct SQLite when the API is unreachable")
    args = parser.parse_args(argv)

    skill_name = args.skill_name.strip()
    strategy = args.strategy.strip()
    if not skill_name or not strategy:
        parser.error("skill_name and strategy must be non-empty")
    success = bool(args.success)

    try:
        result = post_via_api(args.api_url, skill_name, strategy, success, args.status)
        print(json.dumps({"via": "api", **result}))
        return 0
    except (urllib.error.URLError, OSError, ValueError) as exc:
        if args.no_fallback:
            print(f"API write failed and --no-fallback set: {exc}", file=sys.stderr)
            return 1
        print(f"API unreachable ({exc}); falling back to direct sqlite write.", file=sys.stderr)

    try:
        result = upsert_direct(args.db_path, skill_name, strategy, success, args.status)
    except sqlite3.Error as exc:
        print(f"Direct sqlite write failed: {exc}", file=sys.stderr)
        return 1
    print(json.dumps({"via": "sqlite", **result}))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
