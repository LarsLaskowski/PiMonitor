#!/usr/bin/env python3
"""Plan gate: the structure of a squad work folder checked by a script instead of remembered by a reviewer.

Run by the orchestrator after every Lead launch that writes or revises the work folder (step 2), before any
other member reads it; a finding goes back to the Lead (mode `revise`, the findings only), without a challenge
round (*Loop limits* in `.squad/routing.md`).

Checks, in the work folder `specs/<folder>/`:

- **Feature** (`spec.md` exists): every section of the spec template is filled — *Problem*, *Scenarios*,
  *Errors and edge cases*, *Non-functional requirements*, *Acceptance criteria*, *Out of scope*, *Open
  questions*, *Area documents* ("none" counts as filled, the template's guidance comments do not); there is at
  least one scenario `S<n>` and one criterion written `- AC<n>: …` (a leftover checkbox, `- [ ] AC<n>: …`, is
  accepted and means nothing), and a line that names a criterion in
  another form is reported; *Non-functional requirements* says "none" or numbers them `- N<n>: …`; every
  scenario, edge case `E<n>` and non-functional requirement is named by a criterion or listed under *Out of
  scope*; a small feature (at most `SMALL_FEATURE_CRITERIA` criteria, default 3, and a plan without security
  areas) may write *Scenarios* as "none", its criteria being its scenarios; every open question is answered
  (`Answered:`) or the section says "none"; `plan.md` defines no
  criterion of its own; every criterion of the spec has a row in the plan's *Tests per criterion* and appears in
  the *Criteria* column of `tasks.md` (every table of it), and neither names a criterion the spec lacks; every
  task row names its *Group* (the unit steps 4–6 run per, with one agent per member and mode), and a group's rows are
  consecutive, except the rows of group `PM`: tasks of the Product Manager and the Lead (a probe, a survey run, a
  fact correction), which steps 4–6 skip and only they may own; when the plan's *Signatures* lists any API, every
  group but `PM` has a *Skeleton* row (its *Task* cell starts with "Skeleton") or a row saying "no new API", a
  group of documentation rows alone excepted (no row is
  the Lead's outside `specs/` and `docs/decisions/`), and every name in
  *Signatures* (the identifier of each backticked declaration) appears in a skeleton row of some group. A
  *Signatures* section that starts with "none" or states that the change adds no API ("no new API", "no public API
  changes", "no skeleton") lists none, whatever else it puts in backticks.
- **Bug fix** (no `spec.md`): `plan.md` defines its acceptance criteria, and each has a row in *Tests per
  criterion* (tier `trivial`, which writes no tests first, needs none).
- **Amendments** (a criterion changed after approval, in the file that defines the criteria): the *Amendments*
  table has the columns Criterion, Change, Reason, Step and Decided by, every cell filled; each row names a
  criterion the file defines, or one it no longer defines with a change that starts with `dropped`; it is decided
  by the Lead or the Product Manager, a change that starts with `waived` (a criterion no one can verify) by the
  Product Manager. A dropped criterion needs no test or task, and naming it there is no finding; a waived one
  needs no test.
- **Both:** the *Tier* line names exactly one tier, and the *Security areas touched* line says "none" or lists
  them (it decides the Security plan review); on tiers `standard` and `security` *Options considered* is filled
  (the alternatives, or `one option: <why>`); *Verified facts* has at least
  one row, and every row has evidence and a status (`confirmed`, `refuted`, or `unverified` with the measurement
  that settles it, starting with `to verify:`); no template placeholder is left; no Markdown file of the work
  folder contains a control character (`scope-check.py`'s check, here before any member reads the folder); a
  criterion that *Tests per criterion* and *Verification without tests* verify as different kinds is reported (a
  "none" cell on tier `trivial` yields to the line); in a plan with *Verification without tests*, which writes no
  test, a *Tests per criterion* cell that names no kind names only tests the test files already hold, so a pointer
  such as `check (below)` is reported instead of read as a test name. A
  plan longer than its tier's `PLAN_MAX_WORDS` (`squad_settings.py`, default `tests` and `trivial` 800,
  `standard` 2500, `security` 4000; HTML comments, lines kept verbatim from `specs/_template/plan.md`, the
  orchestrator-appended *Challenge notes* and *Security notes* and the *Challenge* and *Security review* sections that
  answer them do not count) is a finding: a long plan costs every member that reads it, so the Lead moves settled
  material (facts verified in earlier rounds) into the decision record, or into *Documentation updates* for the Dev.
  A plan whose scope really needs more says why in a `Plan size:` line under the header; then up to twice the limit
  is a warning that quotes the reason, and beyond that the scope is split. Once the plan is approved (`squad-next.py`
  says so when the log has a row of step 4 or later) its size is a warning only: an approved plan is not reopened for
  its size, also not when a merge of `main` brought a lower limit (`.squad/orchestration.md`, *Merge conflicts*).

An area document that the plan's *Areas* names (`docs/areas/<name>.md`) and whose size on the merge base with BASE_REF
(the current size without one) plus the words the plan says the change adds or removes (`+N words` or `-N words` on
the line, in total, also once the Dev has written them) passes `AREA_MAX_WORDS` (`squad_settings.py`,
default 5000), or that is within 500 words of it with no such statement, is a warning: the split is planned now
(Censio#38). A line of the plan that names `.squad/project.md` and says it gains more than `PROJECT_MAX_GROWTH` words
(`+N words`; `squad_settings.py`, default 200), or names *Test doubles* of `docs/UNIT_TESTS.md` and says it gains more
than `TEST_DOUBLES_MAX_GROWTH` (default 100), is a warning too: the new entries are planned as pointers. So is a
count on such a line that stands after another path without belonging to it: the plan writes each file's growth as
`path (+N words)` after its own name (`specs/_template/plan.md`).

After a run with a `plan.md` the trigger of *Plan challenge* (`.squad/routing.md`) is printed with its reason,
`Plan challenge: due — …` or `Plan challenge: not due — …`: due on tier `security`, and on tier `standard` when
the plan has production code (no *Verification without tests*) and *Options considered* names an alternative
(anything but `one option: …`) or *Decision records* names a record that BASE_REF (`squad_settings.py`) lacks — an
extended record alone does not count.

Ids may be written as ranges (`AC1–AC3`, `S2-S4`, `N1-N2`); backticks and emphasis around a cell are ignored. A criterion
without a test, in a plan whose *Verification without tests* section names it, counts as covered.

With `--matrix` the verification matrix of the work folder is printed, one row per criterion: its kind of
verification and its tests or check, from the plan's *Tests per criterion* and *Verification without tests* (a
*Test(s)* cell or a line that starts with `CI:`, `manual:`, `after merge:` or `check:` names that kind, any other
cell names tests, an empty or "none" cell on tier `trivial` leaves the criterion to the review round unless a
*Verification without tests* line names it), or `dropped` and `waived` from *Amendments*; and its result on the code
head (the last commit outside `specs/`). A unit criterion's tests are looked up in the test files
(`COVERAGE_TEST_PATHSPECS` of `squad_settings.py`, by default its `COVERAGE_EXCLUDES`, and the files the plan names):
a file that names a test the plan gives, or that carries the criterion id (`docs/UNIT_TESTS.md`, *Criterion ids*)
and is a file the criterion's row names or one the branch changes against its merge base with BASE_REF (uncommitted
and untracked files included), makes it `pass`, since the matrix runs on a head the gates of step 7 passed on; an id
in a test file the branch leaves alone is an earlier change's test and counts for nothing, and when the row names
tests of which none exists, only an id in a line the branch adds counts. A test name is read as a
whole identifier (`…Name` and `Name…` as its end or start); one that more than `MATRIX_MAX_FILES` test files hold names
no test of its own and lists none of them, `to record` when no other file is found. No such file makes it
`MISSING` and the exit code 1. A *Verification without tests* line of another kind than the criterion's *Tests per
criterion* row is printed as a `CONFLICT` row below it, also exit code 1. The Product Manager's manual test takes its
result from the last `7 Manual test` row of the folder's `log.md` that names the criterion with `PASS` or `FAIL`, which
no line of `plan.md` can state. Every other kind prints the result still to fill in (`squad-issue`, step 10).

With `--spec` only `spec.md` is checked: after the Lead's mode `spec`, before the spec challenge. A spec longer
than `SPEC_BASE_WORDS` plus `SPEC_WORDS_PER_CRITERION` per acceptance criterion, at most `SPEC_MAX_WORDS`
(`squad_settings.py`, default 300, 200 and 2500; the template's guidance comments and the appended *Challenge notes*
and the *Challenge* section that answers them do not count) is reported as a
warning: every later launch reads it, so the Lead sizes it to the feature.

Usage, from the repository root:
    python3 .squad/tools/plan-check.py <work folder name, e.g. feature-12-export or issue-34> [--spec | --matrix]

Exit code 0 when the work folder passes, 1 otherwise.
"""
import itertools
import os
import re
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import squad_settings as settings  # noqa: E402  (per-repository settings next to this script)
from analyzer_common import BASE_REF, control_characters  # noqa: E402  (shared helpers next to this script)

