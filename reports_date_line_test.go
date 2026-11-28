package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// reportsDateLineHarness runs the page script of templates/reports.html (its
// last inline script, Go template actions removed) with the shared weekly
// summary module, against a stub page, and prints the markup renderReport
// leaves in #report-content for each {type, payload} read from stdin.
const reportsDateLineHarness = `
const fs = require('fs');
const vm = require('vm');
const [template, moduleFile] = process.argv.slice(-2);
const cases = JSON.parse(fs.readFileSync(0, 'utf8'));
const blocks = [...fs.readFileSync(template, 'utf8').matchAll(/<script>([\s\S]*?)<\/script>/g)];
const script = blocks[blocks.length - 1][1]
    .replace(/\{\{range[\s\S]*?\{\{end\}\}/g, '')
    .replace(/\{\{[\s\S]*?\}\}/g, '');
const module = fs.readFileSync(moduleFile, 'utf8');
const out = cases.map(function (c) {
    const elements = new Map();
    const element = function () {
        return { value: '', innerHTML: '', textContent: '', classList: { add() {}, remove() {} } };
    };
    const sandbox = {
        document: {
            getElementById(id) {
                if (!elements.has(id)) elements.set(id, element());
                return elements.get(id);
            },
            querySelector: element,
            querySelectorAll: function () { return []; },
        },
        localStorage: { getItem: function () { return null; } },
        fetch: async function () { return { ok: false, json: async function () { return {}; } }; },
        showToast() {},
        console: { error() {}, log() {} },
    };
    sandbox.window = sandbox;
    vm.createContext(sandbox);
    vm.runInContext(module, sandbox);
    vm.runInContext(script, sandbox);
    sandbox.__type = c.type;
    sandbox.__data = c.payload;
    vm.runInContext('renderReport(__type, __data)', sandbox);
    return String(sandbox.document.getElementById('report-content').innerHTML);
});
process.stdout.write(JSON.stringify(out));
`

// TestReportsPageDateLine renders every builder golden payload (one per
// report type, internal/reports/testdata) through the report page's own
// script and checks the date line: the builder sends date_range as
// {"From","To"}, and the page must show those dates, never "undefined".
// It needs Node.js and is skipped without it.
func TestReportsPageDateLine(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH")
	}
	files, err := filepath.Glob(filepath.Join("internal", "reports", "testdata", "*.golden.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no golden payloads: %v", err)
	}

	type reportCase struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	var cases []reportCase
	var want []string // the expected date line, "" when the payload has no date
	withRange := 0
	for _, f := range files {
		typ := strings.TrimSuffix(filepath.Base(f), ".golden.json")
		if typ == "catalog" {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var top struct {
			DateRange *map[string]string `json:"date_range"`
			Date      string             `json:"date"`
			Children  []json.RawMessage  `json:"children"`
		}
		if err := json.Unmarshal(raw, &top); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		line := ""
		switch {
		case top.Children != nil:
			// The parent report's own rendering replaces the page's markup,
			// date line included; it shows no date line at all.
		case top.DateRange != nil:
			r := *top.DateRange
			from, to := r["From"], r["To"]
			if from == "" || to == "" {
				t.Fatalf("%s: date_range %v lacks From/To", typ, r)
			}
			line = from
			if from != to {
				line = from + " to " + to
			}
			withRange++
		case top.Date != "":
			line = top.Date
		}
		cases = append(cases, reportCase{typ, raw})
		want = append(want, line)
	}
	if withRange == 0 {
		t.Fatal("no golden payload carries date_range")
	}

	input, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "-e", reportsDateLineHarness, "--",
		filepath.Join("templates", "reports.html"),
		filepath.Join("static", "js", "reports-weekly-summary.js"))
	cmd.Stdin = strings.NewReader(string(input))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		t.Fatalf("node harness: %v\n%s", err, stderr.String())
	}
	var got []string
	if err := json.Unmarshal(stdout, &got); err != nil || len(got) != len(cases) {
		t.Fatalf("node harness output: %v (%d results for %d cases)", err, len(got), len(cases))
	}

	for i, c := range cases {
		html := got[i]
		if strings.Contains(html, "undefined") {
			t.Errorf("%s: rendered markup contains \"undefined\"", c.Type)
		}
		if want[i] == "" {
			if strings.Contains(html, `<div class="text-xs text-gray-400 mb-4">`) {
				t.Errorf("%s: unexpected date line", c.Type)
			}
			continue
		}
		line := `<div class="text-xs text-gray-400 mb-4">` + want[i] + `</div>`
		if !strings.HasPrefix(html, line) {
			head := html
			if len(head) > 120 {
				head = head[:120]
			}
			t.Errorf("%s: date line: want prefix %q, got %q", c.Type, line, head)
		}
	}
}
