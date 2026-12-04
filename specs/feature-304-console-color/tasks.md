# Tasks: Theme "Console Color" (light and dark)

Plan: [plan.md](plan.md)

| # | Group | Task | Files | Criteria | Depends on | Owner | Done |
| - | ----- | ---- | ----- | -------- | ---------- | ----- | ---- |
| 1 | G1 | Skeleton: `themeValue(name, el = document.documentElement)` and `themeColor(name, el)` (plan, *Signatures*) | `internal/web/assets/theme-init.js` | AC7 | — | Dev | [ ] |
| 2 | G1 | Tests first: the new tests of *Tests per criterion* and the adaptations under *Test files* | `internal/web/theme_test.go`, `internal/web/palette_test.go`, `internal/web/look_test.go`, `internal/web/chart_test.go`, `internal/web/gauge_test.go`, `internal/web/openhab_test.go` | AC1–AC12 | 1 | Tester | [ ] |
| 3 | G1 | Registry entry; canvas passed in the three colour lookups (plan, *Approach* 1–2) | `internal/web/assets/theme-init.js`, `internal/web/assets/chart.js`, `internal/web/assets/gauge.js`, `internal/web/assets/app.js` | AC1, AC7, AC10 | 2 | Dev | [ ] |
| 4 | G1 | Palette blocks, the two tokens in the nine other blocks, Console prefix, Console Color section (plan, *Approach* 3–6) | `internal/web/assets/style.css` | AC2–AC6, AC8, AC9, AC11, AC12 | 2 | Dev | [ ] |
| 5 | G1 | Documentation updates and screenshots (plan, *Documentation updates*) | `docs/areas/dashboard-look.md`, `docs/areas/dashboard.md`, `README.md`, `docs/dashboard-console-color-light.png`, `docs/dashboard-console-color-dark.png` | AC1–AC11 | 3, 4 | Dev | [ ] |
