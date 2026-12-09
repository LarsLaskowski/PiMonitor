"""Helpers shared by the profiles' analyzer gates (`analyzer-check*.py`): git access with a fixed base, and the
lint pass over changed files no stack analyzer covers — shell scripts (shellcheck), GitHub workflows
(actionlint) and Dockerfiles (hadolint), plus two SonarQube Cloud shell rules shellcheck does not report
(`shelldre:S7679`, `shelldre:S7688`), the control-character check `scope-check.py` and `plan-check.py`
share, and the line ending a tool writes a file with so Git stores it like the repository's other text files. The
SessionStart hook installs the three linters (`.claude/hooks/install-linters.sh`); a missing one is reported as NOT
RUN, never as a pass.

Written by adopt-template. The gates accept one flag, `--lint-only`, and no value: it runs this lint pass alone,
without the stack's build and analyzers, for a `patch` that touches only scripts, workflows or Dockerfiles
(`.squad/routing.md`, *Gates of a patch*). Anything else on the command line is refused, so nothing
user-supplied reaches the shell, git or the filesystem."""
import os
import re
import shutil
import subprocess
import sys
import unicodedata

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import squad_settings as settings  # noqa: E402  (per-repository settings next to this script)

BASE_REF = getattr(settings, "BASE_REF", "origin/main")
LINT_ONLY = "--lint-only"
WORKFLOW_DIR = ".github/workflows/"
# A positional parameter, with the quotes it may carry: `$1`, `"$1"`, `${1}`, `"${1}"`. positional_words()
# keeps the ones used as a word of their own — not inside a longer string (`"::error::$1"`) and not the
# right-hand side of an assignment (`local path=$1`), which is the fix.
PARAMETER = re.compile(r'"?\$(?:[1-9]|\{[1-9]\d*\})"?')
NOT_BEFORE_WORD = "=$"
WORD_END = " \t;|&)<>"
# `[ … ]` as a command word: at the start of a command, followed by a space, and not the `[[` keyword.
SINGLE_BRACKET = re.compile(r"(?<![^\s;(!&|])\[\s")
# `name() {`, `function name {` and `function name() {`; a bare `name {` is not bash, so matching it costs nothing.
FUNCTION_HEAD = re.compile(r"^\s*(?:function\s+)?[\w.-]+\s*(?:\(\)\s*)?\{")
CONTROL_CATEGORIES = {"Cc", "Cf", "Zl", "Zp"}
CONTROL_KEEP = {"\t", "\n", "\r"}
RULES = {"S7679": "assign this positional parameter to a local variable (shelldre:S7679)",
         "S7688": "use [[ … ]] instead of [ … ] (shelldre:S7688)"}


def git(*args):
    return subprocess.run(["git", *args], capture_output=True, text=True, check=True).stdout


def control_characters(text):
    """The control characters in the text (Unicode categories Cc, Cf, Zl, Zp other than tab and line break), as
    sorted `U+XXXX` names: a Write tool can turn an escape into the character itself."""
    return sorted({f"U+{ord(ch):04X}" for ch in text if unicodedata.category(ch) in CONTROL_CATEGORIES
                   and ch not in CONTROL_KEEP})


def merge_base():
    """The merge base of BASE_REF and HEAD; a missing base ref is a clear error, not a traceback."""
    result = subprocess.run(["git", "merge-base", BASE_REF, "HEAD"], capture_output=True, text=True, check=False)
    if result.returncode != 0:
        sys.exit(f"Cannot find the merge base with {BASE_REF}: fetch it (git fetch origin <branch>) or set BASE_REF "
                 "in .squad/tools/squad_settings.py to the base branch of this repository")
    return result.stdout.strip()


def _git_lines(*args):
    """The output lines of a git command, or None outside a repository or when git fails."""
    try:
        done = subprocess.run(["git", *args], capture_output=True, text=True, check=False)
    except OSError:
        return None
    return done.stdout.splitlines() if done.returncode == 0 else None


