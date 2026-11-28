package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// staffTimeOffHarness loads the Staff time-off functions of
// templates/admin.html (esc, jsq when present, renderStaffTimeOff,
// openTimeOffModal) into a Node vm with a stub page, renders the records
// read from stdin, and prints:
//   - table: the markup renderStaffTimeOff leaves in the tbody;
//   - modal: the markup openTimeOffModal builds for the first record;
//   - editArg: the value the Edit button's inline handler passes to
//     openTimeOffModal, after HTML-decoding the attribute as a browser does;
//   - notesValue: the to-notes input's value, HTML-decoded.
const staffTimeOffHarness = `
const fs = require('fs');
const vm = require('vm');
const template = process.argv[process.argv.length - 1];
const records = JSON.parse(fs.readFileSync(0, 'utf8'));
const src = fs.readFileSync(template, 'utf8');

// A function's source: from its declaration to the next declaration at the
// same indentation (the page script's layout).
function extract(name) {
    const start = src.search(new RegExp('\\n        (async )?function ' + name + '\\('));
    if (start < 0) return '';
    const rest = src.slice(start + 1);
    const next = rest.slice(1).search(/\n        (async function|function|let|const|\/\/ =+) /);
    return next < 0 ? rest : rest.slice(0, next + 1);
}

// Browser-like decoding of an attribute value's character references.
function decode(s) {
    return s.replace(/&(#x[0-9a-f]+|#[0-9]+|amp|lt|gt|quot|apos);/gi, function (m, e) {
        const k = e.toLowerCase();
        if (k === 'amp') return '&';
        if (k === 'lt') return '<';
        if (k === 'gt') return '>';
        if (k === 'quot') return '"';
        if (k === 'apos') return "'";
        if (k[1] === 'x') return String.fromCodePoint(parseInt(k.slice(2), 16));
        return String.fromCodePoint(parseInt(k.slice(1), 10));
    });
}

const elements = new Map();
function element() {
    return { value: '', innerHTML: '', textContent: '', options: [], className: '', id: '',
             classList: { add() {}, remove() {} }, appendChild() {} };
}
const body = { children: [], appendChild(el) { this.children.push(el); } };
const sandbox = {
    document: {
        body,
        getElementById(id) {
            if (!elements.has(id)) elements.set(id, element());
            return elements.get(id);
        },
        // What a browser's DOM-based escaper would produce: text content
        // serialised with & < > escaped, quotes left alone.
        createElement() {
            const el = element();
            Object.defineProperty(el, 'textContent', {
                set(v) { this._t = v == null ? '' : String(v); },
                get() { return this._t || ''; },
            });
            Object.defineProperty(el, 'innerHTML', {
                get() { return (this._t || '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;'); },
                set(v) { this._h = v; },
            });
            return el;
        },
    },
    console: { error() {}, log() {} },
};
sandbox.window = sandbox;
vm.createContext(sandbox);
for (const name of ['esc', 'jsq', 'renderStaffTimeOff', 'openTimeOffModal']) {
    const code = extract(name);
    if (code) vm.runInContext(code, sandbox);
}
if (typeof sandbox.renderStaffTimeOff !== 'function') throw new Error('renderStaffTimeOff not found');

// The teacher filter holds a hostile teacher too.
const first = records[0];
sandbox.document.getElementById('staff-teacher-filter').options = [
    { value: '', textContent: '-- all --' },
    { value: first.user_id, textContent: first.user_id + ' ' + first.notes },
];

sandbox.staffTimeOffData = records;
vm.runInContext('renderStaffTimeOff()', sandbox);
const table = String(sandbox.document.getElementById('staff-timeoff-tbody').innerHTML);

// The Edit button's handler, decoded as a browser would, then run.
let editArg = null;
const m = table.match(/<button onclick=(["'])(openTimeOffModal\([\s\S]*?\))\1/);
if (m) {
    const handlerSandbox = { openTimeOffModal(v) { editArg = v; }, alert() { editArg = 'ALERT'; } };
    vm.createContext(handlerSandbox);
    try { vm.runInContext(decode(m[2]), handlerSandbox); } catch (e) { editArg = 'THREW: ' + e.message; }
}

vm.runInContext('openTimeOffModal(this.__rec)', Object.assign(sandbox, { __rec: first }));
const modalEl = body.children[body.children.length - 1];
const modal = String(modalEl._h || '');
const nv = modal.match(/id="to-notes" value="([^"]*)"/);
process.stdout.write(JSON.stringify({ table, modal, editArg, notesValue: nv ? decode(nv[1]) : null }));
`

