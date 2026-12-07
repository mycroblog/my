# go-developer: decisions, telemetry

The spans, metrics and logs the server emits (ADR-0055). One line each:
`- <decision> — <why> — <from: the decider's correction or choice> — <YYYY-MM-DD> — held N / missed N`.

- Work that runs outside a request or a job (a poll, a tick, a collection, a heartbeat, a flush) starts a root span named after the work, and every adapter that crosses a process or a network (blob, key-value, stream, queue, plugin) starts a span per operation through a declared SpanSpec; a span is never left without a parent nor dropped to avoid one — an orphan query span tells the operator neither what it belonged to nor what the work cost — the decider's decision on #3879 and #3881 — 2026-12-07 — held 0 / missed 0
