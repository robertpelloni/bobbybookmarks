#!/usr/bin/env python3
"""Regression tests for deduplicator.normalize_url + deduplicate_bookmarks.

Stdlib unittest only, no network, no DB. Covers the queue-2 intake
contract used by deep_research.py and _research_worker_v3.py:
tracking-param stripping (incl. Reddit mweb_loid), trailing-slash /
fragment collapse, meaningful-param preservation, and crash-safety on
malformed queue lines.

Run: python -m unittest test_deduplicator_normalize -v
"""
import unittest

from deduplicator import deduplicate_bookmarks, normalize_url


class TestNormalizeTrackingParams(unittest.TestCase):
    def test_mweb_loid_variants_collapse(self):
        a = "https://www.reddit.com/r/test/comments/abc123/thread/?utm_source=app_first_navigation&mweb_loid=t2_111"
        b = "https://www.reddit.com/r/test/comments/abc123/thread/?utm_source=app_first_navigation&mweb_loid=t2_222"
        na, nb = normalize_url(a), normalize_url(b)
        self.assertEqual(na, nb)
        self.assertNotIn("mweb_loid", na)
        self.assertNotIn("utm_source", na)

    def test_utm_wildcard_stripped(self):
        url = "https://example.com/docs/page?utm_source=reddit&utm_medium=social&utm_campaign=x"
        norm = normalize_url(url)
        self.assertNotIn("utm_", norm)
        self.assertEqual(norm, normalize_url("https://example.com/docs/page"))

    def test_rdt_cid_and_fbclid_stripped(self):
        url = "https://example.com/article?rdt_cid=abc123&utm_source=reddit&fbclid=xyz"
        self.assertEqual(normalize_url(url), normalize_url("https://example.com/article"))

    def test_trailing_slash_collapses(self):
        self.assertEqual(
            normalize_url("https://example.com/foo/"),
            normalize_url("https://example.com/foo"),
        )

    def test_fragment_removed(self):
        self.assertEqual(
            normalize_url("https://example.com/foo#section"),
            normalize_url("https://example.com/foo"),
        )

    def test_meaningful_youtube_v_kept(self):
        norm = normalize_url("https://www.youtube.com/watch?v=dQw4w9WgXcQ&utm_source=foo")
        self.assertIn("v=dQw4w9WgXcQ", norm)
        self.assertNotIn("utm_source", norm)

    def test_unknown_params_preserved(self):
        norm = normalize_url("https://example.com/search?foo=bar&utm_source=x")
        self.assertIn("foo=bar", norm)
        self.assertNotIn("utm_source", norm)


class TestDeduplicateBookmarks(unittest.TestCase):
    def test_tracking_variants_collapse_to_first(self):
        items = [
            {"url": "https://www.reddit.com/r/test/comments/abc/thread/"},
            {"url": "https://www.reddit.com/r/test/comments/abc/thread/?utm_source=app_first_navigation&mweb_loid=t2_999"},
            {"url": "https://www.reddit.com/r/test/comments/abc/thread/#top"},
        ]
        unique, dups = deduplicate_bookmarks(items)
        self.assertEqual(len(unique), 1)
        self.assertEqual(len(dups), 2)
        self.assertEqual(unique[0]["url"], "https://www.reddit.com/r/test/comments/abc/thread/")

    def test_distinct_urls_stay_distinct(self):
        items = [{"url": "https://example.com/a"}, {"url": "https://example.com/b"}]
        unique, dups = deduplicate_bookmarks(items)
        self.assertEqual(len(unique), 2)
        self.assertEqual(len(dups), 0)


class TestCrashSafety(unittest.TestCase):
    def test_malformed_inputs_do_not_raise(self):
        for bad in ["", "   ", None, "not a url [[[", "https://example.com:abc/", "http://"]:
            try:
                out = normalize_url(bad)
            except Exception as exc:  # noqa: BLE001 - the point is no raise
                self.fail(f"normalize_url({bad!r}) raised {exc!r}")
            self.assertIsInstance(out, str)


if __name__ == "__main__":
    unittest.main()
