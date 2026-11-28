---
id: 410ded4d1f9c
kind: feature
title: S3 Specify and certify one weekly report view for Bashy
seq: 4
status: assigned
priority: p1
created: 2026-11-26T20:47:00.698349Z
weave: 4
assignee: claude-fable5.2
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
---

Reverse-spec a read-only student weekly summary. Give its presentation one source that ships in ClassGo and runs in a standalone Bashy shaped preview against synthetic fixtures. Querying, role checks, subscriptions, and scheduled jobs remain in Go. Candidate execution has no access to production data, credentials, or write endpoints.

Provide a standalone shapeware folder with a skill, feature list, behavior contract, worked example, lifecycle DAG, effect cap, and installed candidate checks. Use a pinned standalone conform build for lint, three clean reference runs, and mutation checks. Document a local quickstart and generic starter wish. Use the Umbrella shapeware workflow standard and forms example as references. Acceptance: a clean checkout can run the fixture view and its contract without AWS or a private deployment.

Manager's scope (2026-11-27). This is lift #1 of the eight feature apps, the Reports app (H); it is the template the later lifts copy. Follow the lift runbook (shapeware-lift-app) step by step.
1. Presentation, one source: move the rendering of the student-weekly-summary report out of the generic renderer in templates/reports.html into one embedded static module (data -> DOM) under static/, loaded by reports.html and by the standalone preview. Minimal change: the DOM reports.html produces for this report and for every other report must stay identical. Do not touch MyWeeklySummary in internal/reports/student.go, role checks, subscriptions, routes or schedules.
2. Folder shapeware/reports-weekly-summary/ (lifted-surface variant): SKILL.md, CONTRACT.md (rules first, then assertions pasted from real runs, with placeholders), features.yaml, dag.md (source/build/test/install/run plus serve/stop, each with Effects and Band lines), contract.bsh (effect cap: read plus loopback serve, no write endpoints, no network beyond loopback), shaped.json, README.md (local quickstart and a generic starter wish), examples/ (synthetic fixtures and a worked example), checks/acceptance.bsh, checks/candidate.bsh. The standalone preview serves the module plus a fixture JSON on loopback with no ClassGo database or session. No fixed port.
3. First surface in this repo: copy shapeware/index.bsh verbatim from the bashy source, add the line "This repo has shapeware: run `bashy --bashsharp shapeware/index.bsh`" to CLAUDE.md, and add .shapeware/ to .gitignore.
4. Certify: `bashy conform spec check shapeware/reports-weekly-summary` reports nothing; `bashy conform cert` with 3 runs, all assertions passing and none noisy; `bashy conform mutate` with every mutant killed. Use --fresh-home and loopback only. Commit the evidence summary (synthetic) under the folder's evidence/.
5. Record the venue and the measured bands honestly; the spec-to-source rebuild drill and the stand-alone proof are follow-ons, so list them as tbd.
