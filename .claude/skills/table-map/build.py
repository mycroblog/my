# SPDX-License-Identifier: AGPL-3.0-only
"""Build the table map's page from the schema, the analysis of the Go code, and curated.json.

    build.py tables ROOT                             the table names, as JSON, for tools/agentkit/cmd/tablemap
    build.py page ROOT ANALYSIS.json REV OUT.html    the page; REV is the commit it describes

`page` stops on a curated entry whose name is gone from the code, and lists under REVIEW what only a reader of the
code can settle: SKILL.md says how. Exit status: 0 clean, 1 stopped, 3 when the page is written but has REVIEW lines.
"""
import collections
import glob
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
CLASSES = {'Resource': 'r', 'Event': 'e', 'Projection': 'p', 'Current value': 'v'}
WIDE = 6  # more written tables than this is a whole command, not the event's own source


def read_schema(root):
    """Every table of schema/*/postgres.sql with its class (ADR-0020), comment, columns and primary key."""
    out = []
    for path in sorted(glob.glob(root + '/schema/*/postgres.sql')):
        lines = open(path, encoding='utf-8').read().split('\n')
        directory = path.split('/')[-2]
        for i, line in enumerate(lines):
            m = re.match(r'CREATE TABLE (\w+)', line)
            if not m:
                continue
            comment, j = [], i - 1
            while j >= 0 and lines[j].startswith('--'):
                comment.insert(0, lines[j][2:].strip())
                j -= 1
            text = re.sub(r'^.*?-{5,}\s*', '', ' '.join(comment))
            cls = re.search(r'(Resource|Event|Projection|Current value)\b\s*(\([^)]*\))?:?\s*', text)
            if not cls:
                sys.exit(f'{path}:{i + 1}: the comment of {m[1]} names no table class (ADR-0020)')
            cols, inline, j = [], [], i + 1
            while not lines[j].startswith(')'):
                c = re.match(r'  ([a-z_][a-z0-9_]*) ([a-z]+(?:\[\])?)(.*)', lines[j])
                if c:
                    cols.append((c[1], c[2], 'NOT NULL' in c[3] or 'PRIMARY KEY' in c[3]))
                    if 'PRIMARY KEY' in c[3]:
                        inline.append(c[1])
                j += 1
            pk = re.search(r'^  PRIMARY KEY \(([^)]*)\)', '\n'.join(lines[i:j]), re.M)
            out.append({
                'name': m[1], 'module': re.sub(r'^\d+-', '', directory), 'dir': 'schema/' + directory, 'line': i + 1,
                'cls': cls[1], 'sub': (cls[2] or '').strip('()'),
                'doc': text[cls.end():] if cls.start() == 0 else text,
                'cols': cols, 'pk': [x.strip() for x in pk[1].split(',')] if pk else inline,
            })
    return out


def singular(n):
    for a, b in (('ies', 'y'), ('sses', 'ss'), ('statuses', 'status'), ('aliases', 'alias'), ('boxes', 'box'),
                 ('matches', 'match'), ('batches', 'batch'), ('searches', 'search')):
        if n.endswith(a):
            return n[:-len(a)] + b
    return n[:-1] if n.endswith('s') and not n.endswith('ss') else n


class References:
    """What an id column points at. The schema has no foreign keys, so the column's name decides."""

    def __init__(self, tables, curated):
        self.tables, self.curated = tables, curated
        self.by_name = {t['name']: t for t in tables}
        self.singular = {n: singular(n) for n in self.by_name}
        self.unknown = []

    def guess(self, col, t):
        if not col.endswith('_id'):
            return None
        base, found = col[:-3], []
        for n, s in self.singular.items():
            o = self.by_name[n]
            if n == t['name'] or o['cls'] == 'Projection' or o['pk'] != ['id']:
                continue
            if base == s or base.endswith('_' + s):    # target_account_id -> accounts
                fit = (3, len(s))
            elif s.endswith('_' + base):               # revision_id -> status_revisions
                fit = (2, -len(s))
            else:
                continue
            prefix = sum(x == y for x, y in zip(t['name'].split('_'), n.split('_')))
            found.append((base == s, o['module'] == t['module'], prefix, fit, n))
        exact = [x for x in found if x[0]]
        if exact:
            return exact[0][4]
        found = [x for x in found if x[1] or x[3][0] == 3]
        return max(found)[4] if found else None

    def of(self, t):
        out = []
        for col, typ, _ in t['cols']:
            key = f"{t['name']}.{col}"
            if col == 'id':
                continue
            if key in self.curated['columns']:
                r = self.curated['columns'][key]
            elif typ != 'uuid':
                continue
            elif col in self.curated['columns']:
                r = self.curated['columns'][col]
            else:
                r = 'media_files' if col.endswith('media_id') else self.guess(col, t)
                if not r and t['cls'] != 'Projection':
                    self.unknown.append(key)
            if r and r != t['name']:
                out.append((col, r))
        return out


