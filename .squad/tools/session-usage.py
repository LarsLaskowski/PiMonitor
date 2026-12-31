#!/usr/bin/env python3
"""Print the tokens this Claude Code session used, read from Claude Code's own session transcript, for the "Squad run
metrics" of the wrap-up (`.squad/routing.md`, step 12), and read one subagent's launch for `squad-log.py --agent-id`.

`/usage` shows the same numbers on screen only; this script reads them where Claude Code writes them:

- the session's transcript `<projects>/<folder>/<session id>.jsonl`, where `<projects>` is `projects/` under
  `CLAUDE_CONFIG_DIR` (default `~/.claude`) and the session id is `CLAUDE_CODE_SESSION_ID` (or `--session`);
- every subagent's transcript `<session id>/subagents/agent-<id>.jsonl` next to it, with its agent type from
  `agent-<id>.meta.json` — a subagent's tokens are in its own transcript only, never in the session's;
- per model, the input, output, cache-read and cache-write tokens of every API response (a response written
  once per content block is counted once, by its message id).

Next to the raw tokens it prints a **weighted** figure: every token at its list price (`PRICES`, the current model of
the model's family, cache writes by their lifetime), expressed in tokens of Sonnet input. It is proportional to what
the tokens cost, so roles and models can be compared by it, while no cost is printed: Claude Code's own cost snapshot
is written only when the session pauses and mostly predates the run. A model of no listed family gets no weighted
figure (`–`) and is left out of the weighted total.

Calls Claude Code makes on its own (permission checks of auto mode, titles, compaction) are in no transcript, so
the tables are a lower bound: against `/usage`, output and cache-write tokens matched within a few percent, input
and cache-read tokens were 15-20 % lower.

A subagent's transcript holds one **round** per launch of its agent: the first launch and each continuation
(`SendMessage`), a round starting with a message to the agent once the agent has answered (not a message that
answers a tool call of the agent, such as the harness's reply to a `SubagentHandback` call: `Rounds`). A round a task
notification opens is part of the round before it: a re-sent hand-back or the rest of a launch that stopped twice, no
new task.
`squad-log.py` reads the latest round: its tokens per kind, its tool uses, its duration from the first to the last
record, the model and effort its responses ran on, and the agent's context at the end of the round (the four kinds
of its last response), which is the figure a task notification reports as the agent's tokens.

Only these numbers, model ids and agent types are printed; no text of the transcripts, no path, account or other
personal data. The format of these files is Claude Code's internal one and may change with an update: a record
this script cannot read is skipped, never guessed.

Usage, from anywhere:
    python3 .squad/tools/session-usage.py [--session <session id>]

Prints Markdown tables (per model, per subagent type), then the orchestrating session's own share of the weighted
figure, with a note naming its model when that share is above `ORCHESTRATOR_NOTE` percent, and what built the
orchestrator's context: its API turns, its context at the first and the last turn, and the size of its tool results
per category (`TOOL_CATEGORIES`, in characters; only the counts, never the text). The orchestrator's cache-write
tokens are split by their lifetime (`ephemeral_1h_input_tokens`, `ephemeral_5m_input_tokens`): one-hour writes are the
subscription's default, five-minute ones mean the run drew on usage credits.

A last table measures the cache's expiry per subagent type: the **gaps** of `GAP_MINUTES` (5 to 60 minutes) between
two consecutive API responses of the same agent (one transcript), after which a five-minute cache has expired while a
one-hour one has not; the cache-write tokens of the responses after such a gap; and the weighted figure of the
launches as run next to a counterfactual with a one-hour lifetime, every cache write at the one-hour price and the
writes after a gap counted as cache reads. Its "Cache expiry" line holds the totals.
Exit code 0 when a transcript was read,
2 when none was found (not a Claude Code session, or the id is unknown): it then prints "not provided", which the
wrap-up records as it stands.
"""
import argparse
import collections
import datetime
import glob
import json
import os
import re
import sys

