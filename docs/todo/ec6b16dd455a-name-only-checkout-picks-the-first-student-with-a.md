---
id: ec6b16dd455a
kind: bug
title: Name-only checkout picks the first student with a shared first name
seq: 29
status: todo
priority: p3
labels:
    - checkin
created: 2026-11-28T13:50:13.185902Z
---

KI-6 in shapeware/checkin: findStudentID falls back to the first active student with that first name, so with two Ivys checked in, 'Ivy' closed Ivy Patel's row. Resolve ambiguity explicitly (refuse with a choose-one reply) instead of picking the first.
