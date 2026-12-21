package main

import (
	"net/url"
	"strconv"
	"strings"
)

// spamDomains mirrors SPAM_DOMAINS in _research_worker_v3.py and
// deep_research.py: known spam hosts that never enter the fetch/LLM queue.
var spamDomains = []string{
	"temu.com",
	"pharmacy2home.com",
	"inawera.com",
	"vaporesso.com",
	"smoktech.com",
}

// localHosts mirrors LOCAL_HOSTS in _research_worker_v3.py.
var localHosts = map[string]bool{
	"localhost": true,
	"127.0.0.1": true,
	"::1":       true,
	"0.0.0.0":   true,
}

// shouldSkipIntakeURL is a pure pre-fetch guard ported from Python
// _should_skip_intake_url (_research_worker_v3.py) / should_skip_url
// (deep_research.py). It reports whether url must never enter the
// fetch/LLM queue, plus a short reason (empty_host, local_host:*,
// private_host:*, spam:*, unparseable). Empty reason means "do not skip".
// It performs no I/O so it stays hermetic and unit-testable.
func shouldSkipIntakeURL(rawURL string) (bool, string) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return true, "unparseable"
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return true, "empty_host"
	}
	if localHosts[host] || strings.HasPrefix(host, "127.") || strings.HasSuffix(host, ".local") {
		return true, "local_host:" + host
	}
	if strings.HasPrefix(host, "10.") || strings.HasPrefix(host, "192.168.") {
		return true, "private_host:" + host
	}
	if strings.HasPrefix(host, "172.") {
		parts := strings.Split(host, ".")
		if len(parts) >= 2 {
			if second, err := strconv.Atoi(parts[1]); err == nil && second >= 16 && second <= 31 {
				return true, "private_host:" + host
			}
		}
	}
	for _, spam := range spamDomains {
		if strings.Contains(host, spam) {
			return true, "spam:" + spam
		}
	}
	return false, ""
}