TIERS = ("tests", "trivial", "standard", "security")
PLAN_LIMITS = {"tests": 800, "trivial": 800, "standard": 2500, "security": 4000}
# Per tier; one number (an older settings file) applies to every tier.
PLAN_MAX_WORDS = getattr(settings, "PLAN_MAX_WORDS", PLAN_LIMITS)
# The sections no size limit counts: the *Challenge notes* and *Security notes* the orchestrator appends verbatim, and
# the *Challenge* and *Security review* the Lead folds them into and leaves unchanged in every later launch.
NOTES_HEADING = re.compile(r"^(#{2,6})[ \t]+(?:Challenge(?: notes)?|Security (?:notes|review))\b", re.I)
PLAN_SIZE = re.compile(r"^Plan size:[ \t]*(\S.*)", re.M)
# An area document past AREA_MAX_WORDS covers more than one area (`decision-check.py`); the plan sizes it before the
# documentation is written (Censio#38).
AREA_MAX_WORDS = getattr(settings, "AREA_MAX_WORDS", 5000)
AREA_HEADROOM = 500
# The words a change may add to .squad/project.md, which five members read on every launch; the plan states them on the
# file's line of *Documentation updates* (`.squad/project.md (+N words)`).
PROJECT_MAX_GROWTH = getattr(settings, "PROJECT_MAX_GROWTH", 200)
TEST_DOUBLES_MAX_GROWTH = getattr(settings, "TEST_DOUBLES_MAX_GROWTH", 100)
# (what a line names, how the warning names it, the limit's setting and value).
GROWTH_LIMITS = (
    (re.compile(r"docs/UNIT_TESTS\.md\b.*?\bTest doubles\b", re.I), "docs/UNIT_TESTS.md (Test doubles)",
     "TEST_DOUBLES_MAX_GROWTH", TEST_DOUBLES_MAX_GROWTH),
    (re.compile(r"\.squad/project\.md"), ".squad/project.md", "PROJECT_MAX_GROWTH", PROJECT_MAX_GROWTH),
)
AREA_PATH = re.compile(r"docs/areas/[\w.-]+\.md")
# `+N words` (the change adds) or `-N words` (it removes: a split that makes the document shrink, Censio#236).
# A minus sign touches its digits, so a dash that separates the path from the count ("storage.md - 300 words") is none.
AREA_ADDS = re.compile(r"(?:(?P<plus>\+)\s*|(?<![\w.])[-\u2212\u2013](?=\d))(?P<n>[\d,]+)\s*words?\b", re.I)
SPEC_MAX_WORDS = getattr(settings, "SPEC_MAX_WORDS", 2500)
SPEC_BASE_WORDS = getattr(settings, "SPEC_BASE_WORDS", 300)
SPEC_WORDS_PER_CRITERION = getattr(settings, "SPEC_WORDS_PER_CRITERION", 200)
SMALL_FEATURE_CRITERIA = getattr(settings, "SMALL_FEATURE_CRITERIA", 3)
CHALLENGED_TIERS = ("standard", "security")
ONE_OPTION = re.compile(r"^\W*one option\b", re.I)
RECORD = re.compile(r"docs/decisions/\d{4}-[\w.-]+\.md")
TIER_LINE = re.compile(r"^Tier:\s*`?(\w+)`?([^\n]*)", re.M)
STATUSES = ("confirmed", "refuted", "unverified")
CRITERIA_SECTION = "Acceptance criteria"
WITHOUT_TESTS = "Verification without tests"
TESTS_PER_CRITERION = "Tests per criterion"
SPEC_SECTIONS = ["Problem", "Scenarios", "Errors and edge cases", "Non-functional requirements",
                 CRITERIA_SECTION, "Out of scope", "Open questions", "Area documents"]
CRITERION = re.compile(r"^\s*- (?:\[[ xX]\] )?(AC\d+):", re.M)
CASE = re.compile(r"^\s*- (?:\*\*)?([SEN]\d+)(?:\*\*)?:", re.M)
# A range repeats the prefix (`AC1\u2013AC3`, `S2 .. S4`) or joins the numbers without spaces (`AC1-3`), so
# that "E1 \u2013 10 s at most" stays one id and a number.
RANGE = re.compile(r"\b(AC|S|E|N)(\d+)(?:\s*(?:[-\u2013\u2014]|\.\.)\s*\1(\d+)|[-\u2013](\d+))\b")
ID = re.compile(r"\b(AC|S|E|N)(\d+)\b")
ELLIPSIS = r"(?:\.\.\.|\u2026)"
PLACEHOLDERS = [re.compile(p) for p in (r"<title>", r"Issue #<number>", r"<one-sentence justification>",
                                         r"NNNN-title", r"one option: <why", rf"\bAC\d+: {ELLIPSIS}\s*$",
                                         rf"^\s*- [SEN]\d+: {ELLIPSIS}\s*$", rf"^\|.*\|\s*{ELLIPSIS}\s*\|")]
EMPTY_CELLS = {"", "-", "\u2013", "\u2014", "...", "\u2026", "none", "n/a", "tbd", "todo"}
COMMENT = re.compile(r"(```.*?```|`[^`\n]*`)|<!--.*?-->", re.S)  # a code span or fenced block is kept whole
EMPHASIS = "`*_"
SPEC = "spec.md"
PLAN = "plan.md"
SPECS_PREFIX = "specs/"
TEMPLATE_PLAN = os.path.join("specs", "_template", PLAN)
LEAD_FILES = (SPECS_PREFIX, "docs/decisions/")
NONE = re.compile(r"^\s*(?:[-*]\s+)?none\.?\s*$", re.I)
SKELETON_ROW = re.compile(r"^skeleton\b", re.I)
# The group of the tasks steps 4–6 skip: the Product Manager's and the Lead's (squad-next.py runs no member for it).
NO_CODE_GROUP = "PM"
NO_CODE_OWNERS = {"product manager", "lead"}
NO_NEW_API = re.compile(r"\bno new API\b", re.I)
# The words that may stand between "no" and "API" in a *Signatures* section that states the change adds no API.
API_MODIFIERS = {"new", "changed", "public", "internal", "exported", "or", "and"}
NO_API_WORDS = {"api", "apis", "skeleton"}
SPAN = re.compile(r"`([^`\n]+)`")
# The receiver of a Go method (`func (o *Options) Kernel() string`): its parentheses are no call.
GO_RECEIVER = re.compile(r"^\s*func\s*\([^)]*\)\s*")
# A line of *Signatures* that states its member is deleted ("- Deleted: `f()`", "`f()` is removed"): no declaration
# the skeleton adds. A description that only uses the word ("removes the expired rows") states no deletion.
REMOVED_LABEL = re.compile(r"^\s*(?:[-*]\s+)?(?:deleted|removed|dropped)\b", re.I)
REMOVED_STATEMENT = re.compile(r"\b(?:is|are|gets?|was|were|be)\s+(?:deleted|removed|dropped)\b", re.I)
DECLARATION_KEYWORDS = {"func", "def", "fn", "public", "private", "protected", "internal", "static", "const",
                        "readonly", "final", "async", "export", "function", "type", "class", "struct", "record",
                        "interface", "enum", "var", "let", "val", "abstract", "override", "sealed", "partial", "virtual"}
TOP_ITEM = re.compile(r"^(?:[-*]|\d+[.)])\s+")
AMENDMENT_COLUMNS = ("criterion", "change", "reason", "step", "decided by")
PRODUCT_MANAGER = "product manager"
DECIDERS = ("lead", PRODUCT_MANAGER)
DROPPED = "dropped"
WAIVED = "waived"
AFTER_MERGE = "after merge"
KINDS = {"ci": "CI", "manual": "manual", AFTER_MERGE: AFTER_MERGE, "check": "check"}
KIND = re.compile(r"^(CI|manual|after merge|check)\s*:\s*", re.I)
# The ids a line starts with; the digits in the separators keep a range's end (`AC1-3`).
LEADING_IDS = re.compile(r"^[\s*-]*(?:\**AC\d+\**[\s,.\u2013\u2014\d-]*)+:?\s*")
QUOTE_PATHS = "core.quotePath=false"
RESULTS = {"CI": "pending: the pull request's CI (step 11)",
           "manual": "to record: the manual test's result (its `7 Manual test` row of log.md, step 10)",
           "check": "to record: the check's result", AFTER_MERGE: f"{AFTER_MERGE}: the linked verification issue",
           "review": "pass: the clean review round", DROPPED: "dropped (*Amendments*)",
           WAIVED: "waived by the Product Manager (*Amendments*)"}
# The squad members a `manual:` check may name as the one who runs it in its step-8 review (Vandox#451, Censio#188).
MANUAL_MEMBERS = ("Reviewer", "Security")
# Members that never review a run's diff, so a `manual:` check naming one is refused (capitalised, as roles are written:
# "the security headers" or "a dev server" names no member).
NON_REVIEW_MEMBERS = ("Lead", "Dev", "Developer", "Tester", "Code Officer", "Devil's Advocate", "Orchestrator")
# A `manual:` check the Tester runs over an input that must stay out of the repository (Censio#125): the Tester runs it
# after step 6, as the one exception to NON_REVIEW_MEMBERS.
# It says `private`, as `.squad/routing.md` (*Criteria verified only in CI*) has it: "not committed" or "outside the
# repository" also describes a scratch copy the Tester mutates (F1-Telemetry#780).
PRIVATE_INPUT = re.compile(r"\bprivate\b", re.I)
MANAGER_NAMED = re.compile(r"\bProduct Manager\b|\bPM\b")
PROSE_MANUAL = re.compile(r"\bmanual(?:ly)?\b", re.I)
NEGATED = re.compile(r"\b(?:no|not|without|never|none)\b[^.]{0,20}?\bmanual", re.I)


def strip_comments(text):
    """The text without its HTML comments; a comment opener inside a code span or fenced block is no comment."""
    return COMMENT.sub(lambda match: match.group(1) or "", text)


def read(path, errors):
    if not os.path.isfile(path):
        return None
    try:
        with open(path, encoding="utf-8-sig") as handle:
            return handle.read()
    except UnicodeDecodeError:
        errors.append(f"{os.path.basename(path)}: not UTF-8")
        return ""


def resolve_folder(root, folder):
    """The work folder under `specs/`, found in the directory listing so the argument never becomes a path."""
    wanted = folder.strip().replace("\\", "/").rstrip("/")
    wanted = wanted.removeprefix(SPECS_PREFIX)
    specs = os.path.join(root, "specs")
    if not os.path.isdir(specs):
        return None
    for name in sorted(os.listdir(specs)):
        if name == wanted and name not in ("_template", ".", "..") and os.path.isdir(os.path.join(specs, name)):
            return os.path.join(specs, name)
    return None


def ids(text, kind=None):
    """Every id the text names (`AC1`, `S2`, `E3`, `N4`), ranges expanded; only those of `kind` when given."""
    found = set()
    for prefix, low, spaced, joined in RANGE.findall(text):
        high = spaced or joined
        found.update(f"{prefix}{n}" for n in range(int(low), int(high) + 1) if int(high) - int(low) < 100)
    found.update(f"{prefix}{number}" for prefix, number in ID.findall(text))
    return {i for i in found if kind is None or re.fullmatch(rf"{kind}\d+", i)}