TOKEN_FIELDS = (
    ("input_tokens", "Input"),
    ("output_tokens", "Output"),
    ("cache_read_input_tokens", "Cache read"),
    ("cache_creation_input_tokens", "Cache write"),
)
# The part of the cache-write tokens written with a one-hour lifetime, which costs more than a five-minute one.
WRITE_1H = "cache_write_1h"
WRITE_5M = "cache_write_5m"
WRITE = "cache_creation_input_tokens"
READ = "cache_read_input_tokens"
# List prices in USD per million tokens of each family's current model (2026-10): input, output, cache read, cache
# write with a five-minute lifetime, cache write with a one-hour lifetime. A model is priced by the family its id
# names (`claude-opus-5-5`: opus).
PRICES = {
    "fable": (10.0, 50.0, 0.25, 12.5, 20.0),
    "mythos": (10.0, 50.0, 0.25, 12.5, 20.0),
    "opus": (4.0, 20.0, 0.2, 5.0, 8.0),
    "sonnet": (2.0, 10.0, 0.2, 2.5, 4.0),
    "haiku": (0.1, 0.5, 0.01, 0.125, 0.2),
}
# The weighted figure is expressed in tokens of Sonnet input.
REFERENCE_PRICE = PRICES["sonnet"][0]
FAMILY = re.compile(r"(?<![a-z])(" + "|".join(PRICES) + r")(?![a-z])")
# The tool call a subagent of a cloud session hands its report back with.
HANDBACK = "SubagentHandback"
# The harness answers a handback call at once; a SendMessage continuation comes after a turn of the orchestrator.
HANDBACK_REPLY_SECONDS = 15
NOT_PROVIDED = "not provided (no Claude Code session transcript found)"
# From this share of the weighted figure on, the summary names the orchestrating session's model (in percent).
ORCHESTRATOR_NOTE = 50
NAME = re.compile(r"[\w.-]{1,64}")
# The categories of the orchestrator's tool results, in the order printed; a call is put in the first that matches
# (`tool_category`).
TOOL_CATEGORIES = ("Rule-file reads", "Work-folder reads", "Gate runs", "gh", "git", "Member hand-backs", "Other")
RULE_FILE = re.compile(r"\.squad/[\w-]+\.md|\.claude/(?:agents|skills)/|(?:AGENTS|CLAUDE)\.md")
WORK_FOLDER = re.compile(r"(?:^|[\s/'\"])specs/")
GATE_TOOL = re.compile(r"(?:gate-stamp|analyzer-check|coverage-check|scope-check|sonar-check|figure-check|config-check|"
                       r"decision-check|plan-check)\.py")
MEMBER_TOOLS = frozenset({"Agent", "Task", "SendMessage"})
CONTEXT_LINE = "Orchestrator context"
TTL_LINE = "Orchestrator cache writes"
EXPIRY_LINE = "Cache expiry"
# A gap between two responses of one agent, in minutes, after which a five-minute cache has expired and a one-hour
# cache has not (Squad-Spec-Repository-Template#507).
GAP_MINUTES = (5, 60)
TOTAL = "**Total**"
JSONL = ".jsonl"
NONE = "–"
WEIGHTED_NOTE = ("Weighted: every token at its list price, in tokens of Sonnet input (`PRICES` in "
                 "`.squad/tools/session-usage.py`); a model of no listed family has none (–).")


def projects_dir():
    base = os.environ.get("CLAUDE_CONFIG_DIR") or os.path.join(os.path.expanduser("~"), ".claude")
    return os.path.join(base, "projects")


def find_transcript(root, session):
    """The session's transcript under any project folder, or None; the id is matched, never used as a path."""
    if not session or not NAME.fullmatch(session) or not os.path.isdir(root):
        return None
    for folder in sorted(os.listdir(root)):
        path = os.path.join(root, folder, session + JSONL)
        if os.path.isfile(path):
            return path
    return None