def _attributes(path):
    """{attribute: value} of `text` and `eol` as Git resolves them for the path, or None outside a repository."""
    lines = _git_lines("check-attr", "text", "eol", "--", path)
    if lines is None:
        return None
    return {parts[1].strip(): parts[2].strip() for parts in (line.rsplit(":", 2) for line in lines) if len(parts) == 3}


def _index_majority(path):
    """CRLF when more text files of the index than not are stored with CRLF (the path itself left out), None when
    the index holds no text file or there is no repository."""
    lines = _git_lines("ls-files", "--eol")
    if lines is None:
        return None
    endings = [line.split()[0] for line in lines if line.split() and line.split("\t")[-1] != path]
    crlf, lf = endings.count("i/crlf"), endings.count("i/lf")
    return None if crlf + lf == 0 else crlf > lf


def stored_newline(path, text):
    """The line ending to write a text file with, so Git stores it like the repository's other text files. A file Git
    normalizes on commit (a `text` or `eol` attribute, or `core.autocrlf` without a `text` attribute) is stored with
    LF whatever it is written with: it keeps the one the working copy `text` has. A file Git stores byte for byte gets
    the majority line ending of the index. Outside a repository, the one of `text` (LF for an empty one)."""
    own = "\r\n" if "\r\n" in text else "\n"
    attributes = _attributes(path)
    if attributes is None:
        return own
    text_attribute = attributes.get("text", "unspecified")
    autocrlf = (_git_lines("config", "core.autocrlf") or ["false"])[0].strip().lower()
    normalized = text_attribute in ("set", "auto") or attributes.get("eol") in ("crlf", "lf") \
        or (text_attribute == "unspecified" and autocrlf in ("true", "yes", "on", "1", "input"))
    majority = None if normalized else _index_majority(path)
    if majority is None:
        return own
    return "\r\n" if majority else "\n"


def changed_line_map(base, pathspecs=()):
    """{repository-relative path: set(line numbers)} added or changed since `base` (working tree included) in
    the files the pathspecs select. Paths are read verbatim (no quoting of spaces or non-ASCII names) and with
    fixed `a/` `b/` prefixes, whatever the user's git configuration says; a deleted file has no entry."""
    diff = subprocess.run(
        ["git", "-c", "core.quotePath=false", "diff", "-U0", "--no-ext-diff", "--no-color", "--src-prefix=a/",
         "--dst-prefix=b/", base, "--", *pathspecs],
        capture_output=True, text=True, check=True).stdout
    result, current = {}, None
    for line in diff.splitlines():
        if line.startswith("+++ "):
            path = line[4:].rstrip("\t")
            current = path[2:] if path.startswith("b/") else None
            if current:
                result.setdefault(current, set())
        elif line.startswith("@@") and current:
            match = re.search(r"\+(\d+)(?:,(\d+))?", line)
            start, count = int(match.group(1)), int(match.group(2) or "1")
            result[current].update(range(start, start + count))
    return result


def changed_files():
    """Files changed since the merge base, working tree and untracked files included, deleted ones left out."""
    names = git("diff", "--name-only", "--diff-filter=d", merge_base()).splitlines()
    names += git("ls-files", "--others", "--exclude-standard").splitlines()
    return sorted({n.strip() for n in names if n.strip() and os.path.isfile(n.strip())})


def is_shell(path):
    return path.endswith(".sh")


def is_workflow(path):
    return path.startswith(WORKFLOW_DIR) and path.endswith((".yml", ".yaml"))


def is_dockerfile(path):
    name = os.path.basename(path)
    if name == "Dockerfile" or name.endswith(".Dockerfile"):
        return True
    return name.startswith("Dockerfile.") and not name.endswith((".md", ".txt", ".html"))