def sections(text):
    """{heading: body} for every `## ` section, without the template's guidance comments."""
    result, current = {}, None
    for line in strip_comments(text).splitlines():
        if line.startswith("## "):
            current = line[3:].strip()
            result[current] = []
        elif current is not None:
            result[current].append(line)
    return {name: "\n".join(lines).strip() for name, lines in result.items()}


def cell(value):
    return value.strip().strip(EMPHASIS).strip()


def split_row(line, keep=False):
    """The cells of a table row, without their emphasis; with `keep` only trimmed, so a cell of code spans (`` `A`,
    `B` ``) keeps its backticks (Censio#137)."""
    return [c.strip() if keep else cell(c) for c in re.split(r"(?<!\\)\|", line.strip().strip("|"))]


def tables(body, keep=False):
    """Every Markdown table in the text, as (header cells, data rows); `keep` as for `split_row`."""
    found, header, rows = [], None, []
    for line in (body or "").splitlines():
        if not line.strip().startswith("|"):
            if header is not None:
                found.append((header, rows))
            header, rows = None, []
            continue
        cells = split_row(line, keep)
        if all(set(c) <= set("-: ") for c in cells):
            continue
        if header is None:
            header = cells
        else:
            rows.append(cells)
    if header is not None:
        found.append((header, rows))
    return found


def column(header, *names):
    """The index of the first header cell that is one of the names (case-insensitive), or None."""
    for index, name in enumerate(header):
        if name.lower() in names:
            return index
    return None


def empty(value):
    return cell(value).lower() in EMPTY_CELLS


def outside_notes(lines):
    """The lines outside the sections of NOTES_HEADING: notes a member wrote, appended verbatim, and the Lead's answer
    to them are its report text, not the Lead's own words."""
    skip_level = None
    for line in lines:
        heading = re.match(r"^(#{1,6})[ \t]", line)
        if heading and skip_level is not None and len(heading.group(1)) <= skip_level:
            skip_level = None
        notes = NOTES_HEADING.match(line)
        if notes and skip_level is None:
            skip_level = len(notes.group(1))
        if skip_level is None:
            yield line


def check_placeholders(name, text, errors):
    """A placeholder of the template left in the document; a note appended verbatim is no placeholder (PiMonitor#228:
    a report that quoted `<title>`)."""
    for line in outside_notes(strip_comments(text).splitlines()):
        if any(pattern.search(line) for pattern in PLACEHOLDERS):
            errors.append(f"{name}: template placeholder left: {line.strip()}")


# `Answered:`, also with who answered: `Answered (Lead):`, `Answered by the Lead:` (Censio#347).
ANSWERED = re.compile(r"\bAnswered(?: \([^)\n]*\)| by [^:\n]{1,40})?:")


def check_open_questions(questions, errors):
    """Every top-level question is answered somewhere in its item (continuation lines and sub-items included)."""
    if NONE.match(questions or ""):
        return
    if questions and not any(TOP_ITEM.match(line) for line in questions.splitlines()):
        if not ANSWERED.search(questions):
            errors.append("spec.md: *Open questions* holds a question without `Answered:` (or write \"none\")")
        return
    items, current = [], None
    for line in questions.splitlines():
        if TOP_ITEM.match(line):
            current = [line]
            items.append(current)
        elif current is not None and line.strip():
            current.append(line)
    for item in items:
        if not NONE.match(item[0]) and not ANSWERED.search("\n".join(item)):
            errors.append(f"spec.md: open question without `Answered:`: {item[0].strip()}")


def check_requirements(requirements, errors):
    """*Non-functional requirements* says "none" or numbers each requirement `- N<n>: …`, so that a limit, a timeout,
    a compatibility promise or a new setting is traced like a scenario."""
    if not requirements or NONE.match(requirements):
        return
    lines = [line for line in requirements.splitlines() if TOP_ITEM.match(line) and not CASE.match(line)]
    for line in lines:
        errors.append(f"spec.md: non-functional requirement not written `- N<n>: …`: {line.strip()}")
    if not lines and not CASE.search(requirements):
        errors.append("spec.md: *Non-functional requirements* names no `- N1: …` (or write \"none\")")


def check_spec(spec, errors):
    """The spec's sections; returns its criterion ids and the criteria its *Amendments* drop or waive."""
    parts = sections(spec)
    for section in SPEC_SECTIONS:
        if not parts.get(section):
            errors.append(f"spec.md: section *{section}* is missing or empty (write \"none\" when nothing applies)")
    block = parts.get(CRITERIA_SECTION, "")
    criteria = CRITERION.findall(block)
    if not criteria:
        errors.append("spec.md: no acceptance criterion written `- AC1: …` under *Acceptance criteria*")
    if len(criteria) != len(set(criteria)):
        errors.append("spec.md: an acceptance criterion id is used twice")
    for line in block.splitlines():
        if re.match(r"^[-*\d]", line) and ids(line, "AC") and not CRITERION.match(line):
            errors.append(f"spec.md: criterion not written `- AC<n>: …`: {line.strip()}")
    requirements = parts.get("Non-functional requirements", "")
    check_requirements(requirements, errors)
    cases = [case for name in ("Scenarios", "Errors and edge cases") for case in CASE.findall(parts.get(name, ""))]
    cases += CASE.findall(requirements)
    if not any(case.startswith("S") for case in cases):
        check_small_spec(parts.get("Scenarios", ""), len(criteria), errors)
    covered = ids(block) | ids(parts.get("Out of scope", ""))
    for case in cases:
        if case not in covered:
            errors.append(f"spec.md: {case} is named by no acceptance criterion and not listed under *Out of scope*")
    check_open_questions(parts.get("Open questions", ""), errors)
    return set(criteria), check_amendments(SPEC, parts, set(criteria), errors)


def check_small_spec(scenarios, count, errors):
    """A spec without scenarios: only a small feature's, which says "none" and lets its criteria be its scenarios."""
    if not NONE.match(scenarios):
        errors.append("spec.md: no scenario written `- S1: …` under *Scenarios*")
    elif count > SMALL_FEATURE_CRITERIA:
        errors.append(f"spec.md: *Scenarios* says \"none\", which only a small feature may (at most "
                      f"{SMALL_FEATURE_CRITERIA} criteria, SMALL_FEATURE_CRITERIA): write the scenarios")


def small_spec(spec):
    return bool(NONE.match(sections(spec).get("Scenarios", "")))


def check_amendment_row(name, cells, criteria, settled, errors):
    """One row of *Amendments*: (criterion, change, reason, step, decided by)."""
    shown = f"| {' | '.join(cells)} |"
    if any(empty(value) for value in cells):
        errors.append(f"{name}: *Amendments* row with an empty cell: {shown}")
        return
    named, change = ids(cells[0], "AC"), cells[1].lower()
    if not named:
        errors.append(f"{name}: *Amendments* row names no criterion: {shown}")
    if not cells[4].lower().startswith(DECIDERS):
        errors.append(f"{name}: *Amendments* row not decided by the Lead or the Product Manager: {shown}")
    kind = next((k for k in (DROPPED, WAIVED) if change.startswith(k)), None)
    if kind == WAIVED and not cells[4].lower().startswith(PRODUCT_MANAGER):
        errors.append(f"{name}: *Amendments* waives a criterion the Product Manager did not waive: {shown}")
    if kind:
        settled.update(dict.fromkeys(named, kind))
    for criterion in sorted(named):
        errors.extend(amended_criterion_errors(name, criterion, kind, criteria))


def amended_criterion_errors(name, criterion, kind, criteria):
    """A dropped criterion is no longer defined; any other amended one still is."""
    if kind == DROPPED and criterion in criteria:
        return [f"{name}: *Amendments* drops {criterion}, which is still a criterion"]
    if kind != DROPPED and criterion not in criteria:
        return [f"{name}: *Amendments* changes {criterion}, which no criterion defines (a dropped one says "
                "`dropped`)"]
    return []


def check_amendments(name, parts, criteria, errors):
    """The *Amendments* table of the file that defines the criteria (a criterion changed after approval); returns
    {criterion: `dropped` or `waived`} for the criteria it drops or waives."""
    body = parts.get("Amendments")
    settled = {}
    if body is None:
        return settled
    found = tables(body)
    if not found:
        errors.append(f"{name}: *Amendments* holds no table (Criterion, Change, Reason, Step, Decided by)")
    for header, rows in found:
        index = [column(header, wanted) for wanted in AMENDMENT_COLUMNS]
        if None in index:
            errors.append(f"{name}: the *Amendments* table needs the columns Criterion, Change, Reason, Step and "
                          "Decided by")
            continue
        for cells in amendment_rows(rows, index):
            check_amendment_row(name, cells, criteria, settled, errors)
    return settled


def amendment_rows(rows, index):
    """The cells of each *Amendments* row in the order of AMENDMENT_COLUMNS, a missing cell empty."""
    return [[row[i] if i < len(row) else "" for i in index] for row in rows]


def check_tests(plan_parts, criteria, tier, errors, settled=None):
    named = set()
    for header, rows in tables(plan_parts.get(TESTS_PER_CRITERION)):
        test = column(header, "test(s)", "tests", "test")
        test = 1 if test is None else test
        for row in rows:
            named |= ids(row[0], "AC")
            if len(row) <= test or (empty(row[test]) and tier != "trivial"):
                errors.append(f"plan.md: *Tests per criterion* row without a test name: | {' | '.join(row)} |")
    if tier == "trivial":
        return
    settled = settled or {}
    without_tests = ids(plan_parts.get(WITHOUT_TESTS, ""), "AC")
    for criterion in sorted(criteria - named - without_tests - set(settled)):
        errors.append(f"plan.md: {criterion} has no row in *Tests per criterion* (nor in *Verification without tests*)")
    for criterion in sorted(named - criteria - set(settled)):
        errors.append(f"plan.md: *Tests per criterion* names {criterion}, which no acceptance criterion defines")