ACTOR = re.compile(r'^replaces_|(_by_(user|account)_id|^actor_|^author_user|_by_.*_id)$')


def parent(t, refs, by_name, curated):
    """The table t belongs to, with the column that says so; None for a table that stands alone."""
    if t['name'] in curated['parents']:
        return '', curated['parents'][t['name']]
    if t['cls'] == 'Projection':
        return None
    own = [x for x in refs if not ACTOR.search(x[0])]
    keyed = [x for x in own if x[0] in t['pk']]
    same = [x for x in own if by_name[x[1]]['module'] == t['module']]
    if t['cls'] == 'Resource' and not t['sub'] and not keyed:
        for x in same:  # a resource under another of its module: a delivery of a message
            if by_name[x[1]]['cls'] == 'Resource' and not x[0].startswith(('in_reply', 'target')):
                return x
        return None
    if keyed and t['cls'] != 'Resource':
        return next((x for x in keyed if by_name[x[1]]['module'] == t['module']), keyed[0])
    return (keyed or same or own or [None])[0]


def stale(curated, by_name, modules, events):
    """The curated entries that name something the code no longer has."""
    out = []

    def table(where, n):
        if n is not None and n not in by_name:
            out.append(f'{where}: no table {n}')

    for key, target in curated['columns'].items():
        table('columns.' + key, target)
        t, _, col = key.rpartition('.')
        if t:
            table('columns.' + key, t)
        if not any(c[0] == col for x in ([by_name[t]] if t in by_name else by_name.values()) for c in x['cols']):
            out.append(f'columns.{key}: no such column')
    for a, b in curated['parents'].items():
        table('parents', a)
        table('parents.' + a, b)
    for e, sources in curated['events'].items():
        if e not in events:
            out.append(f'events.{e}: no projector updates a table from it')
        for s in sources:
            table('events.' + e, s)
    for e in [*curated['no_source'], *curated['batch_only']]:
        if e not in events:
            out.append(f'no_source or batch_only: no projector updates a table from {e}')
    for p, sources in curated['direct'].items():
        for n in (p, *sources):
            table('direct.' + p, n)
    out += [f'modules.{m}: no such module' for m in curated['modules'] if m not in modules]
    return out


