// SPDX-License-Identifier: AGPL-3.0-only

// The keymap in force from the app's and the reader's choices (#4363): what each choice does, and that whatever was
// kept, under whatever keymap a later version brings, the outcome is a keymap the provider takes.

import { describe, expect, test } from "bun:test";
import {
  applyChoices,
  choicesText,
  holderOfKeys,
  parseChoices,
  readKeys,
  typedKeys,
  withChoice,
  type KeyChoices,
  type ScopedKeymap,
} from "./key-choices";
import { canonicalKeys, collide, isCharacters, Shortcuts } from "./keys";

const keymap = {
  "list.next": { keys: ["j"], scope: "screen" },
  "timeline.next": { keys: ["j", "ArrowDown"], scope: "focus", over: "list.next" },
  "go.home": { keys: ["g h"], scope: "screen" },
  "post.reply": { keys: ["r"], scope: "focus" },
  "post.boost": { keys: ["b"], scope: "focus" },
} as const satisfies ScopedKeymap;

const keysOf = (map: ScopedKeymap, choices: KeyChoices) =>
  Object.fromEntries([...applyChoices(map, choices).states].map(([id, s]) => [id, s.keys]));

describe("a choice", () => {
  test("takes the place of the characters alone, and none leaves the other keys", () => {
    expect(keysOf(keymap, { "timeline.next": "w", "go.home": null, "post.reply": "a" })).toEqual({
      "list.next": ["j"],
      "timeline.next": ["w", "ArrowDown"],
      "go.home": [],
      "post.reply": ["a"],
      "post.boost": ["b"],
    });
  });

  test("wins over another action's default, which says who has its key", () => {
    const { states } = applyChoices(keymap, { "post.boost": "r" });
    expect(states.get("post.boost")).toEqual({ keys: ["r"], chosen: true });
    expect(states.get("post.reply")).toEqual({ keys: [], chosen: false, lost: { keys: "r", to: "post.boost" } });
  });

  test("of the first key of a sequence takes the sequence, wherever either acts", () => {
    expect(applyChoices(keymap, { "post.reply": "g" }).states.get("go.home")).toEqual({
      keys: [],
      chosen: false,
      lost: { keys: "g h", to: "post.reply" },
    });
  });

  test("that is none is as if it were not there: an unknown action, a sequence on a post, a chord, nonsense", () => {
    for (const choices of [
      { "gone.action": "r" },
      { "post.reply": "g x" },
      { "post.reply": "Mod+R" },
      { "post.reply": "Hyper+R" },
      { "post.reply": "" },
      { "go.home": "a b c" },
    ])
      expect([choices, keysOf(keymap, choices)]).toEqual([choices, keysOf(keymap, {})]);
  });

  test("is refused for a key in force, but not for one it frees, nor for the pair the keymap names", () => {
    expect(holderOfKeys(keymap, {}, "post.reply", "b")).toBe("post.boost");
    expect(holderOfKeys(keymap, {}, "post.reply", "g")).toBe("go.home");
    expect(holderOfKeys(keymap, {}, "post.reply", "r")).toBeUndefined();
    expect(holderOfKeys(keymap, { "post.boost": "a" }, "post.reply", "b")).toBeUndefined();
    expect(holderOfKeys(keymap, { "timeline.next": "w" }, "timeline.next", "j")).toBeUndefined();
    expect(holderOfKeys(keymap, {}, "post.reply", "j")).toBe("list.next");
  });
});

test("a later version's action gives way to the choice made before it, and has its key once the choice goes", () => {
  const later = { ...keymap, "post.archive": { keys: ["a"], scope: "focus" } } as const satisfies ScopedKeymap;
  const choices = { "post.reply": "a" };
  expect(applyChoices(later, choices).states.get("post.archive")).toEqual({
    keys: [],
    chosen: false,
    lost: { keys: "a", to: "post.reply" },
  });
  expect(keysOf(later, withChoice(choices, "post.reply", undefined))["post.archive"]).toEqual(["a"]);
});