def check_facts(plan_parts, errors):
    rows = [row for _, table_rows in tables(plan_parts.get("Verified facts")) for row in table_rows]
    if not rows:
        errors.append("plan.md: *Verified facts* is missing or has no row (claim, evidence, status)")
    for row in rows:
        if len(row) < 3:
            errors.append(f"plan.md: *Verified facts* row needs claim, evidence and status: | {' | '.join(row)} |")
            continue
        claim, evidence, status = row[-3], row[-2], row[-1].lower()
        if empty(evidence):
            errors.append(f"plan.md: claim without evidence in *Verified facts*: {claim}")
        if status not in STATUSES:
            errors.append(f"plan.md: *Verified facts* status must be one of {', '.join(STATUSES)}: {claim}")
        elif status == "unverified" and not evidence.lower().startswith("to verify:"):
            errors.append(f"plan.md: unverified claim without `to verify:` and its measurement: {claim}")


def check_groups(header, rows, errors):
    """Every task row names its group, and a group's rows are consecutive: steps 4–6 run one group at a time, as
    one launch per member, in table order."""
    index = column(header, "group")
    if index is None:
        errors.append("tasks.md: a task table without a *Group* column (steps 4–6 run per task group)")
        return
    owner = column(header, "owner")
    seen, previous = set(), None
    for row in rows:
        group = row[index] if len(row) > index else ""
        if empty(group):
            errors.append(f"tasks.md: task without a group: | {' | '.join(row)} | (a task of the Product Manager or "
                          f"the Lead alone goes to group {NO_CODE_GROUP})")
            continue
        if group == NO_CODE_GROUP:
            check_no_code_row(row, owner, errors)
            continue
        if group != previous and group in seen:
            errors.append(f"tasks.md: the rows of group {group} are not consecutive")
        seen.add(group)
        previous = group


def owners(text):
    """The owners an *Owner* cell names (`Product Manager, Lead` gives both), lower-case."""
    return {name.strip().lower() for name in re.split(r"[,/&]|\band\b", cell(text)) if name.strip()}


def check_no_code_row(row, owner, errors):
    """A row of group `PM` is owned by the Product Manager or the Lead alone: steps 4–6 launch no member for it."""
    names = owners(cell_at(row, owner))
    if not names or names - NO_CODE_OWNERS:
        errors.append(f"tasks.md: row {row[0]} of group {NO_CODE_GROUP} is owned by {cell_at(row, owner) or 'no one'}: "
                      "that group holds only tasks of the Product Manager and the Lead, which steps 4–6 skip")


def signatures_section(plan):
    parts = sections(plan)
    return next((body for name, body in parts.items() if name.startswith("Signatures")), "")


def states_no_api(text):
    """True when the prose of a *Signatures* section (its code spans left out) starts with "none" or says "no API",
    "no new API", "no public API changes", "no skeleton": only API_MODIFIERS may stand between "no" and "API", so "no
    other API changes" beside a listed member is no such statement."""
    words = re.findall(r"[a-z]+", SPAN.sub(" ", text).lower())
    if words[:1] == ["none"] and words[1:2] != ["of"]:
        return True
    return any(word == "no" and next(itertools.dropwhile(API_MODIFIERS.__contains__, words[index + 1:]), "")
               in NO_API_WORDS for index, word in enumerate(words))


def removed_member(prose):
    """True when the prose of a *Signatures* line states that its member is deleted or removed."""
    return bool(REMOVED_LABEL.search(prose) or REMOVED_STATEMENT.search(prose))


def signature_names(body):
    """The identifier of every backticked declaration in the plan's *Signatures* section (`Options.Kernel` and the
    Go method `func (o *Options) Kernel() string` give `Kernel`); a section that says "none" or states that the change
    adds no API gives none, also when it names private members in backticks; a line that states its member is deleted
    or removed is left out."""
    names, text = [], strip_comments(body or "")
    if states_no_api(text):
        return names
    kept = [line for line in text.splitlines() if not removed_member(SPAN.sub(" ", line))]
    for span in SPAN.findall("\n".join(kept)):
        span = GO_RECEIVER.sub("", span)
        call = re.search(r"([A-Za-z_]\w*)\s*\(", span)
        words = [w for w in re.findall(r"[A-Za-z_][\w.]*", span) if w not in DECLARATION_KEYWORDS]
        name = words[0].split(".")[-1] if words else ""
        if call:
            name = call.group(1)
        if name and name not in names:
            names.append(name)
    return names


def file_list(cell_text):
    """The paths a *Files* cell names; a note in parentheses and words without a `/` or `.` are left out."""
    text = re.sub(r"\([^)]*\)", " ", cell_text.replace("`", ""))
    return [f for f in re.split(r"[,\s]+", text) if "/" in f or "." in f.strip(".")]


def documentation_only(cell_text):
    """True when every file a *Files* cell names is documentation (Markdown or a README)."""
    files = file_list(cell_text)
    return bool(files) and all(f.lower().endswith(".md") or f.rsplit("/", 1)[-1].upper().startswith("README")
                               for f in files)


def check_lead_row(row, owner, paths, errors):
    """A task row of the Lead names only its own files (`specs/`, `docs/decisions/`)."""
    if owner is None or len(row) <= owner or row[owner].lower() != "lead":
        return
    if not all(path.startswith(LEAD_FILES) for path in file_list(paths)):
        errors.append(f"tasks.md: row {row[0]} is owned by the Lead, which writes only plans and decision records: "
                      "documentation rows are the Dev's (test documentation: the Tester's)")


def group_states(header, rows, errors):
    """{group: (skeleton or "no new API" stated, documentation rows alone)} and the text of the skeleton rows;
    a row the Lead owns outside its own files (`specs/`, `docs/decisions/`) is reported."""
    group, task = column(header, "group"), column(header, "task")
    owner, files = column(header, "owner"), column(header, "files")
    states, skeleton = {}, []
    for row in rows:
        if group is None or task is None or len(row) <= max(group, task):
            continue
        text = " ".join(row)
        is_skeleton = bool(SKELETON_ROW.match(row[task]))
        paths = row[files] if files is not None and len(row) > files else ""
        check_lead_row(row, owner, paths, errors)
        stated, docs_only = states.get(row[group], (False, True))
        states[row[group]] = (stated or is_skeleton or bool(NO_NEW_API.search(text)),
                              docs_only and documentation_only(paths))
        if is_skeleton:
            skeleton.append(text)
    return states, "\n".join(skeleton)


def check_skeleton(header, rows, signatures, errors):
    """With API in the plan's *Signatures*, every group has a skeleton row or says "no new API" (a group of
    documentation rows alone needs neither), and every signature name appears in a skeleton row. Returns the text
    of the skeleton rows."""
    states, skeleton = group_states(header, rows, errors)
    for key, (stated, docs_only) in states.items():
        if signatures and not (stated or docs_only or empty(key) or key == NO_CODE_GROUP):
            errors.append(f"tasks.md: group {key} has no *Skeleton* row and does not say \"no new API\" "
                          "(the plan's *Signatures* lists API)")
    return skeleton


def check_tasks(tasks, criteria, errors, signatures=(), dropped=frozenset()):
    named, found_column, skeleton = set(), False, ""
    for header, rows in tables(tasks):
        index = column(header, "criteria", "criterion", "tests (ac)", "ac")
        if index is None:
            continue
        found_column = True
        named |= {i for row in rows if len(row) > index for i in ids(row[index], "AC")}
        check_groups(header, rows, errors)
        skeleton += check_skeleton(header, rows, signatures, errors)
    for name in signatures:
        if not re.search(rf"(?<!\w){re.escape(name)}(?!\w)", skeleton):
            errors.append(f"tasks.md: the plan's signature `{name}` is named by no skeleton row of any group")
    if not found_column:
        errors.append("tasks.md: no table with a *Criteria* column")
    for criterion in sorted(criteria - named):
        errors.append(f"tasks.md: {criterion} is covered by no task")
    for criterion in sorted(named - criteria - dropped):
        errors.append(f"tasks.md: names {criterion}, which spec.md does not define")


def plan_tier(plan):
    """The tier the *Tier* line names, or None."""
    tier = TIER_LINE.search(plan)
    return tier.group(1) if tier else None


def areas_value(plan):
    areas = re.search(r"^Security areas touched:(.*)", plan, re.M)
    return cell(areas.group(1)) if areas else None


def check_security_areas(plan, errors):
    """The line that decides the Security plan review: "none", or the areas — never empty or left as the template."""
    value = areas_value(plan) or ""
    if NONE.match(value):
        if plan_tier(plan) == "security":
            errors.append("plan.md: tier `security` changes a security control, so *Security areas touched* "
                          "cannot be \"none\": name the area (add it to .squad/project.md if the list lacks it)")
        return
    if (empty(value) or re.match(r"(?:none|no|nothing)\b", value, re.I) or "<areas>" in value):
        errors.append("plan.md: write the line `Security areas touched: none` (exactly) or `Security areas "
                      "touched: <the areas>` (it decides the Security plan review)")


def check_plan(plan, spec, errors):
    """plan.md against the tier, the facts and the criteria; returns the criteria of the work folder and the ones
    its *Amendments* drop or waive."""
    parts = sections(plan)
    tier = TIER_LINE.search(plan)
    name = tier.group(1) if tier else None
    if name not in TIERS or tier.group(2).lstrip().startswith("|"):
        errors.append(f"plan.md: the *Tier* line must name exactly one of {', '.join(TIERS)}")
    check_security_areas(plan, errors)
    if name in CHALLENGED_TIERS and not parts.get("Options considered"):
        errors.append("plan.md: *Options considered* is missing or empty: each alternative weighed and why it lost, "
                      "or `one option: <why>` (it decides the plan challenge)")
    own = set(CRITERION.findall(parts.get(CRITERIA_SECTION, "")))
    if spec is None:
        criteria = own
        if not criteria:
            errors.append("plan.md: no acceptance criterion (`- AC1: …`) under *Acceptance criteria*")
        settled = check_amendments(PLAN, parts, criteria, errors)
    else:
        criteria, settled = check_spec(spec, errors)
        for criterion in sorted(own):
            errors.append(f"plan.md: defines {criterion}; a feature's criteria live in spec.md only")
        if small_spec(spec) and not NONE.match(areas_value(plan) or "none"):
            errors.append("spec.md: *Scenarios* says \"none\", which a feature that touches a security area may "
                          "not: write the scenarios")
    check_tests(parts, criteria, name, errors, settled)
    check_manual_owners(parts, plan, errors)
    check_verification_kinds(parts, errors)
    check_facts(parts, errors)
    return criteria, settled


