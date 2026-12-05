# Tasks: Run the hidden-tab polling checks of #203 in the browser tier

Plan: [plan.md](plan.md)

Tier `tests`: one group, no new production API (no skeleton); the Tester writes everything in step 6, mode
`coverage`.

| # | Group | Task | Files | Criteria | Depends on | Owner | Done |
| - | ----- | ---- | ----- | -------- | ---------- | ----- | ---- |
| 1 | G1 | Visibility double, `fetch` log, `armed()`, `idle()`, `loaded` in `dashboardInitScript`; `dashSetup.Hidden`; `openDashboard` hidden path; `apiCalls`, `armedTimers`, `idle` | `internal/web/testhelpers_test.go` | AC1, AC2, AC3 | — | Tester | [ ] |
| 2 | G1 | `TestBrowser_HiddenLoad_AC1`, `TestBrowser_HideAndShow_AC2`, `TestBrowser_HideDuringLoad_AC3`; verify fact 6 | `internal/web/polling_test.go` | AC1, AC2, AC3 | 1 | Tester | [ ] |
| 3 | G1 | Remove the three scans and their helpers | `internal/web/polling_test.go` | AC5 | 2 | Tester | [ ] |
| 4 | G1 | Run the seven AC4 variants in a scratch copy, record each failing test in the verification matrix | — | AC4 | 2 | Tester | [ ] |
| 5 | G1 | Items 3, 4 and *Test doubles* | `docs/UNIT_TESTS.md` | AC5 | 3 | Tester | [ ] |
