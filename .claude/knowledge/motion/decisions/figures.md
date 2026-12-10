# motion: decisions, figures

A figure that moves on its own to explain something, its time and its easing, the values of `figureMotion` in
web/design-tokens. One line each:
`- <decision> — <why> — <from: the decider's correction or choice> — <YYYY-MM-DD> — held N / missed N`.

- The fediverse's figure sends its two posts one after the other, one every 4.5 s (a post out, an answer back), while the follow stands still: each post rests where it stands, and at its turn travels 1.8 s with cubic-bezier(0.4, 0, 0.2, 1), fades out in 300 ms in the place it reaches, and 450 ms later a new one fades in where it stood in 300 ms; nothing else moves — a loop without end must be still most of the time to leave the eye on the way to an account; a trip from place to place starts and stops gently, so it eases both ways, unlike a screen that enters or leaves; long enough to follow a post's path, short enough to read as sent — the decider's decision on #3080 (loop without end), the values the visual role's — 2026-11-20 — held 0 / missed 0
