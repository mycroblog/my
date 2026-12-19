---
name: table-map
description: Build or update the interactive map of every database table of my (テーブル関係図) - one HTML page with zoom, pan and hover that joins resources, their events, and the projections, shows what each write updates, and which tables refer to which. Use when asked to draw, visualize, regenerate or update the table map, an ER diagram or a data lineage picture of the schema, or to show which tables a domain event or a command updates.
---

# Table map

The page answers "which tables belong together, and what is updated when this one is written". Its update
lines come from the type-checked Go code down to the SQL, not from what a table's name suggests: a plausible wrong line
is worse than a missing one, since nobody checks a picture.

## Steps

1. Run `.claude/skills/table-map/map.sh` in the checkout to draw. It builds `.tmp/table-map/index.html` and tries it in
   Chromium; `map.sh build` and `map.sh check` do one half. Exit status 3 means REVIEW lines are left.
2. Settle every REVIEW line (below) and run it again, until there is none.
3. Look at the screenshots next to the page, at least `overview.png`, `projection.png` and `dark.png`: the check proves
   that the page works, not that it reads well.
4. Deliver the page: give its path, and when an artifact tool is at hand, update the user's "my テーブル関係図" if they
   have one, or create it (private). It is one self-contained file that a blog can host as it is.
5. Report in the user's language what changed since the last map, and the limits that matter to what they asked.

For a question about one event or table, the built page's panel (`#event-graph-followed`, `#table-feed-entries`) or
`analysis.json` answers it.

## REVIEW lines

The analysis cannot settle these. Read the code the line is about, then record the answer in
[curated.json](curated.json). Its `events` pick the main sources among the candidates the analysis found; most were picked
from that list, not by reading each command, so correct one that the code contradicts.

| Line | Read | Record |
| --- | --- | --- |
| `event E: N candidate sources` or `no source table found` | the command that emits E: which rows *are* the event | `events`; `no_source` with a reason in Japanese when no table's write starts it |
| `event E: no command that emits it writes T` | whether the row is really written in the transaction that emits E | `verified` when it is, else correct `events` |
| `column C: no table fits its name` | the column's comment and its writer | `columns`, as `column` or `table.column`; `null` when it names no single table |
| `projection P: nothing found that writes it` | who writes P | `direct` when the command writes it itself |
| `direct P: no function writes it together with T` | the same | correct `direct` |
| `register FILE:LINE: its events were not found` | how the loop gets its events | nothing: teach `tools/agentkit/cmd/tablemap`. Every line from those events is missing until then |
| `module M: no Japanese name` | the UI's name for it in `locales/ja` | `modules` |

A name in `curated.json` that the code no longer has stops the build: remove or rename the entry. `parents` sets what a
table belongs to when its columns do not say it; `batch_only` names events that only their batch form emits.

## What can be wrong without a REVIEW line

- **An event in `events` whose command now writes one more table.** When the change you draw touched a command, compare
  its entry with the candidates: the `writes` of the event in `analysis.json`.
- **A target far from its event's module.** The lines are "may write", so a shared function reached through an interface
  can add tables the event never touches. Check one that surprises you with `scripts/agentkit.sh trace`; code that only
  rebuilds is skipped by its file's name (`*replay*`, `*rebuild*`).
- **References and belonging** follow column names, as the schema has no foreign keys. A link by text (`uri`, `domain`)
  is not drawn.

Enqueued jobs and what runs after the commit (`OnCommit`) are left out on purpose.

## Changing the page

`template.html` is the whole page; `build.py` puts the data in. Keep what makes 450 tables readable:

- Nothing is drawn at full strength until a table is picked; then the rest fades. All lines at once say nothing.
- References (green) show only for the picked table. A hub (`accounts`, `users`) keeps its incoming ones behind a button.
- Zoomed out, module names and the picked tables' names replace the labels that would be too small to read.
- Lines run under the tables, and every color works in light and dark.

Add a check to `check.mjs` for a new interaction, with the table chosen from the page's data.