def review_members(plan):
    """The members of the tier's review round (*Tiers*): Security alone on `patch/security`, the Reviewer and Security
    on `security`, the Reviewer on every other tier."""
    tier = TIER_LINE.search(plan)
    name = tier.group(1) if tier else ""
    if tier and tier.group(2).lstrip().startswith("/security"):
        name += "/security"
    return {"patch/security": ("Security",), "security": ("Reviewer", "Security")}.get(name, ("Reviewer",))


def check_manual_owners(parts, plan, errors):
    """A `manual:` check names only a member of the tier's review round, which runs it in step 8; any other member never
    reviews this run's diff."""
    members = review_members(plan)
    for criterion, (kind, check, _, _) in sorted(planned_verifications(parts).items()):
        owner = manual_owner(check) if kind == "manual" else None
        if owner and owner not in members and not tester_private_check(check):
            errors.append(f"plan.md: {criterion}: the `manual:` check names {owner}, which reviews no diff on this "
                          f"tier ({', '.join(members)} does): name a member of the review round or the Product Manager")


def check_verification_kinds(parts, errors):
    """A criterion verified two ways is reported, since the matrix keeps only the *Tests per criterion* row; in a plan
    without production or test code, which writes no test, a *Tests per criterion* cell that names no kind names
    tests the test files already hold — `check (below)` would read as a test name."""
    conflicts = verification_conflicts(parts)
    for criterion, first, other in row_conflicts(parts):
        errors.append(f"plan.md: {criterion} has *Tests per criterion* rows of two kinds, {first[0]} ({first[1]}) and "
                      f"{other[0]} ({other[1]}): keep one kind")
    for criterion, row, line in conflicts:
        errors.append(f"plan.md: {criterion} is verified as {row[0]} under *Tests per criterion* ({row[1]}) and as "
                      f"{line[0]} under *Verification without tests* ({line[1]}): keep one")
    if parts.get(WITHOUT_TESTS):
        check_existing_tests(parts, {conflict[0] for conflict in conflicts}, errors)


def check_existing_tests(parts, reported, errors):
    """In a plan without production or test code, every test a *Tests per criterion* cell names exists already
    (criteria `reported` as verified two ways left out)."""
    units = {criterion: verification for criterion, verification in test_rows(parts).items()
             if verification[0] == "unit" and criterion not in reported}
    sources = test_sources({path for _, _, _, paths in units.values() for path in paths}) if units else {}
    for criterion in sorted(units, key=criterion_number):
        _, text, names, _ = units[criterion]
        absent = [name for name in names if not any(name in source for source in sources.values())]
        if absent:
            errors.append(f"plan.md: {criterion}: the *Tests per criterion* cell `{text}` names no kind (`CI:`, "
                          f"`manual:`, `after merge:`, `check:`), and no test file holds {', '.join(absent)}, while the "
                          "plan writes no test (*Verification without tests*): write its kind, or verify it under "
                          "*Verification without tests* alone")


def criterion_number(criterion):
    return int(criterion[2:])


def check_spec_only(folder):
    """Findings for `spec.md` alone (step 2, before the plan is written)."""
    errors = []
    spec = read(os.path.join(folder, SPEC), errors)
    if spec is None:
        return ["spec.md is missing"], []
    criteria, _ = check_spec(spec, errors)
    check_placeholders(SPEC, spec, errors)
    check_control_characters(folder, errors)
    words = sum(len(line.split()) for line in outside_notes(strip_comments(spec).splitlines()))
    limit = min(SPEC_MAX_WORDS, SPEC_BASE_WORDS + SPEC_WORDS_PER_CRITERION * len(criteria))
    if words > limit:
        return errors, [f"spec.md has {words} words, over {limit} for {len(criteria)} criteria (SPEC_BASE_WORDS "
                        f"{SPEC_BASE_WORDS} + SPEC_WORDS_PER_CRITERION {SPEC_WORDS_PER_CRITERION} per criterion, at "
                        f"most SPEC_MAX_WORDS {SPEC_MAX_WORDS}), and every later launch reads it: "
                        "keep one scenario per behavior a user can tell apart and only the edge cases that change "
                        "what the user sees, and link the issue, an area document or a record instead of restating "
                        "it"]
    return errors, []


def check_control_characters(folder, errors):
    """No Markdown file of the work folder carries a control character: `scope-check.py` would reject it only in
    the docs step, after every member has read the plan."""
    for name in sorted(os.listdir(folder)):
        path = os.path.join(folder, name)
        if name.endswith(".md") and os.path.isfile(path):
            found = control_characters(read(path, []) or "")
            if found:
                errors.append(f"{name}: control characters {', '.join(found)} (write them as text escapes)")


def check(folder, approved=False):
    """All findings for the work folder, and the warnings; `approved`: the run is past the plan (step 4 or later), so
    the plan's size is a warning only."""
    errors, warnings = [], []
    check_control_characters(folder, errors)
    plan = read(os.path.join(folder, PLAN), errors)
    spec = read(os.path.join(folder, SPEC), errors)
    if plan is None:
        return ["plan.md is missing (tiers docs and patch write none: there is nothing to check)"], warnings
    criteria, settled = check_plan(plan, spec, errors)
    dropped = {criterion for criterion, kind in settled.items() if kind == DROPPED}
    for name, text in ((PLAN, plan), (SPEC, spec)):
        if text is not None:
            check_placeholders(name, text, errors)
    if spec is not None:
        tasks = read(os.path.join(folder, "tasks.md"), errors)
        if tasks is None:
            errors.append("tasks.md is missing")
        else:
            check_tasks(tasks, criteria, errors, signature_names(signatures_section(plan)), dropped)
            check_placeholders("tasks.md", tasks, errors)
    check_plan_size(plan, errors, warnings, approved)
    check_area_sizes(plan, warnings)
    check_project_growth(plan, warnings)
    check_early_pr(plan, warnings)
    return errors, warnings


def signed_words(adds):
    """The words a `+N words` or `-N words` match of *Areas* adds (negative: removes), or None without a match."""
    if adds is None:
        return None
    return int(adds.group("n").replace(",", "")) * (1 if adds.group("plus") else -1)


def base_words(path):
    """The words of the file on the merge base with BASE_REF (0 when the merge base lacks it), or None without a merge
    base."""
    base = git_output("merge-base", BASE_REF, "HEAD").strip()
    if not base:
        return None
    if not git_output("cat-file", "-t", f"{base}:{path}").strip():
        return 0
    return len(git_output("show", f"{base}:{path}").split())


def area_size_warning(path, adds):
    """The warning for one area document a line of *Areas* names, or None: its size plus the words the plan says the
    change adds passes AREA_MAX_WORDS, or its current size is within AREA_HEADROOM of it with no such statement. The
    stated words are added to the size on the merge base, so a document the Dev has written already is not counted
    with its new words twice (Censio#252); without a merge base, to the current size."""
    if not os.path.isfile(path):
        return None
    current = len(read(path, []).split())
    added = signed_words(adds)
    before = base_words(path) if adds else None
    size = current if before is None else before
    if size + (added or 0) <= (AREA_MAX_WORDS if adds else AREA_MAX_WORDS - AREA_HEADROOM):
        return None
    states = f"{current} words now" if before is None else f"{before} words on the merge base"
    states += f" and {added} added" if adds else ""
    return (f"plan.md: {path} has {states} (AREA_MAX_WORDS {AREA_MAX_WORDS}): plan the split into a new area document "
            "now (name and scope for the index, in the spec's Area documents), or state the words the change adds on "
            "the line (`+N words`, or `-N words` when it shrinks)")


EARLY_PR_NAMED = re.compile(r"\bearly draft pr\b", re.I)
EARLY_PR_LINE = re.compile(r"^\s*(?:[-*]\s*)?Early draft PR:\s*(?:yes|no)\b", re.I)


def early_pr_unstated(plan):
    """True when the Lead's own text names an early draft PR in prose but no line of its own states `Early draft PR:
    yes` or `: no`: the template's line `Early draft PR: no`, kept unchanged, counts as unset then (#464), since the
    prose may ask for one. The sections of NOTES_HEADING are no prose of the Lead's (#474). `squad-next.py` asks the
    Lead for the line; a plan that declines writes `Early draft PR: no — <why>`, which is its own line."""
    lines = [line for line in outside_notes(strip_comments(plan).splitlines())
             if line.strip() and line.strip() not in template_lines()]
    if any(EARLY_PR_LINE.match(line) for line in lines):
        return False
    return any(EARLY_PR_NAMED.search(line) for line in lines)


def check_early_pr(plan, warnings):
    """A warning when the plan names an early draft PR in prose without a line of its own `Early draft PR: yes` or
    `: no` (`early_pr_unstated`): `squad-next.py` reads only that line (`.squad/routing.md`, *Early draft PR*)."""
    if early_pr_unstated(plan):
        warnings.append("plan.md: names an early draft PR in prose; state it as a line `Early draft PR: yes`, or "
                        "`Early draft PR: no — <why>` where it declines (the template's bare `: no` line counts as "
                        "unset next to such prose; `.squad/routing.md`, *Early draft PR*), the only form squad-next.py "
                        "reads")


def area_sizes(plan):
    """One line per area document the plan's *Areas* names, with its measured size: the figure a plan states comes from
    here, not from an estimate (Censio#389)."""
    paths = sorted({path for line in sections(plan).get("Areas", "").splitlines() for path in AREA_PATH.findall(line)})
    lines = []
    for path in (path for path in paths if os.path.isfile(path)):
        before = base_words(path)
        on_base = "" if before is None else f", {before} on the merge base"
        lines.append(f"Area size: {path} has {len(read(path, []).split())} words{on_base} (limit {AREA_MAX_WORDS})")
    return lines


