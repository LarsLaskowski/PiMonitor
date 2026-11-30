# Tasks: Theme Berry (light and dark)

Plan: [plan.md](plan.md)

Group G1 builds the tokens, the registry and the canvas drawing; G2 the Berry look rules and the documentation. Neither
group adds API (no new API: the plan's *Signatures* names no Go member, step 4 builds nothing).

| # | Group | Task | Files | Criteria | Depends on | Owner | Done |
| - | ----- | ---- | ----- | -------- | ---------- | ----- | ---- |
| 1 | G1 | Tests first: registry, palette blocks and shared tokens, contrast, scoping and Clear pins, ring, shape per draw, Berry sparkline; adapt the existing tests the plan lists; generalize the Console helpers to a scope (no new API) | `internal/web/theme_test.go`, `internal/web/palette_test.go`, `internal/web/gauge_test.go`, `internal/web/chart_test.go`, `internal/web/look_test.go` | AC1, AC2, AC4, AC7, AC8, AC10, AC11, AC12 | — | Tester | [ ] |
| 2 | G1 | Registry entry and fallbacks; `--card-border`, `--pill-tint`, `--gauge-shape`, `--spark-dot-size` in Clear's and Console's blocks; Berry's three blocks; unscoped border and badge rules on the tokens; shape read and drawGaugeRing; dot size and derived inset; Berry gauge box rules | `internal/web/assets/theme-init.js`, `internal/web/assets/gauge.js`, `internal/web/assets/chart.js`, `internal/web/assets/style.css` | AC1, AC2, AC4, AC7, AC8, AC10, AC11, AC12 | 1 | Dev | [ ] |
| 3 | G1 | Coverage pass: the deferred or missing G1 tests | `internal/web/*_test.go` | AC1, AC2, AC4, AC7, AC8, AC10, AC11, AC12 | 2 | Tester | [ ] |
| 4 | G2 | Tests first: accent, cards, headings, tiles and the Updates row, no Berry markup, chrome table (no new API) | `internal/web/palette_test.go`, `internal/web/look_test.go` | AC3, AC5, AC6, AC9, AC13, AC14 | 3 | Tester | [ ] |
| 5 | G2 | Berry-scoped rules of the plan's *Approach* (page, header, banner, cards, values, bars, Updates row, tiles, network, badges, dialogs) | `internal/web/assets/style.css` | AC3, AC5, AC6, AC9, AC13, AC14 | 4 | Dev | [ ] |
| 6 | G2 | Coverage pass: the deferred or missing G2 tests | `internal/web/*_test.go` | AC3, AC5, AC6, AC9, AC13, AC14 | 5 | Tester | [ ] |
| 7 | G2 | Documentation against the built code: `dashboard.md` (*Theme*, *Look*, *Value coloring*, *Related decisions*, at most +400 words), README screenshots and feature line, the two screenshots | `docs/areas/dashboard.md`, `README.md`, `docs/dashboard-berry-light.png`, `docs/dashboard-berry-dark.png` | AC1, AC7, AC14 | 6 | Dev | [ ] |