def subagent_transcript(session_path, agent_id):
    """`<session>/subagents/agent-<id>.jsonl` of the session's transcript, or None; the id is matched against the
    directory listing, never used as a path."""
    wanted = "agent-" + (agent_id or "").strip().removeprefix("agent-")
    folder = os.path.join(session_path[: -len(JSONL)], "subagents")
    if not NAME.fullmatch(wanted) or not os.path.isdir(folder):
        return None
    names = [name for name in os.listdir(folder) if name == wanted + JSONL]
    return os.path.join(folder, names[0]) if names else None


def records(path):
    """The JSON objects of a JSONL file; unreadable lines are skipped."""
    try:
        with open(path, encoding="utf-8", errors="replace") as handle:
            lines = handle.readlines()
    except OSError:
        return
    for line in lines:
        try:
            record = json.loads(line)
        except ValueError:
            continue
        if isinstance(record, dict):
            yield record


def safe_name(value, fallback):
    return value if isinstance(value, str) and NAME.fullmatch(value) else fallback


def response_usage(record):
    """(message id, model, usage) of an API response record, or None."""
    message = record.get("message")
    if record.get("type") != "assistant" or not isinstance(message, dict):
        return None
    usage = message.get("usage")
    if not isinstance(usage, dict):
        return None
    return message.get("id"), safe_name(message.get("model"), "unknown"), usage


def add_usage(counter, usage):
    for field, _ in TOKEN_FIELDS:
        value = usage.get(field)
        if isinstance(value, int) and value > 0:
            counter[field] += value
    lifetimes = usage.get("cache_creation")
    for field, key in (("ephemeral_1h_input_tokens", WRITE_1H), ("ephemeral_5m_input_tokens", WRITE_5M)):
        value = positive(lifetimes.get(field)) if isinstance(lifetimes, dict) else 0
        if value:
            counter[key] += value


def positive(value):
    """`value` when it is a positive int, else 0."""
    return value if isinstance(value, int) and value > 0 else 0


def family(model):
    """The model family a model id or alias names (`opus` for `claude-opus-5-5`), or None."""
    found = FAMILY.search((model or "").lower())
    return found.group(1) if found else None


def weighted(counter, model):
    """The tokens of `counter` at the list prices of `model`'s family, in tokens of Sonnet input; None when the
    model names no listed family."""
    prices = PRICES.get(family(model))
    if prices is None:
        return None
    one_hour = min(counter[WRITE_1H], counter[WRITE])
    amounts = (counter["input_tokens"], counter["output_tokens"], counter[READ], counter[WRITE] - one_hour, one_hour)
    return round(sum(amount * price for amount, price in zip(amounts, prices, strict=True)) / REFERENCE_PRICE)


def weighted_sum(per_model):
    """(weighted total of the priced models, whether a model had no price) of {model: counter}."""
    values = [weighted(counter, model) for model, counter in per_model.items()]
    return sum(value for value in values if value is not None), None in values


def read_transcript(path, per_model, seen):
    """Add the transcript's responses to `per_model`; return its own per-model usage."""
    own = collections.defaultdict(collections.Counter)
    for record in records(path):
        found = response_usage(record)
        if not found:
            continue
        message_id, model, usage = found
        if message_id and message_id in seen:
            continue
        seen.add(message_id)
        add_usage(per_model[model], usage)
        add_usage(own[model], usage)
    return own


def agent_type(transcript):
    meta = transcript[: -len(JSONL)] + ".meta.json"
    try:
        with open(meta, encoding="utf-8") as handle:
            data = json.load(handle)
    except (OSError, ValueError):
        return "unknown"
    return safe_name(data.get("agentType") if isinstance(data, dict) else None, "unknown")


def read_session(path):
    """(per model, per agent type, the session's own per model) of the session and all its subagents."""
    per_model = collections.defaultdict(collections.Counter)
    seen = set()
    own = read_transcript(path, per_model, seen)
    agents = {}
    pattern = os.path.join(path[: -len(JSONL)], "subagents", "agent-*.jsonl")
    for transcript in sorted(glob.glob(pattern)):
        launched = read_transcript(transcript, per_model, seen)
        entry = agents.setdefault(agent_type(transcript), {"launches": 0, "models": collections.defaultdict(
            collections.Counter), "expiry": collections.defaultdict(collections.Counter)})
        entry["launches"] += 1
        for model, counter in launched.items():
            entry["models"][model].update(counter)
        for model, counter in expiry_gaps(transcript).items():
            entry["expiry"][model].update(counter)
    return per_model, agents, own


