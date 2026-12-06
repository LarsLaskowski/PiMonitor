# Tasks: Polling state as a status dot next to "Last updated"

Plan: [plan.md](plan.md)

| # | Group | Task | Files | Criteria | Depends on | Owner | Done |
| - | ----- | ---- | ----- | -------- | ---------- | ----- | ---- |
| 1 | G1 | Skeleton, no new API: the header markup of *Approach* and an empty `setPollState` called from the three sites | `internal/web/assets/index.html`, `internal/web/assets/app.js` | AC1, AC6, AC7, AC10 | — | Dev | [ ] |
| 2 | G1 | Failing tests of *Tests per criterion* | `internal/web/statusdot_test.go` | AC1–AC12 | 1 | Tester | [ ] |
| 3 | G1 | `setPollState`, its callers, the subtitle line out of `renderMetrics`, the dot CSS per theme | `internal/web/assets/app.js`, `internal/web/assets/style.css`, `internal/web/assets/index.html` | AC1–AC12 | 2 | Dev | [ ] |
| 4 | G1 | Area documents as *Areas*, 0055 linked from `dashboard.md` | `docs/areas/dashboard.md`, `docs/areas/dashboard-look.md` | AC3, AC4, AC8, AC9, AC10, AC12 | 3 | Dev | [ ] |
| 5 | G1 | Browser-test list in item 3 of *Test types in this repository* | `docs/UNIT_TESTS.md` | AC1–AC12 | 2 | Tester | [ ] |
