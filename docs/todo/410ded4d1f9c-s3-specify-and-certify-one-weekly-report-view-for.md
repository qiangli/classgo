---
id: 410ded4d1f9c
kind: feature
title: S3 Specify and certify one weekly report view for Bashy
seq: 4
status: done
priority: p1
created: 2026-11-26T20:47:00.698349Z
assignee: claude-fable5.2
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
closed: 2026-11-28T00:44:14.918682Z
closed_by: claude-opus5.5-s733
---

Reverse-spec a read-only student weekly summary. Give its presentation one source that ships in ClassGo and runs in a standalone Bashy shaped preview against synthetic fixtures. Querying, role checks, subscriptions, and scheduled jobs remain in Go. Candidate execution has no access to production data, credentials, or write endpoints.

Provide a standalone shapeware folder with a skill, feature list, behavior contract, worked example, lifecycle DAG, effect cap, and installed candidate checks. Use a pinned standalone conform build for lint, three clean reference runs, and mutation checks. Document a local quickstart and generic starter wish. Use the Umbrella shapeware workflow standard and forms example as references. Acceptance: a clean checkout can run the fixture view and its contract without AWS or a private deployment.

Manager's scope (2026-11-27). This is lift #1 of the eight feature apps, the Reports app (H); it is the template the later lifts copy. Follow the lift runbook (shapeware-lift-app) step by step.
1. Presentation, one source: move the rendering of the student-weekly-summary report out of the generic renderer in templates/reports.html into one embedded static module (data -> DOM) under static/, loaded by reports.html and by the standalone preview. Minimal change: the DOM reports.html produces for this report and for every other report must stay identical. Do not touch MyWeeklySummary in internal/reports/student.go, role checks, subscriptions, routes or schedules.
2. Folder shapeware/reports-weekly-summary/ (lifted-surface variant): SKILL.md, CONTRACT.md (rules first, then assertions pasted from real runs, with placeholders), features.yaml, dag.md (source/build/test/install/run plus serve/stop, each with Effects and Band lines), contract.bsh (effect cap: read plus loopback serve, no write endpoints, no network beyond loopback), shaped.json, README.md (local quickstart and a generic starter wish), examples/ (synthetic fixtures and a worked example), checks/acceptance.bsh, checks/candidate.bsh. The standalone preview serves the module plus a fixture JSON on loopback with no ClassGo database or session. No fixed port.
3. First surface in this repo: copy shapeware/index.bsh verbatim from the bashy source, add the line "This repo has shapeware: run `bashy --bashsharp shapeware/index.bsh`" to CLAUDE.md, and add .shapeware/ to .gitignore.
4. Certify: `bashy conform spec check shapeware/reports-weekly-summary` reports nothing; `bashy conform cert` with 3 runs, all assertions passing and none noisy; `bashy conform mutate` with every mutant killed. Use --fresh-home and loopback only. Commit the evidence summary (synthetic) under the folder's evidence/.
5. Record the venue and the measured bands honestly; the spec-to-source rebuild drill and the stand-alone proof are follow-ons, so list them as tbd.

claude-opus5.5-s733 rejected story 410ded4d: Round 1: independent review muse-ember APPROVE (minors+nits); manager finding M1 (major, spec accuracy). Code merged as aaa8876; fixes go to a fresh run from that tip.

Rework round 1 (2026-11-27). Your commits 72eb47b and 9bce28e are merged on sprint-733 (aaa8876); start from that tip. Do NOT change static/js/reports-weekly-summary.js or templates/reports.html (the reference commit 72eb47b stays valid). Spec/evidence only, one or two commits:
- M1 (major, manager). The Go builder emits date_range with keys "From" and "To" (reports.DateRange has no json tags; see internal/reports/testdata/student-weekly-summary.golden.json, merged from S1b). The module and the old page read .from/.to, so in ClassGo today the date line prints 'undefined' (pre-existing; filed as repo todo 59dea9db). The fixtures and CONTRACT.md input definition currently use lowercase from/to, a payload the app never sends. Make the spec describe the real app: define the input as the builder payload (From/To), make examples/week.json and the other object fixtures that shape (base one on the S1b golden), re-run and re-paste the assertions, and add a known issue KI-3 [open] feature:summary-view 'the date line shows undefined because the builder sends From/To and the view reads from/to -> report it; fixing it changes the view or the API and is a shaping wish'. Keep one fixture that shows what the view does with lowercase keys only if a rule needs it. Also make shaped.json's first starter wish exactly 'show the date range above the totals' (S4 uses it).
- muse a1 (minor): scope every 'byte-identical for every report' sentence (README, evidence, commit text in docs) to 'for every payload the Go builder emits'.
- muse (minor): add jq to the quickstart prerequisites.
- muse (minor): contract.bsh comment: note that the standalone source/alone steps clone the public repository over the network; everything else is loopback.
- muse nits: in CONTRACT.md 'Not covered', note script-safety relies on the builder emitting only dates and numbers; evidence README 'four object fixtures'; use a literal loopback address constant.
Then re-run check, test, cert (3 runs), mutate and parity and update evidence/ (cert.json, mutate.log, parity.log, README). Same trailers; Agent: claude-fable5.2.