def is_gap(last, stamp):
    """True when `stamp` follows `last` by `GAP_MINUTES` (both ends included)."""
    if last is None:
        return False
    low, high = GAP_MINUTES
    return low * 60 <= (stamp - last).total_seconds() <= high * 60


def expiry_gaps(path):
    """{model: Counter("gaps", "rewrites")} of a transcript: the gaps of `GAP_MINUTES` before an API response of the
    agent (counted once per message id, from the last record of the response before it) and the cache-write tokens of
    the responses after them."""
    found_gaps, seen, last = collections.defaultdict(collections.Counter), set(), None
    for record in records(path):
        found, stamp = response_usage(record), timestamp(record)
        if not found or stamp is None:
            continue
        message_id, model, usage = found
        if not (message_id and message_id in seen) and is_gap(last, stamp):
            found_gaps[model]["gaps"] += 1
            found_gaps[model]["rewrites"] += positive(usage.get(WRITE))
        seen.add(message_id)
        last = stamp
    return found_gaps


def one_hour_ttl(counter, rewrites):
    """`counter` as it would have been with a one-hour cache lifetime: every cache write at the one-hour price, and
    the `rewrites` (the writes after a gap) read from the cache instead."""
    moved = min(rewrites, counter[WRITE])
    result = collections.Counter(counter)
    result[READ] += moved
    result[WRITE] -= moved
    result[WRITE_1H] = result[WRITE]
    return result


def timestamp(record):
    """The record's time as a naive UTC datetime, or None."""
    value = record.get("timestamp")
    if not isinstance(value, str):
        return None
    try:
        parsed = datetime.datetime.fromisoformat(value.replace("Z", "+00:00"))
    except ValueError:
        return None
    return parsed.astimezone(datetime.UTC).replace(tzinfo=None) if parsed.tzinfo else parsed


def is_message_to_agent(record):
    """True for a message to the agent (a prompt or a continuation), not a tool result."""
    message = record.get("message")
    if record.get("type") != "user" or not isinstance(message, dict):
        return False
    content = message.get("content")
    if isinstance(content, str):
        return True
    return isinstance(content, list) and not any(isinstance(block, dict) and block.get("type") == "tool_result"
                                                 for block in content)


def content_blocks(record):
    """The dict content blocks of a record's message."""
    message = record.get("message")
    content = message.get("content") if isinstance(message, dict) else None
    return [block for block in content if isinstance(block, dict)] if isinstance(content, list) else []


class Rounds:
    """Where the rounds of a subagent's transcript start: at a message to the agent once it has answered, unless that
    message answers the `SubagentHandback` call of the agent's latest tool use (the harness replies to it with a plain
    message within seconds; PiMonitor#211) or is the completion notification of the launch, at any time
    (DockerUpdateGuard#595). Such a message ends the wait and starts no round; a later message, or one that comes after
    the orchestrator's turn, starts the next one."""

    def __init__(self):
        self.pending = set()
        self.called = None

    def starts(self, record, answered):
        """True when `record` starts a new round; `answered` tells whether the current round has a response."""
        blocks = content_blocks(record)
        if record.get("type") == "assistant":
            self.called_tools(record, blocks)
            return False
        self.pending -= {block.get("tool_use_id") for block in blocks if block.get("type") == "tool_result"}
        if not is_message_to_agent(record):
            return False
        answers = self.replied_at_once(record) or opened_by_notification(record)
        waiting, self.pending = bool(self.pending) and answers, set()
        return answered and not waiting

    def called_tools(self, record, blocks):
        """Only a handback call of the agent's latest tool use waits for the harness's plain reply."""
        calls = [block for block in blocks if block.get("type") == "tool_use"]
        if calls:
            self.pending = {block.get("id") for block in calls if block.get("name") == HANDBACK}
            self.called = timestamp(record)

    def replied_at_once(self, record):
        """True when the message came within `HANDBACK_REPLY_SECONDS` of the handback call (or either has no time):
        the harness's reply; a continuation needs a turn of the orchestrator first."""
        stamp = timestamp(record)
        if stamp is None or self.called is None:
            return True
        return (stamp - self.called).total_seconds() <= HANDBACK_REPLY_SECONDS


