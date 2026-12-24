#!/usr/bin/env python3
"""Summarize a bench-local-agent.sh run: load/warmup time per process, and
per model call the prefix-cache hit, prefill and decode work. Reads the
SINTER_LOCAL_DEBUG log lines and the per-call prompt dumps."""
import os
import re
import sys
from datetime import datetime

LINE = re.compile(r'(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}) (.*)')
WARM = re.compile(r'warm system prefix: source=(\S+) tokens=(\d+) elapsed=([\d.]+)s')
PREFIX = re.compile(r'prefix cache: shared=(\d+) slots=\d+ matchedSlot=-?\d+ newPromptLen=(\d+)')
PREFILL = re.compile(r'prefill: path=(\S+) tokens_processed=(\d+) elapsed=([\d.]+)s')
DECODE = re.compile(r'decode: tokens=(\d+) elapsed=([\d.]+)s')


def report(out, name):
    path = os.path.join(out, name + '.log')
    if not os.path.exists(path):
        return
    first, marks, calls = None, {}, []
    for line in open(path, errors='replace'):
        m = LINE.search(line)
        if not m:
            continue
        t, msg = datetime.strptime(m.group(1), '%Y/%m/%d %H:%M:%S'), m.group(2)
        first = first or t
        for key, needle in (('load', 'model-load-start'), ('weights', 'layers loaded'),
                            ('warm', 'warmup complete'), ('call', 'stream-start')):
            if needle in msg:
                marks.setdefault(key, t)
        if (w := WARM.search(msg)):
            calls.append({'label': 'warm', 'len': int(w[2]), 'path': 'warm-' + w[1],
                          'ptoks': int(w[2]) if w[1] == 'prefill' else 0, 'pfill': float(w[3])})
        if 'stream-start' in msg:
            calls.append({'label': f'#{sum(c["label"] != "warm" for c in calls) + 1}'})
        if (p := PREFIX.search(msg)) and calls and 'len' not in calls[-1]:
            calls[-1].update(shared=int(p[1]), len=int(p[2]))
        if (p := PREFILL.search(msg)) and calls and 'path' not in calls[-1]:
            calls[-1].update(path=p[1], ptoks=int(p[2]), pfill=float(p[3]))
        if (d := DECODE.search(msg)) and calls and 'dtoks' not in calls[-1]:
            calls[-1].update(dtoks=int(d[1]), dsecs=float(d[2]))

    def span(a, b):
        return (marks[b] - marks[a]).total_seconds() if a in marks and b in marks else float('nan')

    to_call = (marks['call'] - first).total_seconds() if 'call' in marks else float('nan')
    print(f'== {name}: weights={span("load", "weights"):.0f}s warmup={span("weights", "warm"):.0f}s '
          f'start->first call={to_call:.0f}s')
    tp = td = 0.0
    tt = tdt = 0
    for c in calls:
        pf, ds, dt = c.get('pfill', 0.0), c.get('dsecs', 0.0), c.get('dtoks', 0)
        tp, td, tt, tdt = tp + pf, td + ds, tt + c.get('ptoks', 0), tdt + dt
        rate = dt / ds if ds else 0.0
        print(f'  {c["label"]:5} len={c.get("len", 0):6} shared={c.get("shared", 0):6} {c.get("path", "?"):12} '
              f'prefill={c.get("ptoks", 0):6}tok {pf:6.2f}s  decode={dt:5}tok {ds:6.2f}s {rate:5.1f}tok/s')
    print(f'  total: prefill {tt}tok {tp:.1f}s, decode {tdt}tok {td:.1f}s')


def prompt_breaks(out):
    d = os.path.join(out, 'prompts')
    if not os.path.isdir(d):
        return
    prev = None
    for i, f in enumerate(sorted(os.listdir(d))):
        cur = open(os.path.join(d, f), errors='replace').read()
        if prev is not None and not cur.startswith(prev):
            n = 0
            while n < min(len(prev), len(cur)) and prev[n] == cur[n]:
                n += 1
            print(f'prompt {i}: does not extend prompt {i - 1}; diverges at byte {n}/{len(prev)}')
            print('   before:', repr(prev[max(0, n - 60):n + 100]))
            print('   after: ', repr(cur[max(0, n - 60):n + 100]))
        prev = cur


if __name__ == '__main__':
    for name in ('A', 'B'):
        report(sys.argv[1], name)
    prompt_breaks(sys.argv[1])
