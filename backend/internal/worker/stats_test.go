package main

import (
	"net/http"
	"strings"
	"testing"
)

// The summary line follows the Python end-of-run summary order
// (_research_worker_v3.py log lines), minus keys with no native counterpart.
func TestNativeStatsSummaryFormat(t *testing.T) {
	resetNativeStats()
	noteNativeAccepted()
	noteNativeRejected()
	noteNativeFailed()
	noteNativeSkipped()
	noteNativeFetched()
	noteNativeLLMCall()
	noteNativeLLMCall()
	noteNativeLLMFailure()
	got := snapshotNativeStats().summary()
	want := "accepted=1 rejected=1 failed=1 skipped=1 fetched=1 llm_calls=2 llm_failures=1"
	if got != want {
		t.Fatalf("summary = %q, want %q", got, want)
	}
	resetNativeStats()
	if got := snapshotNativeStats().summary(); !strings.Contains(got, "accepted=0") {
		t.Fatalf("summary after reset = %q, want all-zero counters", got)
	}
}

// A total LLM failure bumps one call per attempted model plus one failure:
// the fast table holds two models, mirroring stats['llm_calls'] += 1 per
// attempt and stats['llm_failures'] += 1 in Python call_llm.
func TestCallIntakeLLMRecordsStatsOnTotalFailure(t *testing.T) {
	resetNativeStats()
	var hits int
	srv := stubIntakeServer(t, &hits, func(model string) (int, string) {
		return http.StatusInternalServerError, ""
	})
	defer srv.Close()
	withIntakeURL(t, srv.URL)

	if _, _, ok := callIntakeLLM("test prompt", false); ok {
		t.Fatal("callIntakeLLM = ok, want failure on 500s")
	}
	snap := snapshotNativeStats()
	if snap.LLMCalls != int64(len(intakeFastModels)) {
		t.Errorf("LLMCalls = %d, want one per attempted model (%d)", snap.LLMCalls, len(intakeFastModels))
	}
	if snap.LLMFailures != 1 {
		t.Errorf("LLMFailures = %d, want 1", snap.LLMFailures)
	}
}

// A first-model success records exactly one call and no failure.
func TestCallIntakeLLMRecordsStatsOnSuccess(t *testing.T) {
	resetNativeStats()
	var hits int
	srv := stubIntakeServer(t, &hits, func(model string) (int, string) {
		return http.StatusOK, longContent(model)
	})
	defer srv.Close()
	withIntakeURL(t, srv.URL)

	if _, _, ok := callIntakeLLM("test prompt", false); !ok {
		t.Fatal("callIntakeLLM = not ok, want ok on 200 with long content")
	}
	snap := snapshotNativeStats()
	if snap.LLMCalls != 1 {
		t.Errorf("LLMCalls = %d, want 1", snap.LLMCalls)
	}
	if snap.LLMFailures != 0 {
		t.Errorf("LLMFailures = %d, want 0", snap.LLMFailures)
	}
}

// Each native-path terminal outcome records its Python-mapped counter.
// The stubbed LLM bypasses callIntakeLLM, so LLMCalls stays 0 here; the
// LLM-counter path is pinned by the callIntakeLLM tests above.
func TestProcessNextNativeStatsOutcomes(t *testing.T) {
	t.Setenv("BOBBYBOOKMARKS_NATIVE_INTAKE", "1")

	cases := []struct {
		name    string
		url     string
		fetchOK bool
		llmRaw  string
		llmOK   bool
		want    nativeStatsT
	}{
		{
			name: "guard skip",
			url:  "http://10.0.0.5/page",
			want: nativeStatsT{Skipped: 1},
		},
		{
			name:    "fetch failure skips",
			url:     "https://example.com/gone",
			fetchOK: false,
			want:    nativeStatsT{Skipped: 1},
		},
		{
			name:    "llm failure fails",
			url:     "https://example.com/tool",
			fetchOK: true,
			llmOK:   false,
			want:    nativeStatsT{Fetched: 1, Failed: 1},
		},
		{
			name:    "garbage rejects",
			url:     "https://example.com/tool",
			fetchOK: true,
			llmRaw:  `{"CATEGORY":"Coding Tools & IDEs","SHORT_DESCRIPTION":"n/a","LONG_DESCRIPTION":"tool for code","MAIN_FEATURES":"search","INNOVATION_SCORE":8,"TAGS":"search"}`,
			llmOK:   true,
			want:    nativeStatsT{Fetched: 1, Rejected: 1},
		},
		{
			name:    "enrich success accepts",
			url:     "https://example.com/tool",
			fetchOK: true,
			llmRaw:  nativeEnrichStubJSON,
			llmOK:   true,
			want:    nativeStatsT{Fetched: 1, Accepted: 1},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetNativeStats()
			setupProcessNextDBWithURL(t, false, tc.url)
			var fetched string
			if tc.name == "guard skip" {
				stubNativeFetch(t, nativeFetchStubHTML, true, &fetched)
			} else {
				stubNativeFetch(t, nativeFetchStubHTML, tc.fetchOK, &fetched)
			}
			stubNativeLLM(t, tc.llmRaw, "test-model", tc.llmOK, nil)
			processNext()
			if tc.name == "guard skip" && fetched != "" {
				t.Fatalf("guard-skipped URL reached fetch: %s", fetched)
			}
			if got := snapshotNativeStats(); got != tc.want {
				t.Fatalf("stats = %+v, want %+v", got, tc.want)
			}
		})
	}
}