def new_round():
    return {"usage": collections.Counter(), "models": collections.Counter(), "effort": None, "tool_uses": 0,
            "start": None, "end": None, "context": 0, "responses": 0, "report": None, "notified": False,
            "messages": 0, "opened": ""}


def add_response(current, record, found, tools):
    """Add an API response record to the round: its usage once per message id (`found` is None for a further content
    block of a counted response), its tool uses once per block id, its model and effort."""
    message = record["message"]
    for block in message.get("content") if isinstance(message.get("content"), list) else []:
        if isinstance(block, dict) and block.get("type") == "tool_use" and block.get("id") not in tools:
            tools.add(block.get("id"))
            current["tool_uses"] += 1
        report = report_text(block)
        if report:
            current["report"] = report
    if isinstance(record.get("effort"), str) and NAME.fullmatch(record["effort"]):
        current["effort"] = record["effort"]
    if found is None:
        return
    _, model, usage = found
    add_usage(current["usage"], usage)
    current["models"][model] += 1
    current["responses"] += 1
    current["context"] = sum(value for field, _ in TOKEN_FIELDS if isinstance(value := usage.get(field), int))


def report_text(block):
    """The text a response block hands back: a text block's text, or the input of a `SubagentHandback` call."""
    if not isinstance(block, dict):
        return None
    if block.get("type") == "text" and isinstance(block.get("text"), str):
        return block["text"].strip() or None
    if block.get("type") == "tool_use" and block.get("name") == HANDBACK:
        return json.dumps(block.get("input"), sort_keys=True)
    return None


def opened_by_notification(record):
    """True when the message that opens a round is a task notification (a background command of the agent's own
    ended), not a message that carries a new task."""
    message = record.get("message")
    content = message.get("content") if isinstance(message, dict) else None
    texts = [content] if isinstance(content, str) else [block.get("text") for block in content_blocks(record)]
    return any(isinstance(text, str) and text.lstrip().startswith("<task-notification>") for text in texts)


def note_notification(current, record):
    """Record on a round without a response whether every message before its first response is a task notification:
    one message with a task, before or after a notification, makes it a round of its own (#524)."""
    if current["responses"] or not is_message_to_agent(record):
        return
    notified = opened_by_notification(record)
    current["notified"] = notified and (current["notified"] or not current["messages"])
    current["messages"] += 1
    content = record["message"].get("content")
    texts = [content] if isinstance(content, str) else [block.get("text") for block in content_blocks(record)]
    text = " ".join(" ".join(text for text in texts if isinstance(text, str)).split())
    current["opened"] = current["opened"] or text[:80]


def time_round(current, record):
    """Extend the round's duration by `record`: it starts at the last message before its first response, and only
    messages and responses move its end. An attachment can carry the time of something older than the launch (the
    session's own start), which inflated every launch logged late in a run (DockerUpdateGuard#702, F1-Telemetry#744)."""
    stamp = timestamp(record)
    if stamp is None or record.get("type") not in ("user", "assistant"):
        return
    if current["responses"] == 0 and (record.get("type") == "user" or current["start"] is None):
        current["start"] = stamp
    current["end"] = stamp


