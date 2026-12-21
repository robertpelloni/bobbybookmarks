#!/usr/bin/env python3
"""
Order-preserving queue hygiene for intake URL files.

Removes exact-duplicate lines (keeping first occurrence) and skips
bare feed / ad / search / browser-internal noise roots BEFORE running
`deep_research.py`, so the worker never spends LLM calls on them.

Accuracy note: the worker already absorbs exact dups pre-LLM via
`seen_in_batch` + `existing_urls`, so file dedupe saves scan work,
not LLM quota. The noise-root skip is the part that saves LLM calls.

Default is dry-run (report only, no writes). Pass --apply to back up
each file to `<name>.pre-dedupe-<timestamp>.bak` and rewrite it.

Usage:
    python scripts/dedupe_queues.py
    python scripts/dedupe_queues.py --apply
    python scripts/dedupe_queues.py --apply incoming_resources.txt
"""

import argparse
import sys
from datetime import datetime
from pathlib import Path
from urllib.parse import urlparse

ROOT_DIR = Path(__file__).resolve().parent.parent
DEFAULT_FILES = [
    ROOT_DIR / "incoming_resources.txt",
    ROOT_DIR / "_new_to_process.txt",
    ROOT_DIR / "reprocess_queue.txt",
]

# Bare feed roots: skip ONLY the exact bare domain/feed path, never a
# full thread or item URL under it (those stay queued for research).
BARE_ROOTS = {
    ("reddit.com", "/"),
    ("news.ycombinator.com", "/news"),
    ("news.ycombinator.com", "/newest"),
    ("hypernexus.site", "/"),
    ("tormentnexus.site", "/"),
    ("robertpelloni.com", "/"),
    ("facebook.com", "/"),
    ("facebook.com", ""),
    ("google.com", "/search"),
}

# Substring signals that are never research intake regardless of path.
# 2026-12-16: wp-admin/wp-login (auth-only admin), youtube /results
# (search page -- /watch video URLs still kept), instagram.com
# (login-walled), suno.com/discover (discovery feed -- /song/ kept).
ALWAYS_SKIP_SUBSTRINGS = (
    "temu.com",
    "wordle",
    "edge://newtab",
    "wp-admin",
    "wp-login",
    "youtube.com/results",
    "instagram.com",
    "suno.com/discover",
)


def is_noise(url: str) -> bool:
    lowered = url.strip().lower()
    for marker in ALWAYS_SKIP_SUBSTRINGS:
        if marker in lowered:
            return True
    try:
        parsed = urlparse(lowered if "://" in lowered else "https://" + lowered)
    except ValueError:
        return False
    host = (parsed.hostname or "").removeprefix("www.")
    path = parsed.path.rstrip("/") or "/"
    if (host, path) in BARE_ROOTS:
        return True
    return (host, parsed.path) in BARE_ROOTS


def clean_lines(lines):
    """Return (kept, dup_count, noise_count, noise_samples)."""
    seen = set()
    kept = []
    dup_count = 0
    noise_count = 0
    noise_samples = []
    for raw in lines:
        line = raw.strip()
        if not line:
            continue
        if line in seen:
            dup_count += 1
            continue
        seen.add(line)
        if is_noise(line):
            noise_count += 1
            if len(noise_samples) < 5:
                noise_samples.append(line)
            continue
        kept.append(line)
    return kept, dup_count, noise_count, noise_samples


def process_file(path: Path, apply: bool):
    raw = path.read_bytes().decode("utf-8-sig")
    uses_crlf = "\r\n" in raw
    lines = raw.splitlines()
    kept, dups, noise, samples = clean_lines(lines)
    removed = dups + noise
    print(f"{path.name}: {len(lines)} lines -> {len(kept)} kept "
          f"({dups} exact-dups, {noise} noise skipped)")
    for sample in samples:
        print(f"  skip: {sample[:100]}")
    if apply and removed:
        stamp = datetime.now().strftime("%Y%m%d-%H%M%S")
        backup = path.with_suffix(f".txt.pre-dedupe-{stamp}.bak")
        backup.write_bytes(path.read_bytes())
        newline = "\r\n" if uses_crlf else "\n"
        path.write_text(newline.join(kept) + (newline if kept else ""),
                        encoding="utf-8", newline="")
        print(f"  applied, backup: {backup.name}")
    elif apply:
        print("  applied: nothing to remove, file untouched (no backup).")
    else:
        print("  dry-run: no writes (pass --apply to rewrite).")
    return removed


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--apply", action="store_true",
                        help="Back up and rewrite the queue files.")
    parser.add_argument("files", nargs="*",
                        help="Queue files (default: the three intake queues).")
    args = parser.parse_args(argv)
    targets = [Path(f) for f in args.files] if args.files else DEFAULT_FILES
    total_removed = 0
    for target in targets:
        if not target.exists():
            print(f"{target.name}: missing, skipped.")
            continue
        total_removed += process_file(target, args.apply)
    print(f"total removable lines: {total_removed}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
