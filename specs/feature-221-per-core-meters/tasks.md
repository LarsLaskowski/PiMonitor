# Tasks: Per-core CPU usage as meters

Plan: [plan.md](plan.md)

| # | Group | Task | Files | Criteria | Depends on | Owner | Done |
| - | ----- | ---- | ----- | -------- | ---------- | ----- | ---- |
| 1 | G1 | Skeleton: no new API (page-script functions only, plan *Signatures*) | — | — | — | Dev | [ ] |
| 2 | G1 | Tests first: the static asset tests of *Tests per criterion* | `internal/web/percore_test.go` | AC1, AC2, AC3, AC4, AC5, AC6, AC8, AC9, AC10 | 1 | Tester | [ ] |
| 3 | G1 | Markup: `.cpu-head`/`.cpu-main` wrappers and the list container | `internal/web/assets/index.html` | AC2, AC8, AC10 | 2 | Dev | [ ] |
| 4 | G1 | Script: `levelName`, `perCoreMeter`, `renderPerCore`, `levelClass` and `renderMetrics` changes | `internal/web/assets/app.js` | AC1, AC2, AC3, AC4, AC8, AC9, AC10 | 2 | Dev | [ ] |
| 5 | G1 | Stylesheet: unscoped (Clear), Console and Berry meter rules | `internal/web/assets/style.css` | AC1, AC4, AC5, AC6, AC7 | 2 | Dev | [ ] |
| 6 | G1 | AC7 run (scratchpad script, plan *Tests per criterion*) on 1/2/4/8/16 cores, three themes, six widths; Image build check | — | AC3, AC6, AC7, AC8 | 3, 4, 5 | Dev | [ ] |
| 7 | G1 | Coverage pass: missing or deferred plan-named tests only | `internal/web/percore_test.go` | AC1–AC10 | 6 | Tester | [ ] |
| 8 | G1 | Documentation: area document (+190 words budget), ARCHITECTURE line 240, README line 22 and the five screenshots | `docs/areas/dashboard.md`, `docs/ARCHITECTURE.md`, `README.md`, `docs/dashboard*.png` | AC1–AC10 | 7 | Dev | [ ] |
