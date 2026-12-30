// SPDX-License-Identifier: AGPL-3.0-only

// The reader's own keys (ADR-0025 §4): the app's keymap says the default, and the reader chooses, for the keys that are
// characters, another key, a sequence of two, or none. What they chose is kept apart from the keymap, by action ID, and
// the keymap in force is computed from both (`applyChoices`), so that a keymap of a later version, with actions and
// keys this one does not know, stays valid whatever was chosen: a choice wins over every default, a default that meets
// one is left out and says which action has its key, and what cannot be read is as if it were not there. Nothing here
// throws for what the reader chose.
//
// No two actions share a key, wherever they act, so that which of them runs never hangs on where the focus is; but for
// the pairs the keymap names (`over`: j moves through a list and, inside a timeline, through its posts).

import { canonicalKeys, collide, isCharacters, isLetter, isSequence, stepsOf } from "./keys";
import type { Binding, Keymap, Scope } from "./keys";

/** An action's default keys, where it acts, and the action of the other scope it may share a key with, in whose place it acts. */
export type ScopedBinding = Binding & { scope: Scope; over?: string };

/** The app's keymap: every action's default. */
export type ScopedKeymap = Readonly<Record<string, ScopedBinding>>;

/** What the reader chose, by action ID: the keys, or null for none. An action they left alone is not in it. */
export type KeyChoices = Readonly<Record<string, string | null>>;

/** The keys of an action in force, whether the reader chose them, and which action has the key it goes without. */
export type KeyState = { keys: readonly string[]; chosen: boolean; lost?: { keys: string; to: string } };

/** What the device kept, read as choices: what is no choice is left out. */
export function parseChoices(kept: string | null): KeyChoices {
  if (kept === null) return {};
  let value: unknown;
  try {
    value = JSON.parse(kept);
  } catch {
    return {};
  }
  if (typeof value !== "object" || value === null || Array.isArray(value)) return {};
  return Object.fromEntries(
    Object.entries(value).filter((e): e is [string, string | null] => e[1] === null || typeof e[1] === "string"),
  );
}

/** The choices as the device keeps them; null when there is none. */
export const choicesText = (choices: KeyChoices): string | null =>
  Object.keys(choices).length === 0 ? null : JSON.stringify(choices);

/** `choices` with `keys` for the action `id`: null for no key, undefined for the default again. */
export function withChoice(choices: KeyChoices, id: string, keys: string | null | undefined): KeyChoices {
  const others = Object.entries(choices).filter(([other]) => other !== id);
  return Object.fromEntries(keys === undefined ? others : [...others, [id, keys]]);
}

/** Whether `keys` can be a choice for an action that acts in `scope`. */
function isChoice(keys: string, scope: Scope): boolean {
  try {
    return isCharacters(keys) && (scope === "screen" ? stepsOf(keys).length <= 2 : !isSequence(keys));
  } catch {
    return false;
  }
}

/** Whether the keys `a` of one action and `b` of another cannot both be in force. */
function meet(keymap: ScopedKeymap, one: string, a: string, other: string, b: string): boolean {
  // Characters are the same on every platform.
  const [x, y] = [canonicalKeys(a, false), canonicalKeys(b, false)];
  if (!collide(x, y)) return false;
  // Where both act in one scope, nothing says which of them the key would run.
  const paired = keymap[one]?.scope !== keymap[other]?.scope;
  return x !== y || !paired || (keymap[one]?.over !== other && keymap[other]?.over !== one);
}

/** The keymap in force, and how each action came to its keys. */
export type Applied = { keymap: Keymap; states: ReadonlyMap<string, KeyState> };

/** The keymap in force: `keymap` with the reader's `choices` in it, always one in which no two keys meet. */
export function applyChoices(keymap: ScopedKeymap, choices: KeyChoices): Applied {
  const held: { id: string; keys: string }[] = [];
  const states = new Map<string, KeyState>();
  const holderOf = (id: string, keys: string) => held.find((h) => meet(keymap, id, keys, h.id, h.keys))?.id;
  const fixedOf = ({ keys }: Binding) => keys.filter((k) => !isCharacters(k));
  const actions = Object.entries(keymap);
  for (const [id, binding] of actions) {
    const choice = Object.hasOwn(choices, id) ? choices[id] : undefined;
    if (choice === undefined || (choice !== null && !isChoice(choice, binding.scope))) continue;
    const fixed = fixedOf(binding);
    const to = choice === null ? undefined : holderOf(id, choice);
    if (choice === null) states.set(id, { keys: fixed, chosen: true });
    else if (to !== undefined) states.set(id, { keys: fixed, chosen: true, lost: { keys: choice, to } });
    else {
      held.push({ id, keys: choice });
      states.set(id, { keys: [choice, ...fixed], chosen: true });
    }
  }
  for (const [id, binding] of actions) {
    if (states.has(id)) continue;
    let lost: KeyState["lost"];
    const keys = binding.keys.filter((k) => {
      if (!isCharacters(k)) return true;
      const to = holderOf(id, k);
      if (to === undefined) held.push({ id, keys: k });
      else lost ??= { keys: k, to };
      return to === undefined;
    });
    states.set(id, { keys, chosen: false, ...(lost === undefined ? {} : { lost }) });
  }
  return {
    keymap: Object.fromEntries(actions.map(([id, binding]) => [id, { ...binding, keys: states.get(id)?.keys ?? [] }])),
    states,
  };
}

/**
 * The action whose key in force `keys` would meet as the choice for `id`; undefined when none does. The keys `id` has
 * now meet none, though another action goes without its default for them.
 */
export function holderOfKeys(keymap: ScopedKeymap, choices: KeyChoices, id: string, keys: string): string | undefined {
  if (applyChoices(keymap, choices).states.get(id)?.keys.includes(keys)) return undefined;
  const { states } = applyChoices(keymap, withChoice(choices, id, null));
  for (const [other, state] of states)
    if (other !== id && state.keys.some((k) => isCharacters(k) && meet(keymap, id, keys, other, k))) return other;
  return undefined;
}

// A letter an input method makes: no key says it by itself.
const composed = /[\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Han}\p{Script=Hangul}]/u;

/**
 * The keys the reader typed as text ("r", "gh", "g h"; an upper-case letter takes Shift, a full-width one is its own
 * plain letter), null for no key, or why they are none: too many, or a character no key types.
 */
export function readKeys(text: string, scope: Scope): string | null | { refused: "long" | "character" } {
  const typed = Array.from(text.normalize("NFKC").replace(/\s/gu, ""));
  if (typed.length === 0) return null;
  if (typed.some((c) => c.length > 1 || composed.test(c) || !/[\p{L}\p{N}\p{P}\p{S}]/u.test(c)))
    return { refused: "character" };
  if (typed.length > (scope === "screen" ? 2 : 1)) return { refused: "long" };
  return typed.map((c) => (isLetter(c) && c !== c.toLowerCase() ? `Shift+${c}` : c)).join(" ");
}

/** The keys as the reader types them: "g h", an upper-case letter for one with Shift. */
export const typedKeys = (keys: string): string =>
  stepsOf(keys)
    .map((step) => (step.startsWith("Shift+") ? step.slice("Shift+".length).toUpperCase() : step))
    .join(" ");