def page(root, analysis, rev, out_path):
    curated = json.load(open(HERE + '/curated.json', encoding='utf-8'))
    code = json.load(open(analysis, encoding='utf-8'))
    tables = read_schema(root)
    by_name = {t['name']: t for t in tables}
    index = {t['name']: i for i, t in enumerate(tables)}
    review = []

    # What each domain event's projectors write, what its commands write, and what a rebuild reads.
    updates = collections.defaultdict(set)
    for r in code['regs']:
        if not r['hook']:
            for e in r['events'] or []:
                updates[e] |= set(r['writes']) - {'jobs'}
    updates = {e: w for e, w in updates.items() if w}
    command, written = collections.defaultdict(set), collections.defaultdict(set)
    for e in code['emits']:
        if not e['ok']:
            continue
        written[e['event']] |= set(e['writes'])
        module = e['event'].split('.')[0]
        own = {x for x in e['writes'] if by_name[x]['module'] == module and by_name[x]['cls'] != 'Projection'}
        if e['lvl'] == 0 or len(own) <= 8:
            command[e['event']] |= own
    rebuild = collections.defaultdict(set)
    for i in code['insSel']:
        rebuild[i['to']] |= set(i['from']) - {i['to']}

    gone = stale(curated, by_name, {t['module'] for t in tables}, updates)
    if gone:
        sys.exit('curated.json names what the code no longer has:\n  ' + '\n  '.join(gone))
    review += [f'{x}: its events were not found' for x in code['odd'] or []]

    references = References(tables, curated)
    nodes = []
    for t in tables:
        refs = references.of(t)
        p = parent(t, refs, by_name, curated)
        nodes.append({
            'n': t['name'], 'm': t['module'], 'c': CLASSES[t['cls']], 'd': t['doc'],
            'cols': [[c, typ, int(nn)] for c, typ, nn in t['cols']], 'pk': t['pk'],
            'p': index[p[1]] if p else -1, 'r': [[c, index[r]] for c, r in refs], 'l': t['line'], 'f': t['dir'],
        })
    review += [f'column {k}: no table fits its name' for k in references.unknown]
    for i, n in enumerate(nodes):
        seen, j = set(), i
        while j >= 0:
            if j in seen:
                sys.exit(f"{n['n']} belongs to itself through {', '.join(nodes[x]['n'] for x in seen)}: "
                         'set one of them under "parents" or "columns" in curated.json')
            seen.add(j)
            j = nodes[j]['p']

    events = []
    for e, targets in sorted(updates.items()):
        if e in curated['batch_only']:
            continue
        sources = curated['events'].get(e, sorted(command[e]))
        if e in curated['events']:
            review += [f'event {e}: no command that emits it writes {s}' for s in sources
                       if s not in written[e] and [e, s] not in curated['verified']]
        elif e in curated['no_source']:
            sources = []
        elif not sources:
            review.append(f'event {e}: no source table found')
        elif len(sources) > WIDE:
            review.append(f"event {e}: {len(sources)} candidate sources: {' '.join(sources)}")
        events.append({'n': e, 's': [index[s] for s in sources], 't': [index[x] for x in sorted(targets) if x not in sources]})

    by_event = {i for e in events for i in e['t']}
    derived = []
    for i, n in enumerate(nodes):
        if n['c'] != 'p':
            continue
        sources = curated['direct'].get(n['n'])
        if sources:
            review += [f"direct {n['n']}: no function writes it together with {s}" for s in sources
                       if not any(n['n'] in f['writes'] and s in f['writes'] for f in code['fns'])]
        else:
            sources = sorted(x for x in rebuild[n['n']] if by_name[x]['cls'] != 'Projection')
        if sources:
            derived.append([i, [index[s] for s in sources], int(i not in by_event)])
        elif i not in by_event:
            review.append(f"projection {n['n']}: nothing found that writes it")
    review += [f'module {m}: no Japanese name' for m in dict.fromkeys(t['module'] for t in tables)
               if m not in curated['modules']]

    data = json.dumps({'t': nodes, 'ev': events, 'rb': derived, 'rev': rev, 'mj': curated['modules'],
                       'nosrc': curated['no_source']}, ensure_ascii=False, separators=(',', ':'))
    html = open(HERE + '/template.html', encoding='utf-8').read()
    html = html.replace('__TABLES__', str(len(nodes))).replace('/*DATA*/', data.replace('</', '<\\/'))
    open(out_path, 'w', encoding='utf-8').write(html)

    count = collections.Counter(n['c'] for n in nodes)
    print(f"{len(nodes)} tables ({count['r']} resources, {count['e']} events, {count['p']} projections, "
          f"{count['v']} current values), {len(events)} domain events, "
          f"{sum(len(e['s']) * len(e['t']) for e in events)} update lines, {sum(len(n['r']) for n in nodes)} references")
    for line in review:
        print('REVIEW ' + line)
    return 3 if review else 0


if __name__ == '__main__':
    if sys.argv[1:2] == ['tables'] and len(sys.argv) == 3:
        print(json.dumps([t['name'] for t in read_schema(sys.argv[2])]))
    elif sys.argv[1:2] == ['page'] and len(sys.argv) == 6:
        sys.exit(page(*sys.argv[2:]))
    else:
        sys.exit(__doc__)