def check_area_sizes(plan, warnings):
    """A warning for every area document the plan's *Areas* names that `area_size_warning` reports: the split into a new
    area document is planned and in the spec's *Area documents* from the start, not found by `decision-check.py` once
    the documentation is written (Censio#38)."""
    for line in sections(plan).get("Areas", "").splitlines():
        adds = AREA_ADDS.search(line)
        found = (area_size_warning(path, adds) for path in sorted(set(AREA_PATH.findall(line))))
        warnings.extend(warning for warning in found if warning)


# The end of a path in a line of the plan: a count before the next path states that file's growth (#474); in any case
# and before any character but a letter or digit (`UNIT_TESTS.MD`, `_.squad/project.md_`), so `.mdx` and `.mdc` are no
# such end (#505).
LINE_PATH = re.compile(r"\.md(?![a-z\d])", re.I)


# A line that says the *Test doubles* stay as they are ("Test doubles unchanged"): the count of the line is another part's.
UNCHANGED = re.compile(r"^[`*_)\s]*(?:are\s+|stay\s+|remain\s+)?(?:unchanged|untouched|no change)\b", re.I)


def growth_count(line, match):
    """The words the line says the matched file (or *Test doubles*) gains, or None: the count after its name, before
    the next path (#474; after *Test doubles* before one between `docs/UNIT_TESTS.md` and the name, #504); none when
    the line says the name stays unchanged; then a count between the file's `.md` and *Test doubles*; then, without a
    count before the next path (a pointer that links an area document, then its count), the first count after it; and
    without one after it, a count before its name when no other path stands before it (`| +250 words |
    .squad/project.md | pointer to docs/areas/x.md |`; the count after `docs/areas/storage.md (+300 words), ` is that
    file's)."""
    after = line[match.end():]
    following = LINE_PATH.search(after)
    own = AREA_ADDS.search(after[:following.start()] if following else after)
    if own:
        return signed_words(own)
    if UNCHANGED.match(after):
        return None
    name_end = LINE_PATH.search(line, match.start())
    between = AREA_ADDS.search(line[name_end.end():match.end()]) if name_end and name_end.end() < match.end() else None
    added = signed_words(between or AREA_ADDS.search(after))
    before = line[:match.start()]
    if added is None and LINE_PATH.search(before) is None:
        added = signed_words(AREA_ADDS.search(before))
    return added


# What may stand between another path and its own count (`docs/areas/x.md` (+300 words), `| docs/areas/x.md | +300
# words |`): a count after anything else stands between two paths and is assigned to neither (#502).
ATTACHED = re.compile(r"^[`*_\s]*+(?:[(|][`*_\s]*+)?$")


# A break between two statements of a plan line (`;` or the end of a sentence): a count before it belongs to the path
# before it, whatever the line goes on to name (#525).
BREAK = re.compile(r";|[.!?]\s")


def unassigned_count(line, match):
    """The words of a count that stands between another path and the matched name without belonging to that path
    (`Pointer in docs/areas/x.md; +250 words to .squad/project.md`), or None: such a count can be either file's, so
    the plan writes it as `path (+N words)` after the name it belongs to (#502). A count followed by a `;` or the end of
    a sentence before the name is the earlier path's (`docs/areas/x.md gains a section (+300 words); .squad/project.md:
    a pointer`), and a line that says the name stays unchanged has no count of it (#525)."""
    if UNCHANGED.match(line[match.end():]):
        return None
    before = line[:match.start()]
    paths = list(LINE_PATH.finditer(before))
    if not paths:
        return None
    segment = before[paths[-1].end():]
    count = AREA_ADDS.search(segment)
    if count is None or ATTACHED.match(segment[:count.start()]) or BREAK.search(segment, count.end()):
        return None
    return count.group(0)


def growth_warnings(line):
    """The warnings for a line of the plan that states `.squad/project.md` or the *Test doubles* of
    `docs/UNIT_TESTS.md` gain more words than their limit (GROWTH_LIMITS), each read with `growth_count`, and for a
    count it cannot assign to either (`unassigned_count`)."""
    found = []
    for pattern, label, name, limit in GROWTH_LIMITS:
        match = pattern.search(line)
        added = growth_count(line, match) if match else None
        loose = unassigned_count(line, match) if match and added is None else None
        if loose:
            found.append(f"plan.md: the count `{loose}` on the line that names {label} stands after another path, so "
                         "it belongs to neither: write each file's growth after its own name, `path (+N words)` "
                         "(specs/_template/plan.md)")
        if added is not None and added > limit:
            found.append(f"plan.md: {label} (+{added} words) passes {name} {limit}: plan the new entries as pointers "
                         "that name the files and link the area document or decision record, within the limit "
                         "(.squad/routing.md, *Scope of a product PR*)")
    return found


def check_project_growth(plan, warnings):
    """A warning for every line of the plan that `growth_warnings` reports."""
    for line in strip_comments(plan).splitlines():
        warnings.extend(growth_warnings(line))


def template_lines():
    """The non-empty lines of the repository's plan template, stripped."""
    text = read(TEMPLATE_PLAN, []) if os.path.isfile(TEMPLATE_PLAN) else None
    return {line.strip() for line in (text or "").splitlines() if line.strip()}


def counted_words(plan):
    """The Lead's own words in the plan: not its HTML comments, not a line kept verbatim from the template (a
    heading, a table header, guidance), and not the sections of NOTES_HEADING: the *Challenge notes* and *Security
    notes* the orchestrator appends after the Lead has sized the plan, and the *Challenge* and *Security review* the
    Lead answers them in and leaves as they are in every later launch (Censio#156)."""
    template = template_lines()
    return sum(len(line.split()) for line in outside_notes(strip_comments(plan).splitlines())
               if line.strip() not in template)


def plan_limit(tier):
    """The word limit of a plan of the tier: PLAN_MAX_WORDS per tier (a tier it lacks takes the default), or one
    number for every tier; the highest when the *Tier* line names no tier (its own finding)."""
    limits = dict(PLAN_LIMITS)
    limits.update(PLAN_MAX_WORDS if isinstance(PLAN_MAX_WORDS, dict) else dict.fromkeys(TIERS, PLAN_MAX_WORDS))
    return limits.get(tier, max(limits.values()))


def check_plan_size(plan, errors, warnings, approved=False):
    """A plan within its tier's PLAN_MAX_WORDS, or up to twice that with a `Plan size:` line that says why; an approved
    plan's size is a warning, since a limit a later merge brought cannot reopen it."""
    words, tier = counted_words(plan), plan_tier(plan)
    limit = plan_limit(tier)
    if words <= limit:
        return
    match = PLAN_SIZE.search(plan)
    reason = match.group(1).strip() if match and not empty(cell(match.group(1))) else None
    shown = f"PLAN_MAX_WORDS {limit} for tier {tier}"
    if approved:
        warnings.append(f"plan.md has {words} words ({shown}), approved: the limit applies while the plan is written, "
                        "not to the approved plan")
    elif words > 2 * limit:
        errors.append(f"plan.md has {words} words, over twice {shown}: split the scope into separate issues the plan "
                      "can describe within the limit")
    elif reason and "<" not in reason:
        warnings.append(f"plan.md has {words} words ({shown}), justified: {reason}")
    else:
        errors.append(f"plan.md has {words} words ({shown}), and every member reads it: size it to the change, "
                      "move settled material (answered challenge entries, facts verified in earlier rounds) into the "
                      "decision record or into Documentation updates for the Dev and cut what the code, the spec or a "
                      "record already says; "
                      "a scope that really needs more says why in a `Plan size:` line under the header")


def git_output(*args):
    """The output of a read-only git command, or "" when git fails or is missing."""
    try:
        result = subprocess.run(["git", *args], capture_output=True, text=True, check=False)
    except OSError:
        return ""
    return result.stdout if result.returncode == 0 else ""


LISTED = re.compile(r"\s*(?:(?:[,;/]|<br\s*/?>|\band\b|\bor\b)\s*)*", re.I)
SPAN = re.compile(r"`([^`\n]+)`")


def listed_spans(text):
    """The code spans of a cell that name tests: the first one and each one a list separator (`,`, `;`, `/`, `<br>`,
    "and", "or") leads to, a parenthesised remark and the spans in it left aside; a span the description mentions
    (hold ``WebPort`` with a listener) names no test (Vandox#414). When every span sits in a remark, the first one."""
    spans = SPAN.findall(text)
    numbers = iter(range(len(spans)))
    masked = SPAN.sub(lambda _: f"\0{next(numbers)}\0", text)
    while (stripped := re.sub(r"\([^()]*\)", "", masked)) != masked:
        masked = stripped
    listed, end = [], None
    for match in re.finditer(r"\0(\d+)\0", masked):
        if end is None or LISTED.fullmatch(masked[end:match.start()]):
            listed.append(spans[int(match.group(1))])
        end = match.end()
    return listed or spans[:1]


# A code span that names a source file (`CatalogDocumentReaderTests.cs`, `internal/x/parse_test.go`), not a test.
# A test name in more test files than this names no test of its own (`--matrix`, #486).
MATRIX_MAX_FILES = 3
SOURCE_FILE = re.compile(r"^[\w./-]*\w\.(?:cs|vb|fs|go|py|ts|tsx|js|jsx|mjs|cjs|java|kt|rs|rb|sh|ps1|swift)$")


# A code span read as a test name is an identifier, possibly shortened with an ellipsis: `{}` or `[1]` is a value.
TEST_IDENTIFIER = re.compile("\u2026?[^\\W\\d]\\w*\u2026?")