def merged_repeats(rounds):
    """The rounds with each one that a task notification opened folded into the previous one: a notification carries
    no new task, so the agent's work after it — a report re-sent after a background wait of its own
    (DockerUpdateGuard#444), the answer to its completion notification after a hand-back, or the rest of a launch
    that stopped twice (template #511, #515, #518, #520) — belongs to the launch it continues; a message with a new
    task starts a round of its own whatever it reports."""
    merged = []
    for entry in rounds:
        previous = merged[-1] if merged else None
        if previous is None or not entry["notified"]:
            merged.append(entry)
            continue
        previous["report"] = entry["report"] or previous["report"]
        previous["usage"].update(entry["usage"])
        previous["models"].update(entry["models"])
        previous["tool_uses"] += entry["tool_uses"]
        previous["responses"] += entry["responses"]
        previous["end"] = entry["end"] or previous["end"]
        previous["context"] = entry["context"]
        previous["effort"] = entry["effort"] or previous["effort"]
    return merged


def agent_rounds(path, one_launch=False):
    """The rounds of a subagent's transcript, oldest first (see the module description), each a dict with "usage"
    (a counter of the token kinds), "models" (responses per model), "effort", "tool_uses", "start" and "end"
    (datetimes), "context" (the four kinds of its last response), "responses" and "report" (the text it handed back
    last); rounds without a response are left out, and a round whose messages before its first response are all task
    notifications is part of the one before it (`merged_repeats`; template #524: a task before or after the
    notification makes it a round of its own). With `one_launch`, every round is part of the first: the caller knows
    that no new task was sent (a launch that paused for something the transcript records as a plain message)."""
    rounds, seen, tools, splitter = [], set(), set(), Rounds()
    current = None
    for record in records(path):
        if splitter.starts(record, current is not None and current["responses"] > 0) or current is None:
            current = new_round()
            rounds.append(current)
        note_notification(current, record)
        time_round(current, record)
        found = response_usage(record)
        if found is None:
            continue
        counted = found if not (found[0] and found[0] in seen) else None
        seen.add(found[0])
        add_response(current, record, counted, tools)
    answered = [entry for entry in rounds if entry["responses"]]
    if one_launch:
        for entry in answered[1:]:
            entry["notified"] = True
    return merged_repeats(answered)


def usage_since(path, since):
    """({model: counter}, {effort: responses}) of the transcript's own responses from `since` (a naive UTC datetime,
    None for all) on: the orchestrating session's share, its subagents being in their own transcripts."""
    per_model, efforts, seen = collections.defaultdict(collections.Counter), collections.Counter(), set()
    for record in records(path):
        found = response_usage(record)
        stamp = timestamp(record)
        if not found or (since is not None and (stamp is None or stamp < since)):
            continue
        if isinstance(record.get("effort"), str) and NAME.fullmatch(record["effort"]):
            efforts[record["effort"]] += 1
        message_id, model, usage = found
        if message_id and message_id in seen:
            continue
        seen.add(message_id)
        add_usage(per_model[model], usage)
    return per_model, efforts


def number(value):
    return f"{value:,}"


def token_cells(counter):
    return " | ".join(number(counter[field]) for field, _ in TOKEN_FIELDS)


def weighted_cell(value):
    return NONE if value is None else number(value)


def model_table(per_model):
    heads = " | ".join(label for _, label in TOKEN_FIELDS)
    lines = [f"| Model | {heads} | Weighted |", "| --- |" + " ---: |" * (len(TOKEN_FIELDS) + 1)]
    total = collections.Counter()
    for model in sorted(per_model):
        lines.append(f"| {model} | {token_cells(per_model[model])} | "
                     f"{weighted_cell(weighted(per_model[model], model))} |")
        total.update(per_model[model])
    lines.append(f"| {TOTAL} | {token_cells(total)} | {number(weighted_sum(per_model)[0])} |")
    return lines


