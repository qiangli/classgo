---
id: e4db3c2e77a2
kind: bug
title: Root-package tests write a TestApp config.json into the repository root
seq: 25
status: todo
priority: p2
labels:
    - test
created: 2026-11-28T10:18:52.504332Z
---

Found 2026-11-28 by the sprint 741 backup/restore lift. Running go test . (part of make test) leaves a git-ignored config.json with app_name TestApp, data_dir empty, pin_mode off in the repo root: the root test setup saves config without a ConfigPath pointing at its temp dir. Because the file is ignored, git shows nothing. In a checkout that also serves ClassGo (config precedence: ./config.json wins), running the tests replaces the operator's config. The e2e server also reads the repo-root config.json. Fix: give the test App a ConfigPath under t.TempDir() (or make saveConfig refuse an empty path in tests), and add a test that the repo-root config.json is untouched by go test .