test("whatever was kept, under whatever keymap, no two keys meet and the provider takes them", () => {
  // A small generator of its own, so that a failure repeats.
  let seed = 4363;
  const upTo = (n: number) => {
    seed = (seed * 48_271) % 2_147_483_647;
    return seed % n;
  };
  const pick = <T>(from: readonly T[]) => from[upTo(from.length)] as T;
  const characters = ["a", "b", "g", "?", "+", "Shift+G", "g a", "g b", "a g", "+ a", "a +"];
  const kept = [...characters, null, "", " ", "Mod+A", "a b g", "Nope+a", "あ", "++", "g  a", "ArrowUp"];
  const ids = Array.from({ length: 9 }, (_, i) => `x.a${String(i)}`);
  for (let round = 0; round < 3_000; round++) {
    const map: Record<string, ScopedKeymap[string]> = {};
    for (const id of ids.filter(() => upTo(4) > 0)) {
      const scope = pick(["screen", "focus"] as const);
      const key = pick(characters.filter((k) => scope === "screen" || !/. ./.test(k)));
      map[id] = { keys: [key, "ArrowDown"], scope, ...(upTo(5) === 0 ? { over: pick(ids) } : {}) };
    }
    const choices = Object.fromEntries(ids.filter(() => upTo(2) > 0).map((id) => [id, pick(kept)]));
    const { keymap: inForce, states } = applyChoices(map, parseChoices(choicesText(choices)));

    const all = [...states].flatMap(([id, s]) => s.keys.filter(isCharacters).map((keys) => ({ id, keys })));
    for (const [i, a] of all.entries())
      for (const b of all.slice(i + 1)) {
        const [x, y] = [canonicalKeys(a.keys, false), canonicalKeys(b.keys, false)];
        const paired = map[a.id]?.over === b.id || map[b.id]?.over === a.id;
        const pair = paired && map[a.id]?.scope !== map[b.id]?.scope;
        if (collide(x, y) && !(x === y && pair)) throw new Error(`${a.id} and ${b.id} meet: ${x}, ${y}`);
      }
    const el = {};
    const store = new Shortcuts<object>(
      // The arrow keys of these focus actions would meet: no matter of the choices.
      Object.fromEntries(Object.entries(inForce).map(([id, b]) => [id, { keys: b.keys.filter(isCharacters) }])),
      false,
    );
    for (const [id, { scope }] of Object.entries(map))
      store.declare({ id, label: id, scope, owner: () => (scope === "focus" ? el : null), run: () => undefined });
  }
});

test("what the device kept is read back, and what is no choice is left out", () => {
  const choices = { "post.reply": "a", "go.home": null };
  expect(parseChoices(choicesText(choices))).toEqual(choices);
  expect(choicesText({})).toBeNull();
  for (const kept of [null, "", "{", "null", "[]", "3", '"a"']) expect([kept, parseChoices(kept)]).toEqual([kept, {}]);
  expect(parseChoices('{"a.b":1,"c.d":["x"],"e.f":"x"}')).toEqual({ "e.f": "x" });
});

test("typed text is read as keys, and shown as it is typed", () => {
  expect(readKeys("r", "focus")).toBe("r");
  expect(readKeys(" G ", "focus")).toBe("Shift+G");
  expect(readKeys("gh", "screen")).toBe("g h");
  expect(readKeys("ｇ　ｈ", "screen")).toBe("g h");
  expect(readKeys("+", "focus")).toBe("+");
  expect(readKeys("  ", "focus")).toBeNull();
  expect(readKeys("gh", "focus")).toEqual({ refused: "long" });
  expect(readKeys("abc", "screen")).toEqual({ refused: "long" });
  expect(readKeys("か", "screen")).toEqual({ refused: "character" });
  expect(readKeys("🦊", "screen")).toEqual({ refused: "character" });
  for (const keys of ["r", "Shift+G", "g h", "g Shift+H", "+"]) expect(readKeys(typedKeys(keys), "screen")).toBe(keys);
});