def agent_table(agents):
    heads = " | ".join(label for _, label in TOKEN_FIELDS)
    lines = [f"| Subagent | Launches | Models | {heads} | Weighted |",
             "| --- | ---: | --- |" + " ---: |" * (len(TOKEN_FIELDS) + 1)]
    total = collections.Counter()
    launches = weight = 0
    for name in sorted(agents):
        entry = agents[name]
        models = ", ".join(sorted(entry["models"])) or NONE
        tokens = collections.Counter()
        for counter in entry["models"].values():
            tokens.update(counter)
        value, unpriced = weighted_sum(entry["models"])
        lines.append(f"| {name} | {entry['launches']} | {models} | {token_cells(tokens)} | "
                     f"{NONE if unpriced and not value else number(value)} |")
        total.update(tokens)
        launches += entry["launches"]
        weight += value
    lines.append(f"| {TOTAL} | {launches} | | {token_cells(total)} | {number(weight)} |")
    return lines


def orchestrator_lines(per_model, own):
    """The orchestrating session's own share of the weighted figure, and a note naming its model when the share is
    above `ORCHESTRATOR_NOTE` (Squad-Spec-Repository-Template#313)."""
    total, mine = weighted_sum(per_model)[0], weighted_sum(own)[0]
    if not total or not own:
        return []
    share = round(100 * mine / total)
    models = ", ".join(sorted(own))
    lines = [f"Orchestrator (this session without its subagents): {number(mine)} weighted, {share} % of the total, on "
             f"{models}."]
    if share > ORCHESTRATOR_NOTE:
        lines.append(f"Note: the orchestrating session carries more than {ORCHESTRATOR_NOTE} % of the run's weighted "
                     f"figure on {models}; a squad run's orchestrator on Sonnet with medium effort costs several times "
                     "less, and the members' work does not change with it.")
    return [""] + lines


def ttl_lines(own):
    """The orchestrator's cache-write tokens by their lifetime; none when it wrote no lifetime."""
    one_hour = sum(counter[WRITE_1H] for counter in own.values())
    five_minutes = sum(counter[WRITE_5M] for counter in own.values())
    if not one_hour and not five_minutes:
        return []
    return ["", f"{TTL_LINE}: {number(one_hour)} tokens with a one-hour TTL, {number(five_minutes)} with a five-minute "
                f"TTL."]


def expiry_figures(entry):
    """(gaps, rewrites, weighted as run, weighted with a one-hour TTL) of an agent type's entry."""
    expiry = entry.get("expiry") or {}
    gaps = sum(counter["gaps"] for counter in expiry.values())
    rewrites = sum(counter["rewrites"] for counter in expiry.values())
    as_run = weighted_sum(entry["models"])[0]
    counterfactual = {model: one_hour_ttl(counter, (expiry.get(model) or collections.Counter())["rewrites"])
                      for model, counter in entry["models"].items()}
    return gaps, rewrites, as_run, weighted_sum(counterfactual)[0]


def expiry_lines(agents):
    """Per subagent type, the gaps of `GAP_MINUTES`, the cache writes after them and the weighted figure as run and
    with a one-hour TTL, then the "Cache expiry" line with their totals; no table without a subagent."""
    if not agents:
        return []
    low, high = GAP_MINUTES
    lines = ["", f"Cache expiry per subagent type (gaps of {low} to {high} minutes between two responses of the same "
                 "agent):", "",
             "| Subagent | Gaps | Cache write after a gap | Weighted | Weighted with a one-hour TTL |",
             "| --- | ---: | ---: | ---: | ---: |"]
    totals = [0, 0, 0, 0]
    for name in sorted(agents):
        figures = expiry_figures(agents[name])
        lines.append(f"| {name} | " + " | ".join(number(value) for value in figures) + " |")
        totals = [total + value for total, value in zip(totals, figures, strict=True)]
    lines += ["", f"{EXPIRY_LINE}: {number(totals[0])} gaps, {number(totals[1])} cache-write tokens after them, "
                  f"{number(totals[2])} weighted as run, {number(totals[3])} with a one-hour TTL."]
    return lines


