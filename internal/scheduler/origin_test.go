package scheduler

import "testing"

// TestHostPortBrackets: brackets are accepted only around a valid unzoned
// IPv6 literal, IPv4-mapped ones included; a bracketed name or IPv4 address,
// an unclosed or empty bracket, a zone, and a bracket or bare colon in an
// unbracketed host are malformed.
func TestHostPortBrackets(t *testing.T) {
	good := map[string]struct {
		host string
		port int
	}{
		"[::1]":                   {"::1", 80},
		"[::1]:8080":              {"::1", 8080},
		"[2001:DB8::1]:443":       {"2001:DB8::1", 443},
		"classgo.test":            {"classgo.test", 80},
		"classgo.test:8080":       {"classgo.test", 8080},
		"127.0.0.1:8080":          {"127.0.0.1", 8080},
		"[fe80::1:2:3:4]:81":      {"fe80::1:2:3:4", 81},
		"[::ffff:127.0.0.1]":      {"::ffff:127.0.0.1", 80},
		"[::ffff:127.0.0.1]:80":   {"::ffff:127.0.0.1", 80},
		"[::FFFF:192.0.2.1]:8443": {"::FFFF:192.0.2.1", 8443},
	}
	for in, want := range good {
		h, p, ok := hostPort(in, "http")
		if !ok || h != want.host || p != want.port {
			t.Errorf("hostPort(%q) = (%q, %d, %v), want (%q, %d, true)", in, h, p, ok, want.host, want.port)
		}
	}
	for _, in := range []string{
		"[classgo.test]", "[classgo.test]:8080", "[127.0.0.1]", "[127.0.0.1]:8080",
		"[]", "[]:8080", "[fe80::1%eth0]", "[fe80::1%eth0]:80", "[::ffff:999.0.0.1]", "[::1", "::1]",
		"[::1]x", "[fe80::1%25eth0]", "[[::1]]", "::1", "a:b:c", "host]:80", "[host:80",
		"[::1]:", "[::1]:0", "[::1]:99999",
	} {
		if h, p, ok := hostPort(in, "http"); ok {
			t.Errorf("hostPort(%q) = (%q, %d, true), want malformed", in, h, p)
		}
	}
}
