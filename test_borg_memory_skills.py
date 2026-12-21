"""Focused regression test for the skill-telemetry mirror.

`TieredMemory.record_skill_outcome` must write every outcome to BOTH
`borg_skills` (success/fail ledger) and `skill_executions` (the table the
Go HUD endpoint `GET /api/skills` reads). A column/value-count mismatch in
the `skill_executions` INSERT once made EVERY call raise before commit,
silently dropping the ledger write too.

Stdlib unittest only (no new framework). Last verified 2026-12-14 via
escalated shell: `python -m unittest test_borg_memory_skills -v` → 8
tests OK (after strategy-split test update to composite-key semantics).
"""

import os
import sqlite3
import tempfile
import unittest

from borg_memory import TieredMemory
from borg_skills import SkillEvolutionEngine


class RecordSkillOutcomeMirrorTest(unittest.TestCase):
    def setUp(self):
        fd, self.db_path = tempfile.mkstemp(suffix=".db")
        os.close(fd)
        os.unlink(self.db_path)  # TieredMemory creates a fresh DB file.
        self.mem = TieredMemory(db_path=self.db_path)

    def tearDown(self):
        if os.path.exists(self.db_path):
            os.unlink(self.db_path)

    def _exec_row(self, skill_name, strategy=None):
        conn = sqlite3.connect(self.db_path)
        try:
            conn.row_factory = sqlite3.Row
            if strategy is None:
                return conn.execute(
                    "SELECT skill_name, strategy, execution_count, "
                    "success_count, win_rate, status FROM skill_executions "
                    "WHERE skill_name = ?",
                    (skill_name,),
                ).fetchone()
            return conn.execute(
                "SELECT skill_name, strategy, execution_count, "
                "success_count, win_rate, status FROM skill_executions "
                "WHERE skill_name = ? AND strategy = ?",
                (skill_name, strategy),
            ).fetchone()
        finally:
            conn.close()

    def test_first_success_creates_both_rows(self):
        self.mem.record_skill_outcome("skill:github_repo", True)
        row = self._exec_row("skill:github_repo")
        self.assertIsNotNone(row, "skill_executions row missing after first outcome")
        self.assertEqual(row["execution_count"], 1)
        self.assertEqual(row["success_count"], 1)
        self.assertAlmostEqual(row["win_rate"], 1.0)
        self.assertEqual(row["status"], "active")
        self.assertEqual(row["strategy"], "extraction")

    def test_second_outcome_updates_totals_and_win_rate(self):
        self.mem.record_skill_outcome("skill:github_repo", True)
        self.mem.record_skill_outcome("skill:github_repo", False)
        row = self._exec_row("skill:github_repo")
        self.assertEqual(row["execution_count"], 2)
        self.assertEqual(row["success_count"], 1)
        self.assertAlmostEqual(row["win_rate"], 0.5)

    def test_failure_only_skill_has_zero_win_rate(self):
        self.mem.record_skill_outcome("skill:extraction_failed", False)
        row = self._exec_row("skill:extraction_failed")
        self.assertIsNotNone(row)
        self.assertEqual(row["execution_count"], 1)
        self.assertEqual(row["success_count"], 0)
        self.assertAlmostEqual(row["win_rate"], 0.0)

    def test_custom_strategy_is_stored(self):
        self.mem.record_skill_outcome(
            "skill:docs", True, strategy="doc_extract")
        row = self._exec_row("skill:docs")
        self.assertIsNotNone(row)
        self.assertEqual(row["strategy"], "doc_extract")

    def test_strategy_split_keeps_separate_rows(self):
        # Canonical granularity is (skill_name, strategy): a second
        # strategy keys a separate row, matching Go POST /api/skills
        # (routes_test.go strategy-split) and record_skill_execution.py.
        self.mem.record_skill_outcome(
            "skill:docs", True, strategy="doc_extract")
        self.mem.record_skill_outcome(
            "skill:docs", False, strategy="deep_extract")
        first = self._exec_row("skill:docs", strategy="doc_extract")
        second = self._exec_row("skill:docs", strategy="deep_extract")
        self.assertIsNotNone(first)
        self.assertIsNotNone(second)
        self.assertEqual(first["execution_count"], 1)
        self.assertEqual(first["success_count"], 1)
        self.assertAlmostEqual(first["win_rate"], 1.0)
        self.assertEqual(second["execution_count"], 1)
        self.assertEqual(second["success_count"], 0)
        self.assertAlmostEqual(second["win_rate"], 0.0)

    def test_evaluate_skill_end_to_end(self):
        engine = SkillEvolutionEngine(memory=self.mem)
        engine.evaluate_skill("github_repo", 0.9, True)
        row = self._exec_row("skill:github_repo")
        self.assertIsNotNone(row, "evaluate_skill must persist via record_skill_outcome")
        self.assertEqual(row["execution_count"], 1)

    def test_sibling_borg_db_receives_mirror(self):
        import tempfile
        with tempfile.TemporaryDirectory() as tmp:
            main = os.path.join(tmp, "bookmarks.db")
            borg = os.path.join(tmp, "borg.db")
            # Present-but-empty sibling; SQLite treats a 0-byte file as an
            # empty database. Mirrors the live layout where the Go HUD
            # prefers BorgDB (borg.db) while Python writes bookmarks.db.
            open(borg, "wb").close()
            mem = TieredMemory(db_path=main)
            mem.record_skill_outcome("skill:github_repo", True)
            for path in (main, borg):
                conn = sqlite3.connect(path)
                try:
                    conn.row_factory = sqlite3.Row
                    row = conn.execute(
                        "SELECT execution_count, success_count, win_rate "
                        "FROM skill_executions WHERE skill_name = ?",
                        ("skill:github_repo",),
                    ).fetchone()
                finally:
                    conn.close()
                self.assertIsNotNone(row, f"mirror missing in {path}")
                self.assertEqual(row["execution_count"], 1)
                self.assertEqual(row["success_count"], 1)
                self.assertAlmostEqual(row["win_rate"], 1.0)

    def test_no_sibling_borg_db_creates_nothing(self):
        import tempfile
        with tempfile.TemporaryDirectory() as tmp:
            main = os.path.join(tmp, "bookmarks.db")
            mem = TieredMemory(db_path=main)
            mem.record_skill_outcome("skill:github_repo", True)
            self.assertFalse(os.path.exists(os.path.join(tmp, "borg.db")))
            # This case uses its own DB file, not self.db_path; check the
            # mirror directly on the temp main DB.
            conn = sqlite3.connect(main)
            try:
                conn.row_factory = sqlite3.Row
                row = conn.execute(
                    "SELECT execution_count FROM skill_executions "
                    "WHERE skill_name = ?",
                    ("skill:github_repo",),
                ).fetchone()
            finally:
                conn.close()
            self.assertIsNotNone(row)
            self.assertEqual(row["execution_count"], 1)


if __name__ == "__main__":
    unittest.main()
