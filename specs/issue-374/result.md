**Issue #374: Lead result, mode `plan`**

**Tier: `patch/security`.** The change adds one read-only check step to a CI workflow plus one documentation sentence. That is about 14 changed lines, with no production logic, dependency, permission, secret or trigger change. The CI file makes it `/security`.
**Security areas touched:** CI configuration (`.github/workflows/ci.yml`). The review round is `squad-security` in mode `diff`.

## Verified facts
| Claim | Evidence | Status |
| --- | --- | --- |
| CI has no gofmt check | `ci.yml` job `build-test-lint` runs Build, Vet, Test and Lint. `.golangci.yml` has no `formatters` section | confirmed |
| `internal/collector/memory.go` was unformatted on `main` | `gofmt -l` lists it at e18de99 and not at 91026a5 (#375) | confirmed, already fixed |
| The current tree is clean, so the new step does not turn `main` red | `gofmt -l .` prints nothing (go1.27.5, the version in `go.mod`) | confirmed |
| `gofmt -l` alone does not fail on a finding | gofmt behavior, so the step tests the output | confirmed |
| A file gofmt cannot parse fails the step too | Run under `bash -e` (the runner's default for `run`): the assignment fails with exit 2, and stderr names the file and line | confirmed |
| The step uses the Go version from `go.mod` | The job's `setup-go` step has `go-version-file: go.mod`. That the runner's `gofmt` comes from this toolchain is seen only in CI | unverified on the runner. To verify: orchestrator, green step on the draft PR (step 11) |

## Exact edits (orchestrator)

**1. `.github/workflows/ci.yml`**, job `build-test-lint`: insert directly before `- name: Build`, followed by one blank line.

```yaml
      # gofmt ships with the Go toolchain setup-go installs from go.mod; -l alone exits 0 on a finding.
      - name: Format check
        run: |
          unformatted=$(gofmt -l .)
          if [ -n "$unformatted" ]; then
            echo "Not gofmt-formatted (run 'gofmt -w .'):"
            echo "$unformatted"
            exit 1
          fi
```

**2. `docs/ARCHITECTURE.md`**, paragraph **CI**: replace

```
**CI** (`.github/workflows/ci.yml`) runs `go build ./...`, `go vet ./...`,
```

with

```
**CI** (`.github/workflows/ci.yml`) runs a `gofmt -l .` check (it lists every unformatted Go file and
fails when there is one), `go build ./...`, `go vet ./...`,
```

No other document needs a change. `README.md`, `docs/CONTRIBUTING.md`, `docs/UNIT_TESTS.md` and `.squad/stack.md` do not enumerate the CI steps, and `AGENTS.md` stays true. No area document or decision record is affected.

## Acceptance criteria and their checks
- **AC1:** a tree with an unformatted `.go` file fails the *Format check* step of `build-test-lint`, and the step's output names the file. Covered by the `--check` below, which runs the step's script, read from `ci.yml`, on a planted `bad.go`.
- **AC2:** a formatted tree passes the step. Covered by the same `--check` on the repository, then by the green step on the draft PR.
- **Edit 1:** the `--check` below, plus actionlint through *Analyzer gate* `--lint-only`.
- **Edit 2:** *Format check* and the review.

No Tester launch, since there is no production code. No planted failing commit in CI either, because the check runs the identical script under `bash -e`.

**Check for `gate-stamp.py`.** It contains both quote types, so pass it through a quoted heredoc:

```bash
python3 .squad/tools/gate-stamp.py specs/issue-374 --check "$(cat <<'EOF'
d=$(mktemp -d) && python3 -c 'import yaml; print(next(s["run"] for s in yaml.safe_load(open(".github/workflows/ci.yml"))["jobs"]["build-test-lint"]["steps"] if s.get("name") == "Format check"))' > "$d/step.sh" && bash -e "$d/step.sh" && mkdir "$d/t" && echo "package  a" > "$d/t/bad.go" && cd "$d/t" && ! bash -e ../step.sh > ../out && grep -qx bad.go ../out
EOF
)"
```

I ran edit 1 on a scratch copy:
- actionlint is clean.
- The check exits 0.
- With the step's `exit 1` changed to `exit 0`, the check exits 1, so it does catch a step that no longer fails.

I did not run `scope-check.py`, `gate-stamp.py` or edit 2 there; the stamp covers the two scripts.

## Design notes
- **Placement:** the step runs before Build, so a formatting failure shows within seconds. The later steps of that job are then skipped, as after any failed step.
- **Alternative rejected:** enabling `gofmt` under `formatters` in `.golangci.yml`. It would use the gofmt built into golangci-lint, not the one from the `go.mod` toolchain the issue asks for.
- **Security:** the step interpolates no `${{ }}` expression and uses no secret or new action. The file names it prints come from the pull request, whose code the same job already runs in its tests.

RESULT: DONE
