# AOC harness: owner-controlled shaping of the weekly summary preview

This harness proves the account-member / owner / contractor (AOC) flow on the
S3 standalone preview of this folder, through Bashy's group-shaping path
(`bashy shape`, the site MCP mounted by outpost, the trusted verifier and the
shaping ledger). It reuses the pattern of Bashy's group-shaping end-to-end
gate: one disposable `bashy oci` container per attempt, networking disabled,
synthetic identities, synthetic fixtures, loopback only.

It is not part of the folder's checks contract: `checks/acceptance.bsh` and
`checks/candidate.bsh` never run it, and the shaped app it registers is built
without this directory.

| File | What it is |
|---|---|
| `run.py` | the lane runner: checks the locked base image, mounts the tools and this checkout read-only, runs `sandbox.py` once, refuses unscrubbed outputs |
| `sandbox.py` | the scenario, run only inside the container; every step is an assertion (`ok - ...`) |

## The scenario

Identities (all `example.invalid`): owner **O** (the account owner in the
host's outpost configuration), account member **A** (circle `company`, scope
`edit`), contractor **C** (circle `contractor`). Both members belong to the
group the mount admits.

1. The shaped app is assembled from this checkout: the presentation module,
   the report template, `shapeware/` (without this directory) and one root
   verifier check, `checks/installed.bsh`, which grades a candidate with the
   **installed** folder's `checks/candidate.bsh` (which runs
   `checks/acceptance.bsh`). It is registered with
   `bashy app add --type shaped`; the installed implementation is an export
   of the owner's baseline revision, and the folder's `source`, `build`, `test`
   and `install` lifecycle steps run there.
2. A small host serves the owner's active revision of the managed checkout
   through the folder's own preview server, behind the outpost mount, plus
   `/_shaping/api/version` and verified candidate previews under
   `/shape/APP/preview/ID/`. It adds one banner line naming the revision.
3. A files the wish *show the date range above the totals* with its reason
   and expected result. It is a request on O's queue: no revision, no work
   directory, no verifier record, the served revision unchanged; the ledger
   holds it as `pending`. A cannot verify, preview or approve.
4. C cannot pull before O consents. O reads the request and reviews the spec
   change it implies (wish-to-spec is manual this sprint): wherever the spec
   expects the builder-shaped fixture's date line to read `undefined`, the
   wish expects the fixture's dates. The review asserts that only those
   expected lines change and that the contract text, checks, effect cap,
   lifecycle and preview do not. O installs the accepted spec into the
   installed folder (the baseline then fails it) and consents to the venue by
   granting C the `shape` scope.
5. C pulls the baseline, builds two variants in isolated work copies under
   `.shapeware/work/`, grades each with the installed `checks/candidate.bsh`,
   and pushes both with A's reason and expected result. The trusted verifier
   runs the installed checks on each candidate revision for O's line. C opens
   the mounted preview of the first; it serves that revision while the shared
   page stays at the baseline. C's approve is refused.
6. O approves the exact verified revision; history credits C; every member is
   served the new revision. Approving the second candidate is refused as
   stale, naming the base and the active revision.
7. O requests undo. The restore gate grades the baseline against the installed
   spec. If the date-range expectation still blocks restore, O withdraws the
   three manually reviewed expectations, checks the baseline and retries
   `bashy shape undo`. The shared page then serves the baseline again.
   `bashy shape ledger` shows the
   undone attempt, the refused stale attempt and A's pending request, with no
   attempt deleted.

Headless captures of the shared page (as A) are taken before approval, of
C's preview, after approval and after undo, with the rendered report text and
the served revision of each.

**Written against the baseline before B3.** The scenario's review step (4)
and `sandbox.py` expect the builder-shaped fixture's date line to read
`undefined`, as it did before the owner-approved fix B3 (sprint 741) closed
KI-3. The view now shows the dates (`From`, or `From to To`), so on today's
tree the baseline already carries the wish; the evidence in
`evidence/aoc/` is from the earlier baseline, and the scenario needs a new
wish before it is run again.

## Run it on a claimed gate lane

Never on a development machine. Hold the lane with `bashy claim` for the whole
run and release it after.

The lane needs, outside the repository: a Linux build of Bashy at the
installed revision and of the outpost it pins (`go build
github.com/qiangli/outpost/cmd/outpost` from that Bashy checkout), recorded in
`bashy.commit` and `outpost.version` next to the binaries; the Bashy checkout
itself (for `tools/bashy-build/image.lock`) with the locked base image cached
for `bashy oci`; a relocatable Python 3.11+; and a tools directory holding an
official Node.js build (`node/`), a headless Chromium shell with the shared
libraries the base image lacks (`chrome/shell/`, `chrome/lib/`) and a font
directory (`fonts/`).

```sh
export AOC_GATE=1 AOC_BIN=/path/to/bin AOC_TOOLS=/path/to/tools
export AOC_BASHY_SRC=/path/to/bashy AOC_PYTHON=/path/to/python
python3 shapeware/reports-weekly-summary/checks/aoc/run.py \
  --evidence /path/to/private/run1.log --out /path/to/run1-out
```

Each attempt writes a new raw log (kept on the lane: it names host paths) and
a new output directory with `summary.json`, the PNG captures and their text.
`run.py` scans JSON and text outputs for common private paths, external URLs,
fixture email addresses and token patterns. Review the browser captures before
publishing. The public evidence consists of the reviewed PNGs and a short
summary. Keep the full gate logs private.
