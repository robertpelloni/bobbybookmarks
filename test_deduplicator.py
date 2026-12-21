"""Regression tests for deduplicator.normalize_url tracking-param handling.

Locks in the queue-2 drain-prep work: Reddit app-share links in
`incoming_resources.txt` carry `?utm_source=app_first_navigation&mweb_loid=...`
— `utm_source` was already stripped by the `utm_*` wildcard but `mweb_loid`
fell into the "unknown" bucket and was KEPT, so the same thread shared from
different app sessions survived as false-distinct URLs. `mweb_loid` (plus
`rdt_cid`, `_gl`) is now in TRACKING_PARAMS.

Stdlib unittest only (deduplicator imports just re + urllib.parse).
NOT RUN this cycle — shell is down, so run
`python -m unittest test_deduplicator -v` once the runner is back.
"""

import unittest

from deduplicator import TRACKING_PARAMS, deduplicate_bookmarks, normalize_url


class NormalizeTrackingParamsTest(unittest.TestCase):
    def test_reddit_app_share_params_stripped(self):
        url = (
            "https://www.reddit.com/r/foo/comments/abc/thread/"
            "?utm_source=app_first_navigation&mweb_loid=t2_12929a"
        )
        self.assertEqual(
            normalize_url(url),
            "https://www.reddit.com/r/foo/comments/abc/thread",
        )

    def test_reddit_click_id_stripped(self):
        url = "https://www.reddit.com/r/foo/comments/abc/x/?rdt_cid=aaa123&utm_source=reddit"
        self.assertEqual(
            normalize_url(url),
            "https://www.reddit.com/r/foo/comments/abc/x",
        )

    def test_same_thread_different_mweb_loid_collapses(self):
        a = normalize_url("https://www.reddit.com/r/f/comments/1/x/?mweb_loid=t2_111")
        b = normalize_url("https://www.reddit.com/r/f/comments/1/x/?mweb_loid=t2_222")
        self.assertEqual(a, b)

    def test_meaningful_params_kept(self):
        self.assertEqual(
            normalize_url("https://www.youtube.com/watch?v=dQw4w9WgXcQ&utm_source=share"),
            "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
        )
        self.assertEqual(
            normalize_url("https://example.com/search?q=agents&fbclid=xyz"),
            "https://example.com/search?q=agents",
        )

    def test_trailing_slash_variants_collapse(self):
        self.assertEqual(
            normalize_url("https://example.com/ABC/"),
            normalize_url("https://example.com/abc"),
        )

    def test_fragment_removed(self):
        self.assertEqual(
            normalize_url("https://example.com/page#section"),
            "https://example.com/page",
        )

    def test_unknown_params_kept(self):
        # Documents current behavior: unknown params survive (only
        # tracking + blank-valued params are stripped). Changing this
        # is a deliberate product decision, not a cleanup.
        self.assertEqual(
            normalize_url("https://example.com/page?foo=bar&utm_source=x"),
            "https://example.com/page?foo=bar",
        )

    def test_blank_valued_params_dropped(self):
        self.assertEqual(
            normalize_url("https://example.com/page?foo=&bar=1"),
            "https://example.com/page?bar=1",
        )

    def test_tracking_set_contains_app_params(self):
        for param in ("mweb_loid", "rdt_cid", "_gl"):
            self.assertIn(param, TRACKING_PARAMS)


class DeduplicateBookmarksTest(unittest.TestCase):
    def test_first_occurrence_wins(self):
        bookmarks = [
            {"url": "https://www.reddit.com/r/f/comments/1/x/?mweb_loid=t2_111"},
            {"url": "https://www.reddit.com/r/f/comments/1/x/?mweb_loid=t2_222"},
            {"url": "https://example.com/other"},
        ]
        unique, duplicates = deduplicate_bookmarks(bookmarks)
        self.assertEqual(len(unique), 2)
        self.assertEqual(len(duplicates), 1)
        self.assertIn("normalized_url", unique[0])


if __name__ == "__main__":
    unittest.main()
