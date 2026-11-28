package scheduler

import "testing"

// TestHostPortBrackets: brackets are accepted only around a valid IPv6
// literal; a bracketed name, IPv4 address or IPv4-mapped literal, an
// unclosed or empty bracket, a zone, and a bracket or bare colon in an
// unbracketed host are malformed.
func TestHostPortBrackets(t *testing.T) {
	good := map[string]struct {
		host string
		port int
	}{
		"[::1]":              {"::1", 80},
		"[::1]:8080":         {"::1", 8080},
		"[2001:DB8::1]:443":  {"2001:DB8::1", 443},
		"classgo.test":       {"classgo.test", 80},
		"classgo.test:8080":  {"classgo.test", 8080},
		"127.0.0.1:8080":     {"127.0.0.1", 8080},
		"[fe80::1:2:3:4]:81": {"fe80::1:2:3:4", 81},
	}
	for in, want := range good {
		h, p, ok := hostPort(in, "http")
		if !ok || h != want.host || p != want.port {
			t.Errorf("hostPort(%q) = (%q, %d, %v), want (%q, %d, true)", in, h, p, ok, want.host, want.port)
		}
	}
	for _, in := range []string{
		"[classgo.test]", "[classgo.test]:8080", "[127.0.0.1]", "[127.0.0.1]:8080",
		"[::ffff:127.0.0.1]", "[::ffff:127.0.0.1]:80", "[]", "[]:8080", "[::1", "::1]",
		"[::1]x", "[fe80::1%25eth0]", "[[::1]]", "::1", "a:b:c", "host]:80", "[host:80",
		"[::1]:", "[::1]:0", "[::1]:99999",
	} {
		if h, p, ok := hostPort(in, "http"); ok {
			t.Errorf("hostPort(%q) = (%q, %d, true), want malformed", in, h, p)
		}
	}
}
