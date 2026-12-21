package main

import (
	"strings"
	"testing"
)

// Ports the Python intake-guard contract (_research_worker_v3.py,
// deep_research.py): loopback/LAN/spam never enter the fetch/LLM queue,
// ordinary public URLs pass.
func TestShouldSkipIntakeURL(t *testing.T) {
	cases := []struct {
		name string
		url  string
		skip bool
		want string
	}{
		{"empty", "", true, "empty_host"},
		{"whitespace", "   ", true, "empty_host"},
		{"no_host", "not a url", true, "empty_host"},
		{"localhost", "http://localhost:1234/v1/chat/completions", true, "local_host:localhost"},
		{"loopback_127", "http://127.0.0.1:5000/api/skills", true, "local_host:127.0.0.1"},
		{"loopback_127_subnet", "http://127.53.0.1/", true, "local_host:127.53.0.1"},
		{"ipv6_loopback", "http://[::1]/", true, "local_host:::1"},
		{"unspecified", "http://0.0.0.0:5000/", true, "local_host:0.0.0.0"},
		{"dot_local", "http://printer.local/", true, "local_host:printer.local"},
		{"private_10", "http://10.0.0.5/page", true, "private_host:10.0.0.5"},
		{"private_192", "http://192.168.1.10/", true, "private_host:192.168.1.10"},
		{"private_172_16", "http://172.16.0.9/", true, "private_host:172.16.0.9"},
		{"private_172_31", "http://172.31.255.1/", true, "private_host:172.31.255.1"},
		{"public_172_15_not_private", "http://172.15.0.1/", false, ""},
		{"public_172_32_not_private", "http://172.32.0.1/", false, ""},
		{"spam_temu", "https://www.temu.com/goods.html", true, "spam:temu.com"},
		{"spam_subdomain", "https://shop.vaporesso.com/x", true, "spam:vaporesso.com"},
		{"public_pass", "https://github.com/robert/example", false, ""},
		{"public_pass_http", "http://example.com/research", false, ""},
		{"case_insensitive_host", "http://LOCALHOST:5000/", true, "local_host:localhost"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			skip, reason := shouldSkipIntakeURL(tc.url)
			if skip != tc.skip {
				t.Fatalf("shouldSkipIntakeURL(%q) skip=%v, want %v (reason %q)", tc.url, skip, tc.skip, reason)
			}
			if tc.skip && reason != tc.want {
				t.Fatalf("shouldSkipIntakeURL(%q) reason=%q, want %q", tc.url, reason, tc.want)
			}
			if !tc.skip && reason != "" {
				t.Fatalf("shouldSkipIntakeURL(%q) reason=%q, want empty", tc.url, reason)
			}
		})
	}
}

// The reason prefix is load-bearing: callers log/route on it, so a spot
// check pins the taxonomy rather than just the boolean.
func TestShouldSkipIntakeURLReasonTaxonomy(t *testing.T) {
	skip, reason := shouldSkipIntakeURL("http://10.1.2.3/")
	if !skip || !strings.HasPrefix(reason, "private_host:") {
		t.Fatalf("got skip=%v reason=%q, want private_host:* taxonomy", skip, reason)
	}
}
