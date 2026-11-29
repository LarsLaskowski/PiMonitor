# Tasks: Theme Console (light and dark)

Plan: [plan.md](plan.md)

| # | Group | Task | Files | Criteria | Depends on | Owner | Done |
| - | ----- | ---- | ----- | -------- | ---------- | ----- | ---- |
| 1 | G1 | Skeleton: registry entry, `themeKeyword` stub, `DRAWING_FALLBACKS` keys, Clear's new tokens, Console's three palette blocks, stubs of `sparkStyle`, `drawSparkGrid`, `traceSparkline`, `fillSparkline`, `drawSparkDot` | `internal/web/assets/theme-init.js`, `internal/web/assets/style.css`, `internal/web/assets/chart.js` | AC1, AC2, AC14 | — | Dev | [ ] |
| 2 | G1 | Tests first: registry, Console palette, contrast, keyword reader, redraw on switch, `--ok-fill` gauge colour, stepped sparkline, arc and chord for both themes; adapt `checkSparklineStyle`, `checkGaugeStroke`, `isPaletteRule`, `expectedTokens`, `themeReaderRE` | `internal/web/theme_test.go`, `internal/web/palette_test.go`, `internal/web/chart_test.go`, `internal/web/gauge_test.go` | AC1, AC2, AC3, AC7, AC8, AC10, AC11, AC13, AC14 | 1 | Tester | [ ] |
| 3 | G1 | Implement `themeKeyword`, `drawSparkline` with its helpers, `drawGauge` width/caps and `gaugeColorVar` | `internal/web/assets/theme-init.js`, `internal/web/assets/chart.js`, `internal/web/assets/gauge.js` | AC3, AC7, AC8, AC10, AC14 | 2 | Dev | [ ] |
| 4 | G2 | Skeleton: no new API (`setMetricValue` is private to `app.js`) | — | AC9 | 3 | Dev | [ ] |
| 5 | G2 | Tests first: colour rule, monospace, cards, segmented bars, number/unit split, scoped rules, the §4–§14 chrome | `internal/web/palette_test.go`, `internal/web/look_test.go` | AC3, AC4, AC5, AC6, AC9, AC12, AC13, AC15 | 4 | Tester | [ ] |
| 6 | G2 | Implement `setMetricValue` and its callers, Clear's `.metric-unit` rule and Console's scoped rules | `internal/web/assets/app.js`, `internal/web/assets/style.css` | AC3, AC4, AC5, AC6, AC9, AC12, AC13, AC15 | 5 | Dev | [ ] |
| 7 | G2 | Documentation: dashboard area document (*Theme*, *Value coloring*, *Look*) and README (theme list, screenshots) | `docs/areas/dashboard.md`, `README.md` | AC1, AC3 | 6 | Dev | [ ] |
| 8 | PM | Screenshots of Console light and dark from a Pi running the branch build | `docs/dashboard-console-light.png`, `docs/dashboard-console-dark.png` | — | 6 | Product Manager | [ ] |