func hostileTimeOff() map[string]any {
	return map[string]any{
		"id":            7,
		"user_id":       `"><script>alert(3)</script>`,
		"user_type":     "teacher",
		"date":          `<img src=x onerror=alert(4)>`,
		"type":          `<b>holiday</b>`,
		"schedule_type": `"><img src=x onerror=alert(5)>`,
		"hours":         2,
		"notes":         `<img src=x onerror=alert(1)>"><script>alert(2)</script>&quot;);alert(6);//'`,
	}
}

// TestAdminStaffTimeOffRendersRecordsAsText feeds a hostile time-off record
// through the admin page's own Staff time-off code and checks that every
// value shows as text: no element is created from record data, the edit
// modal's attributes keep the exact value, and the Edit button passes the
// record through unchanged. Needs Node.js; skipped without it.
func TestAdminStaffTimeOffRendersRecordsAsText(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH")
	}
	rec := hostileTimeOff()
	input, _ := json.Marshal([]any{rec})
	cmd := exec.Command(node, "-e", staffTimeOffHarness, "--", filepath.Join("templates", "admin.html"))
	cmd.Stdin = strings.NewReader(string(input))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		t.Fatalf("node harness: %v\n%s", err, stderr.String())
	}
	var got struct {
		Table      string  `json:"table"`
		Modal      string  `json:"modal"`
		EditArg    any     `json:"editArg"`
		NotesValue *string `json:"notesValue"`
	}
	if err := json.Unmarshal(stdout, &got); err != nil {
		t.Fatalf("harness output: %v\n%s", err, stdout)
	}

	markup := regexp.MustCompile(`(?i)<(img|script|b)\b`)
	if m := markup.FindAllString(got.Table, -1); len(m) > 0 {
		t.Errorf("time-off table builds elements from record data: %v\n%s", m, got.Table)
	}
	if !strings.Contains(got.Table, "&lt;img src=x onerror=alert(1)&gt;") {
		t.Errorf("notes not shown as escaped text:\n%s", got.Table)
	}
	if m := markup.FindAllString(got.Modal, -1); len(m) > 0 {
		t.Errorf("edit modal builds elements from record data: %v", m)
	}
	if got.NotesValue == nil {
		t.Errorf("edit modal has no well-formed to-notes value attribute")
	} else if *got.NotesValue != rec["notes"] {
		t.Errorf("to-notes value decodes to %q, want the stored notes %q", *got.NotesValue, rec["notes"])
	}
	editRec, ok := got.EditArg.(map[string]any)
	if !ok || editRec["notes"] != rec["notes"] || editRec["user_id"] != rec["user_id"] {
		t.Errorf("Edit button passes %v, want the stored record unchanged", got.EditArg)
	}
}

// TestAdminStaffTimeOffHasNoRawRecordInsertions is the static guard: the
// Staff time-off renderer and its modal must not insert a record field
// directly (${r.field} or ${r.field || ...}) without escaping.
func TestAdminStaffTimeOffHasNoRawRecordInsertions(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("templates", "admin.html"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	raw := regexp.MustCompile(`\$\{\s*r\.\w+\s*(\|\|[^}]*)?\}`)
	jsonInAttr := regexp.MustCompile(`\$\{JSON\.stringify\(r\)`)
	for _, fn := range []string{"renderStaffTimeOff", "openTimeOffModal"} {
		body := jsFunctionBody(t, src, fn)
		for _, m := range raw.FindAllString(body, -1) {
			t.Errorf("%s inserts %s without escaping", fn, m)
		}
		for _, m := range jsonInAttr.FindAllString(body, -1) {
			t.Errorf("%s puts %s...) into markup without escaping", fn, m)
		}
	}
}

// jsFunctionBody returns the source of the page-script function name, up to
// the next declaration at the same indentation.
func jsFunctionBody(t *testing.T, src, name string) string {
	t.Helper()
	start := regexp.MustCompile(`\n        (async )?function ` + name + `\(`).FindStringIndex(src)
	if start == nil {
		t.Fatalf("function %s not found in admin.html", name)
	}
	rest := src[start[0]+1:]
	next := regexp.MustCompile(`\n        (async function|function|let|const|// =+) `).FindStringIndex(rest[1:])
	if next == nil {
		return rest
	}
	return rest[:next[0]+1]
}
