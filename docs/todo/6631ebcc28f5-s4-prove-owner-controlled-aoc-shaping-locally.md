---
id: 6631ebcc28f5
kind: test
title: S4 Prove owner-controlled AOC shaping locally
seq: 5
status: done
priority: p1
created: 2026-11-26T20:47:00.908273Z
assignee: codex-gpt6.2-astra
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
closed: 2026-11-28T01:17:53.208001Z
closed_by: claude-opus5.5-s733
---

Use the existing Bashy group-shaping path and three test identities with scoped roles. Account member files a plain-language wish such as showing the date range above the totals. Owner reviews the proposed spec change and authorizes the venue. Contractor builds in an isolated work copy, verifies with installed checks, and opens the mounted preview. Owner approves the exact verified revision and can undo it. Keep wish-to-spec review manual for this sprint.

Acceptance: demonstrate the shared served revision before and after approval in a browser. Check that an account-member wish queues without a build, that the contractor cannot approve, that a stale candidate is refused, and that owner undo restores the baseline. Keep candidate evidence synthetic and scrub public artifacts.

Manager's scope (2026-11-27). Starts after S3 (shapeware/reports-weekly-summary) is merged on the sprint-733 branch; build from that tip.
1. Venue: a Linux gate-host lane, never this macOS host. Before any run, hold one lane with a gate-lane claim (bashy claim) on a free lane and release it after. Run inside a disposable 'bashy oci' container with networking disabled, the same pattern as the Bashy group-shaping end-to-end gate (tests/group-shaping-e2e in the Bashy source: run.py, sandbox.py). Use the installed post-732 Bashy source revision for the Linux build and record its commit.
2. The shaped app is the S3 standalone preview (fixture data only, loopback). Register it as a shaped app in a disposable HOME with three synthetic identities: Account member (A), Owner (O), Contractor (C), scoped with 'bashy shape scope'.
3. Scenario, each step asserted: A files the wish 'show the date range above the totals' and it queues with no build or work directory; the ledger records its reason and expected result. O reviews the proposed spec change and consents to the venue. C builds in an isolated work copy, verifies with the folder's installed checks, and opens the mounted preview. C's approve is refused. A stale candidate is refused, naming both revisions. O approves the exact verified revision; the served revision changes. O undoes it; the served revision returns to the baseline, and 'bashy shape ledger' shows each attempt's standing with nothing deleted.
4. Browser evidence: headless captures of the served page before approval, after approval and after undo, plus the served revision ids. Synthetic only, scrubbed of hostnames, paths and tokens.
5. Commit the harness under shapeware/reports-weekly-summary/checks/aoc/ and a short evidence summary under shapeware/reports-weekly-summary/evidence/aoc/. Run the scenario twice cleanly and report both results. If the Bashy group-shaping path cannot do a step, stop and report it; do not patch Bashy in this story.

Venue detail (manager, 2026-11-27): the gate host's Linux environment is reached with 'bashy linux --host <gate-host> run -- <command>' (the gate host's WSL Linux environment). Hold the gate-lane claim for the whole time you use it and release it after; post on the board if another holder needs it. The S3 spec is being reworked in parallel (fixture shape and the starter wish 'show the date range above the totals'); the module and preview code are final at aaa8876. Before the final two runs, merge the latest sprint-733 tip into your work so the harness uses the reworked shapeware folder.

Continuation (manager, 2026-11-27). The first worker (agy-opus5.5) stopped on a provider quota after writing the harness; do not restart it. First: 'git fetch <source checkout> refs/salvage/abandoned-10:refs/s4-prev && git cherry-pick refs/s4-prev', then 'git rm -r --cached shapeware/reports-weekly-summary/checks/aoc/__pycache__' and add __pycache__/ to .gitignore. Read checks/aoc/README.md: the scenario is written and dev runs reached undo on the claimed gate lane. Then re-claim the lane, finish, run the scenario twice cleanly, write evidence/aoc/README.md (scrubbed: no hostnames, paths or tokens) with both results and browser captures, and sprint submit. Your Agent trailer is your own binding; keep the previous worker's commit message as authored.
