package main

import (
	"fmt"
	"sync/atomic"
)

// nativeStats mirrors the stats dict in _research_worker_v3.py (lines
// ~119-124) for the counters the native Go intake path can produce. The
// Python keys map onto the native sequence as follows:
//
//	Skipped     guard-skip in observeQueued (never fetched) plus fetch
//	            returning no content: Python has no metadata-only fallback
//	            here, so both land where Python reports "Skipped (no
//	            content)". Python's metadata_only/new_ingested keys have no
//	            native counterpart (no atlas writes, no metadata fallback).
//	Fetched     fetchIntakeContent returned a body (Python fetched).
//	LLMCalls    one per model attempt in callIntakeLLM (Python llm_calls).
//	LLMFailures callIntakeLLM exhausted every model (Python llm_failures).
//	Failed      LLM, parse, or store failure (Python "Failed (LLM/parse)"
//	            plus store errors, which Python counts at its own layer).
//	Rejected    garbage gate (Python rejected).
//	Accepted    enrichment stored to the bookmarks row (Python accepted;
//	            the features_enriched/desc_enriched split lives only on
//	            atlas.db entries, which the native path never writes).
//
// The worker loop is single-goroutine, but the counters use atomics so
// hermetic tests and any future poller read a consistent snapshot.
type nativeStatsT struct {
	Accepted    int64
	Rejected    int64
	Failed      int64
	Skipped     int64
	Fetched     int64
	LLMCalls    int64
	LLMFailures int64
}

var nativeStats nativeStatsT

func noteNativeSkipped()    { atomic.AddInt64(&nativeStats.Skipped, 1) }
func noteNativeFetched()    { atomic.AddInt64(&nativeStats.Fetched, 1) }
func noteNativeLLMCall()    { atomic.AddInt64(&nativeStats.LLMCalls, 1) }
func noteNativeLLMFailure() { atomic.AddInt64(&nativeStats.LLMFailures, 1) }
func noteNativeAccepted()   { atomic.AddInt64(&nativeStats.Accepted, 1) }
func noteNativeRejected()   { atomic.AddInt64(&nativeStats.Rejected, 1) }
func noteNativeFailed()     { atomic.AddInt64(&nativeStats.Failed, 1) }

// snapshotNativeStats loads a consistent copy of the counters.
func snapshotNativeStats() nativeStatsT {
	return nativeStatsT{
		Accepted:    atomic.LoadInt64(&nativeStats.Accepted),
		Rejected:    atomic.LoadInt64(&nativeStats.Rejected),
		Failed:      atomic.LoadInt64(&nativeStats.Failed),
		Skipped:     atomic.LoadInt64(&nativeStats.Skipped),
		Fetched:     atomic.LoadInt64(&nativeStats.Fetched),
		LLMCalls:    atomic.LoadInt64(&nativeStats.LLMCalls),
		LLMFailures: atomic.LoadInt64(&nativeStats.LLMFailures),
	}
}

// resetNativeStats zeroes the counters. Tests only: the worker loop never
// resets, mirroring the Python stats dict that accumulates per run.
func resetNativeStats() {
	atomic.StoreInt64(&nativeStats.Accepted, 0)
	atomic.StoreInt64(&nativeStats.Rejected, 0)
	atomic.StoreInt64(&nativeStats.Failed, 0)
	atomic.StoreInt64(&nativeStats.Skipped, 0)
	atomic.StoreInt64(&nativeStats.Fetched, 0)
	atomic.StoreInt64(&nativeStats.LLMCalls, 0)
	atomic.StoreInt64(&nativeStats.LLMFailures, 0)
}

// summary renders one log line in the order of the Python end-of-run
// summary (_research_worker_v3.py log lines), minus the keys with no
// native counterpart.
func (s nativeStatsT) summary() string {
	return fmt.Sprintf(
		"accepted=%d rejected=%d failed=%d skipped=%d fetched=%d llm_calls=%d llm_failures=%d",
		s.Accepted, s.Rejected, s.Failed, s.Skipped, s.Fetched, s.LLMCalls, s.LLMFailures,
	)
}