LINTERS = [
    ("shellcheck", "changed shell scripts", is_shell, ["shellcheck", "--"]),
    ("actionlint", "changed workflows", is_workflow, ["actionlint", "-no-color"]),
    ("hadolint", "changed Dockerfiles", is_dockerfile, ["hadolint", "--no-color"]),
]


def run_linter(tool, label, command, files):
    """One linter over its files when it is installed; says so when files are skipped. True when nothing failed."""
    if not files:
        return True
    if shutil.which(tool) is None:
        print(f"{tool}: NOT RUN (not installed) - {len(files)} {label} not analysed locally "
              "(the SessionStart hook installs it; see .squad/stack.md, Analyzer gate)\n")
        return True
    result = subprocess.run([*command, *files], capture_output=True, text=True, check=False)
    output = (result.stdout + result.stderr).strip()
    if output:
        print(output[-6000:])
    print(f"{tool} ({label}): {'PASS' if result.returncode == 0 else 'FAIL'}\n")
    return result.returncode == 0


def strip_comment(line):
    """The line without a trailing `# comment` (a `#` that starts a word), quotes not considered."""
    match = re.search(r"(^|\s)#", line)
    return line[:match.start()] if match else line


def positional_words(line):
    """The positional parameters in a line that stand as a word of their own (see PARAMETER)."""
    for match in PARAMETER.finditer(line):
        token = match.group()
        before = line[match.start() - 1] if match.start() else ""
        after = line[match.end()] if match.end() < len(line) else ""
        if token.startswith('"') != token.endswith('"'):
            continue  # one quote belongs to a longer string
        if before and (before in NOT_BEFORE_WORD or before.isalnum() or before == "_"):
            continue
        if after and after not in WORD_END:
            continue
        yield token


def sonar_shell_findings(path, text):
    """`path(line): rule` for every use of S7679 and S7688 in a shell script, found without external tools."""
    findings = []
    depth = 0
    for number, raw in enumerate(text.splitlines(), 1):
        line = strip_comment(raw)
        if SINGLE_BRACKET.search(line):
            findings.append(f"{path}({number}): {RULES['S7688']}")
        in_function = depth > 0 or FUNCTION_HEAD.match(line) is not None
        if in_function and any(positional_words(line)):
            findings.append(f"{path}({number}): {RULES['S7679']}")
        depth = max(0, depth + line.count("{") - line.count("}"))
    return findings


def sonar_shell_check(files):
    """The two SonarQube shell rules over changed shell scripts. True when there is no finding."""
    if not files:
        return True
    findings = []
    for path in files:
        with open(path, encoding="utf-8", errors="replace") as handle:
            findings += sonar_shell_findings(path, handle.read())
    for finding in findings:
        print(finding)
    print(f"SonarQube shell rules S7679/S7688 (changed shell scripts): {'PASS' if not findings else 'FAIL'}\n")
    return not findings


def lint_check():
    """shellcheck, actionlint, hadolint and the two Sonar shell rules over the changed files. True when nothing
    failed (a linter that is not installed is reported, not counted as a failure)."""
    files = changed_files()
    ok = True
    for tool, label, matches, command in LINTERS:
        ok = run_linter(tool, label, command, [f for f in files if matches(f)]) and ok
    return sonar_shell_check([f for f in files if is_shell(f)]) and ok


def lint_only_requested(argv=None):
    """True when the gate was called with `--lint-only`, the one flag it accepts. Any other argument ends the run
    with a usage error (exit code 1), so no user-supplied value reaches the shell, git or the filesystem."""
    args = sys.argv[1:] if argv is None else list(argv)
    if args and args != [LINT_ONLY]:
        sys.exit(f"usage: analyzer-check.py [{LINT_ONLY}]")
    return bool(args)


def lint_only_main():
    """The lint pass alone, printed like the full gate; its exit code."""
    ok = lint_check()
    print("PASS" if ok else "FAIL")
    return 0 if ok else 1