def test_names(text):
    """The test names of a *Test(s)* cell: its listed code spans when it has any (prose around them is no name), else
    its comma-separated parts; a qualified name (`ExportTests.Writes`, a Go subtest `TestParse/empty`) by the name a
    test file declares, a shortened one (`…ArchiveUsed`, `ReaderLoad...`) by the part that is written out, a call
    (`Read(...)`, `Read()`) by its name, and a file name (`ReaderTests.cs`) as it is: it names that file, not a test
    (Censio#164: its extension `cs` matched every C# file, an argument list `(...)` every file with a call)."""
    spans = listed_spans(text)
    parts = spans if spans else re.split(r"[,;]", text)
    names = []
    for part in parts:
        # A quoted code span is an input value of the row, not a test name (`"v1.44"`, DockerUpdateGuard#749).
        if spans and part.strip().strip("`").strip().startswith(('"', "'")):
            continue
        name = part.strip().strip("`'\"").strip()
        if SOURCE_FILE.match(name):
            names.append(name)
            continue
        name = bare_name(name)
        if name.strip("\u2026") and not (spans and not TEST_IDENTIFIER.fullmatch(name)):
            names.append(name)
    return names


def bare_name(name):
    """A test name without its call parentheses or qualifier, a `...` as one ellipsis."""
    name = re.sub(r"\([^()]*\)$", "", name).replace("...", "\u2026").strip()
    if name and " " not in name:
        name = name.split("/")[0].rsplit(".", 1)[-1]
    return name


def row_verification(text, paths):
    """(kind, tests or check, test names, test files) of one *Tests per criterion* cell, its code spans kept."""
    plain = cell(text)
    kind = KIND.match(plain)
    if kind:
        return KINDS[kind.group(1).lower()], plain[kind.end():].strip(), [], paths
    if empty(plain) or plain.lower().startswith("none"):
        return "review", "none (no tests first)", [], paths
    return "unit", text, test_names(text), paths


def cell_at(row, index):
    return row[index] if index is not None and len(row) > index else ""


def criterion_rows(parts):
    """{criterion: [(kind, tests or check, test names, test files) of each of its *Tests per criterion* rows]}."""
    planned = {}
    for header, rows in tables(parts.get(TESTS_PER_CRITERION), keep=True):
        header = [cell(name) for name in header]
        test = column(header, "test(s)", "tests", "test")
        test = 1 if test is None else test
        files = column(header, "test file", "test files", "file", "files")
        for row in rows:
            verification = row_verification(cell_at(row, test), file_list(cell_at(row, files)))
            for criterion in ids(row[0], "AC"):
                planned.setdefault(criterion, []).append(verification)
    return planned


def merged(rows):
    """One verification for the rows of a criterion: a row that names no verification ("none" on tier `trivial`)
    yields to the others; rows of the first one's kind join their cells, test names and files (DockerUpdateGuard#171,
    Censio#353). A row of another kind is reported by `row_conflicts`."""
    stated = [row for row in rows if row[0] != "review"] or rows
    same = [row for row in stated if row[0] == stated[0][0]]
    texts, names, files = [], [], []
    for _, text, row_names, row_files in same:
        texts += [text] if text not in texts else []
        names += [name for name in row_names if name not in names]
        files += [path for path in row_files if path not in files]
    return same[0][0], "; ".join(texts), names, files


def test_rows(parts):
    """{criterion: (kind, tests or check, test names, test files)} of the plan's *Tests per criterion*."""
    return {criterion: merged(rows) for criterion, rows in criterion_rows(parts).items()}


def row_conflicts(parts):
    """[(criterion, its first verification, one of another kind)] among its *Tests per criterion* rows."""
    conflicts = []
    for criterion, rows in criterion_rows(parts).items():
        stated = [row for row in rows if row[0] != "review"]
        conflicts += [(criterion, stated[0], row) for row in stated[1:] if row[0] != stated[0][0]][:1]
    return conflicts


def without_tests_rows(parts):
    """[(criterion, (kind, check, no test names, no test files))] of the plan's *Verification without tests*: the
    criteria a line starts with (`- AC1, AC2: …`), or every one it names when it starts with none."""
    found = []
    for line in parts.get(WITHOUT_TESTS, "").splitlines():
        lead = LEADING_IDS.match(line)
        named = ids(lead.group(0), "AC") if lead else set()
        verification = without_tests_verification(LEADING_IDS.sub("", line).strip())
        found += [(criterion, verification) for criterion in sorted(named or ids(line, "AC"), key=criterion_number)]
    return found


def planned_verifications(parts):
    """{criterion: (kind, tests or check, test names, test files)}: its *Tests per criterion* row, else its first
    *Verification without tests* line; a row that names no test ("none" on tier `trivial`) yields to such a line."""
    rows = test_rows(parts)
    planned = {criterion: row for criterion, row in rows.items() if row[0] != "review"}
    for criterion, verification in without_tests_rows(parts):
        planned.setdefault(criterion, verification)
    for criterion, row in rows.items():
        planned.setdefault(criterion, row)
    return planned


def verification_conflicts(parts):
    """[(criterion, its *Tests per criterion* verification, a *Verification without tests* one of another kind)]."""
    rows = test_rows(parts)
    return [(criterion, rows[criterion], line) for criterion, line in without_tests_rows(parts)
            if criterion in rows and rows[criterion][0] not in ("review", line[0])]


def without_tests_verification(text):
    """(kind, check, no test names, no test files) of a *Verification without tests* line; `check` by default."""
    kind = KIND.match(text)
    if kind:
        return KINDS[kind.group(1).lower()], text[kind.end():], [], []
    return "check", text, [], []


def test_sources(paths):
    """{path: text} of the test files: the test paths of squad_settings.py and the files the plan names."""
    pathspecs = getattr(settings, "COVERAGE_TEST_PATHSPECS", getattr(settings, "COVERAGE_EXCLUDES", []))
    listed = git_output("ls-files", "--cached", "--others", "--exclude-standard", "--", *pathspecs).splitlines() \
        if pathspecs else []
    sources = {}
    for path in sorted({p for p in listed if p.strip()} | set(paths)):
        text = read(path, []) if os.path.isfile(path) else None
        if text:
            sources[path] = text
    return sources


def changed_files():
    """The files the branch changes against its merge base with BASE_REF, uncommitted and untracked ones included,
    and whether that merge base was found (without it: the uncommitted and untracked files only)."""
    base = git_output("merge-base", BASE_REF, "HEAD").strip()
    changed = git_output("-c", QUOTE_PATHS, "diff", "--name-only", "--no-renames", base or "HEAD", "--").splitlines()
    untracked = git_output("-c", QUOTE_PATHS, "ls-files", "--others", "--exclude-standard").splitlines()
    return {path for path in changed + untracked if path.strip()}, bool(base)


def added_text(path, text, base):
    """The lines of a changed test file that the branch adds against its merge base; an untracked file's whole text."""
    if not git_output("ls-files", "--", path).strip():
        return text
    diff = git_output("diff", "-U0", "--no-renames", base, "--", path).splitlines()
    return "\n".join(line[1:] for line in diff if line.startswith("+") and not line.startswith("+++"))


def carriers(criterion, verification, sources, changed):
    """The test files that carry the criterion: the ones that name one of its tests; when none does, the files its row
    names that carry its id (not as part of a longer word or number); when none of those does either, the files the
    branch changes that carry it. When the row names tests and none exists, the id counts only in
    lines the branch adds. The id alone is the last resort: an earlier feature's tests in a file the branch
    touches carry the same `AC4` (Censio#137, Censio#140), and the id in a file the branch leaves alone belongs to the
    test of an earlier change."""
    _, _, names, files = verification
    named, _ = named_carriers(names, sources)
    if named:
        return named
    pattern = re.compile(rf"(?<![A-Za-z0-9]){criterion}(?![0-9])")
    # A row that names tests none of which exists: only an id the branch itself wrote counts, never the category of an
    # earlier change's test (Censio#315).
    with_id = [path for path, text in sources.items() if pattern.search(text)]
    if names and with_id:
        base = git_output("merge-base", BASE_REF, "HEAD").strip() or "HEAD"
        with_id = [path for path in with_id if pattern.search(added_text(path, sources[path], base))]
    return [path for path in with_id if path in files] or [path for path in with_id if path in changed]


def names_test(name, path, text):
    """True when a test name of a cell names this test file: a file name by its path, a test by the file's text as a
    whole identifier, a shortened one (`…QuotesCommas`, `ReaderLoad…`) as the end or the start of one (#486: a part of
    an identifier matched every file that holds it)."""
    if SOURCE_FILE.match(name):
        return path == name or path.endswith("/" + name.lstrip("./"))
    written = name.strip("\u2026")
    before = r"" if name.startswith("\u2026") else r"(?<![\w])"
    after = r"" if name.endswith("\u2026") else r"(?![\w])"
    return re.search(before + re.escape(written) + after, text) is not None


def named_carriers(names, sources):
    """(the test files that hold one of the named tests, the names found in more than MATRIX_MAX_FILES files): a test is
    declared in one file, so a name that many files hold names no test of its own and lists none of them (#486)."""
    named, ambiguous = [], []
    for name in names:
        found = [path for path, text in sources.items() if names_test(name, path, text)]
        if len(found) > MATRIX_MAX_FILES and not SOURCE_FILE.match(name):
            ambiguous.append(name)
        else:
            named += [path for path in found if path not in named]
    return named, ambiguous


def manual_owner(check):
    """The squad member a `manual:` check names as the one who runs it (MANUAL_MEMBERS, or one of NON_REVIEW_MEMBERS,
    which `check_manual_owners` refuses), or None for the Product
    Manager's manual test: one that names the Product Manager, or nobody."""
    if MANAGER_NAMED.search(check):
        return None
    return next((member for member in MANUAL_MEMBERS + NON_REVIEW_MEMBERS if re.search(rf"\b{member}\b", check)), None)


def tester_private_check(check):
    """True when a `manual:` check is the Tester's own run over a private input: it names the Tester and the input that
    stays out of the repository (`.squad/routing.md`, *Criteria verified only in CI*; `squad-next.py` names the launch)."""
    return bool(re.search(r"\bTester\b", check)) and bool(PRIVATE_INPUT.search(check))