def tool_category(name, data):
    """The `TOOL_CATEGORIES` entry of a tool call by its name and input."""
    if name in MEMBER_TOOLS:
        return "Member hand-backs"
    if name.startswith("mcp__github__"):
        return "gh"
    text = " ".join(str(value) for value in data.values()) if isinstance(data, dict) else ""
    command = data.get("command") if isinstance(data, dict) and name == "Bash" else None
    checks = ((GATE_TOOL, "Gate runs"), (RULE_FILE, "Rule-file reads"), (WORK_FOLDER, "Work-folder reads"))
    if isinstance(command, str):
        head = command.lstrip()
        for prefix, category in (("gh ", "gh"), ("git ", "git")):
            if head.startswith(prefix) and not GATE_TOOL.search(head):
                return category
    return next((category for pattern, category in checks if pattern.search(text)), "Other")


def result_size(block):
    """The characters of a tool result's content (text blocks only)."""
    content = block.get("content")
    if isinstance(content, str):
        return len(content)
    if isinstance(content, list):
        return sum(len(part.get("text")) for part in content
                   if isinstance(part, dict) and isinstance(part.get("text"), str))
    return 0


def context_profile(path):
    """{"turns", "start", "end", "results": {category: [calls, characters]}} of the session's own transcript: its API
    responses (once per message id), the context (the four token kinds) of the first and the last, and its tool
    results by category."""
    calls, seen = {}, set()
    profile = {"turns": 0, "start": 0, "end": 0, "results": {name: [0, 0] for name in TOOL_CATEGORIES}}
    for record in records(path):
        for block in content_blocks(record):
            if block.get("type") == "tool_use" and isinstance(block.get("name"), str):
                calls[block.get("id")] = tool_category(block["name"], block.get("input"))
            elif block.get("type") == "tool_result" and block.get("tool_use_id") in calls:
                entry = profile["results"][calls.pop(block["tool_use_id"])]
                entry[0] += 1
                entry[1] += result_size(block)
        found = response_usage(record)
        if not found or (found[0] and found[0] in seen):
            continue
        seen.add(found[0])
        context = sum(value for field, _ in TOKEN_FIELDS if isinstance(value := found[2].get(field), int))
        profile["turns"] += 1
        profile["start"] = profile["start"] or context
        profile["end"] = context
    return profile


def context_lines(profile):
    """The orchestrator's turns, start and end context, and a table of its tool results per category."""
    if not profile or not profile["turns"]:
        return []
    lines = ["", f"{CONTEXT_LINE}: {number(profile['turns'])} turns, {number(profile['start'])} tokens at the first, "
                 f"{number(profile['end'])} at the last.", "",
             "| Tool results | Calls | Characters |", "| --- | ---: | ---: |"]
    for name in TOOL_CATEGORIES:
        calls, size = profile["results"][name]
        lines.append(f"| {name} | {number(calls)} | {number(size)} |")
    calls = sum(entry[0] for entry in profile["results"].values())
    size = sum(entry[1] for entry in profile["results"].values())
    lines.append(f"| {TOTAL} | {number(calls)} | {number(size)} |")
    return lines


def report(per_model, agents, own=None, profile=None):
    lines = ["Tokens per model (the session and all its subagents; Claude Code's own background calls are not in "
             "the transcripts, so this is a lower bound):", ""]
    lines += model_table(per_model)
    lines += ["", "Subagents:", ""]
    lines += agent_table(agents) if agents else ["No subagent was launched in this session."]
    lines += orchestrator_lines(per_model, own or {})
    lines += ttl_lines(own or {})
    lines += context_lines(profile)
    lines += expiry_lines(agents)
    lines += ["", WEIGHTED_NOTE]
    return "\n".join(lines)


def main(argv=None):
    parser = argparse.ArgumentParser(description="Print this Claude Code session's tokens per model and per subagent type.")
    parser.add_argument("--session", help="session id (default: CLAUDE_CODE_SESSION_ID)")
    args = parser.parse_args(argv)
    path = find_transcript(projects_dir(), args.session or os.environ.get("CLAUDE_CODE_SESSION_ID"))
    if not path:
        print(NOT_PROVIDED)
        return 2
    print(report(*read_session(path), profile=context_profile(path)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