def prose_manual_checks(plan):
    """The Lead's own lines outside the verification sections that name a manual check by the Product Manager (Censio
    #191: a manual-verification paragraph the matrix does not hold); a negated line ("no manual test") names none."""
    parts = sections(plan)
    skipped = {line.strip() for name in (TESTS_PER_CRITERION, WITHOUT_TESTS)
               for line in (parts.get(name) or "").splitlines()} | template_lines()
    return [line.strip() for line in outside_notes(strip_comments(plan).splitlines())
            if line.strip() and line.strip() not in skipped and PROSE_MANUAL.search(line)
            and MANAGER_NAMED.search(line) and not NEGATED.search(line)]


def unit_row_results(criterion, rows, sources, changed):
    """(the test files of every unit row, the first row none carries or None). With several rows, a row that names test
    files takes the criterion id only from them: another row's test would carry it too."""
    found = []
    for row in rows:
        carried = carriers(criterion, row, sources, frozenset() if len(rows) > 1 and row[3] else changed)
        if not carried:
            return found, row
        found += [path for path in carried if path not in found]
    return found, None


def matrix_row(criterion, planned, settled, sources, head, changed=frozenset(), rows=()):
    """(the row's cells, whether it is MISSING)."""
    if criterion in settled:
        return [criterion, settled[criterion], "\u2014", RESULTS[settled[criterion]]], False
    if criterion not in planned:
        return [criterion, "\u2014", "\u2014", "MISSING: no test or verification in plan.md"], True
    kind, check, names, _ = planned[criterion]
    if kind == "manual" and tester_private_check(check):
        return [criterion, kind, check, "to record: the Tester's row of step 6 over the private input"], False
    if kind == "manual" and manual_owner(check):
        return [criterion, kind, check, f"to record: {manual_owner(check)}'s verdict row of step 8"], False
    if kind != "unit":
        return [criterion, kind, check, RESULTS[kind]], False
    units = [row for row in rows if row[0] == "unit"] or [planned[criterion]]
    found, lacking = unit_row_results(criterion, units, sources, changed)
    if not lacking:
        return [criterion, kind, check, f"pass on `{head}`: {', '.join(found)}"], False
    names = lacking[2]
    _, ambiguous = named_carriers(names, sources)
    if ambiguous:
        return [criterion, kind, check, f"to record: {', '.join(ambiguous)} is in more than {MATRIX_MAX_FILES} test "
                                        "files, no test of its own: the result of the named test"], False
    listed = ", ".join(names) or "a test of the row"
    return [criterion, kind, check, f"MISSING: no test file names {listed}, and none its row names or the "
                                    f"branch changes carries {criterion}"], True


def conflict_row(criterion, row, line):
    """The matrix row of a *Verification without tests* line of another kind than the criterion's test row."""
    return [criterion, line[0], line[1], f"CONFLICT: *Tests per criterion* verifies it as {row[0]}; the Lead keeps one"]


def doubled_row(criterion, first, other):
    """The matrix row of a second *Tests per criterion* row of another kind than the criterion's first one."""
    return [criterion, other[0], other[1], f"CONFLICT: another *Tests per criterion* row verifies it as {first[0]}; "
                                           "the Lead keeps one kind"]


# A `7 Manual test` row of log.md (`| <date> | 7 Manual test | <member> | <result> |`) and a criterion's verdict in
# its result (`AC9 PASS`, `AC9: FAIL – …`, as `squad-next.py` asks for it): the matrix takes the Product Manager's
# result from the log, which no line of plan.md can state (Vandox#523).
MANUAL_STEP = re.compile(r"7\s+manual test\b", re.I)
CELL_SEPARATOR = re.compile(r"(?<!\\)\|")
MANUAL_ID = re.compile(r"\bAC\d+\b")
MANUAL_VERDICT = r"\b{}\b[\s:*`=\u2013\u2014-]*\b(PASS|FAIL)(?:ED|ES|S)?\b"


def manual_results(folder):
    """{criterion: "PASS" or "FAIL"} from the last `7 Manual test` row of the work folder's log.md that names the
    criterion with a verdict; empty without a log."""
    path = os.path.join(folder, "log.md")
    if not os.path.isfile(path):
        return {}
    with open(path, encoding="utf-8-sig") as handle:
        cells = [CELL_SEPARATOR.split(line.strip())[1:-1] for line in handle if line.strip().startswith("|")]
    rows = [row[3] for row in cells if len(row) >= 4 and MANUAL_STEP.match(row[1].strip())]
    found = {}
    for result in rows:
        for criterion in set(MANUAL_ID.findall(result)):
            verdict = re.search(MANUAL_VERDICT.format(re.escape(criterion)), result)
            if verdict:
                found[criterion] = verdict.group(1)
    return found


def with_manual_result(cells, results):
    """The row with the Product Manager's manual result from log.md (`manual_results`) in place of `to record`."""
    if cells[1] == "manual" and cells[3] == RESULTS["manual"] and cells[0] in results:
        verdict = "pass" if results[cells[0]] == "PASS" else "FAIL"
        return cells[:3] + [f"{verdict}: the `7 Manual test` row of log.md"]
    return cells


def matrix_table(folder):
    """The verification matrix of the work folder as Markdown lines, the number of MISSING rows and the number of
    CONFLICT rows."""
    errors = []
    plan = read(os.path.join(folder, PLAN), errors)
    if plan is None:
        return ["plan.md is missing (tiers docs and patch have no matrix: result.md holds their criteria)"], \
            1, 0
    spec = read(os.path.join(folder, SPEC), errors)
    parts = sections(plan)
    if spec is None:
        criteria = set(CRITERION.findall(parts.get(CRITERIA_SECTION, "")))
        settled = check_amendments(PLAN, parts, criteria, errors)
    else:
        criteria, settled = check_spec(spec, errors)
    planned = planned_verifications(parts)
    conflicts = verification_conflicts(parts)
    doubled = row_conflicts(parts)
    per_row = criterion_rows(parts)
    sources = test_sources({path for _, _, _, paths in planned.values() for path in paths})
    changed, based = changed_files()
    head = git_output("log", "-1", "--format=%h", "--", ".", ":(exclude)specs").strip() or "the working tree"
    lines = [f"Verification matrix of {os.path.basename(folder)} on `{head}`", "",
             "| Criterion | Verification | Tests or check | Result |", "| --- | --- | --- | --- |"]
    missing = 0
    manual = manual_results(folder)
    for criterion in sorted(criteria | set(settled), key=criterion_number):
        cells, absent = matrix_row(criterion, planned, settled, sources, head, changed, per_row.get(criterion, ()))
        cells = with_manual_result(cells, manual)
        missing += absent
        rows = [cells] + [conflict_row(*conflict) for conflict in conflicts if conflict[0] == criterion] \
            + [doubled_row(*conflict) for conflict in doubled if conflict[0] == criterion]
        lines += ["| " + " | ".join(value.replace("|", "\\|") for value in row) + " |" for row in rows]
    if not based:
        lines += ["", f"Note: no merge base with {BASE_REF} (fetch it): a criterion id counted only in the test files "
                  "its row names and the uncommitted or untracked ones"]
    return lines, missing, len(conflicts) + len(doubled)


def matrix(folder):
    """The verification matrix of the work folder as Markdown lines, and the number of MISSING rows."""
    lines, missing, _ = matrix_table(folder)
    return lines, missing


def record_on_base(path):
    """Whether BASE_REF has the decision record: an extended record, not a new one."""
    return bool(git_output("cat-file", "-t", f"{BASE_REF}:{path}").strip())


def challenge_verdict(plan, on_base=record_on_base):
    """(due, reason): the trigger of *Plan challenge* in `.squad/routing.md`, read from the plan."""
    tier = plan_tier(plan)
    if tier not in CHALLENGED_TIERS:
        return False, f"tier {tier} is never challenged"
    if tier == "security":
        return True, "tier security"
    parts = sections(plan)
    if parts.get(WITHOUT_TESTS):
        return False, "no production code (*Verification without tests*)"
    options = parts.get("Options considered", "")
    if options and not ONE_OPTION.match(options):
        return True, "*Options considered* names an alternative"
    new = [path for path in dict.fromkeys(RECORD.findall(parts.get("Decision records", ""))) if not on_base(path)]
    if new:
        return True, f"new decision record {', '.join(new)}"
    return False, "one option and no new decision record"


def print_matrix(folder):
    lines, missing, conflicts = matrix_table(folder)
    print("\n".join(lines))
    failures = ([f"{missing} criterion(s) MISSING — the Tester writes their tests (mode `coverage`)"] if missing else []) \
        + ([f"{conflicts} CONFLICT row(s) — the Lead keeps one verification per criterion (mode `revise`)"]
           if conflicts else [])
    print("FAIL: " + "; ".join(failures) if failures else "PASS")
    return 1 if failures else 0


def print_plan_notes(folder):
    """The area sizes and the plan-challenge verdict of plan.md, when the folder has one."""
    plan = read(os.path.join(folder, PLAN), [])
    if not plan:
        return
    for line in area_sizes(plan):
        print(line)
    due, reason = challenge_verdict(plan)
    print(f"Plan challenge: {'due' if due else 'not due'} — {reason}")


def main(argv=None):
    argv = sys.argv[1:] if argv is None else argv
    spec_only, matrix_only = "--spec" in argv, "--matrix" in argv
    names = [arg for arg in argv if arg not in ("--spec", "--matrix")]
    if len(names) != 1 or any(arg.startswith("-") for arg in names) or (spec_only and matrix_only):
        print("Usage: python3 .squad/tools/plan-check.py <work folder> [--spec | --matrix]")
        return 1
    folder = resolve_folder(os.getcwd(), names[0])
    if folder is None:
        print(f"No work folder {names[0]!r} under specs/")
        return 1
    if matrix_only:
        return print_matrix(folder)
    errors, warnings = check_spec_only(folder) if spec_only else check(folder)
    for line in warnings:
        print(f"WARNING: {line}")
    for line in errors:
        print(line)
    if not spec_only:
        print_plan_notes(folder)
    print("PASS" if not errors else f"FAIL: {len(errors)} finding(s) — back to the Lead (mode `revise`)")
    return 0 if not errors else 1


if __name__ == "__main__":
    sys.exit(main())
