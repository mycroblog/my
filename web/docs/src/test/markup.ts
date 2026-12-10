// SPDX-License-Identifier: AGPL-3.0-only

// A reader of the static markup the landing page's renderers give (src/tour.tsx), for their tests. The site's tests
// run with no DOM, as its build does, so a test reads the markup as a tree of elements and text, and tells what
// assistive technology reads from what is drawn for the eye alone (`aria-hidden`).

/** An element of the markup: its tag in lower case, its attributes as written, and what it holds, in order. */
export type Element = {
  readonly tag: string;
  readonly attributes: Readonly<Record<string, string>>;
  readonly children: (Element | string)[];
};

/** The elements that hold nothing and have no end tag. */
const voidTags = new Set([
  "area",
  "base",
  "br",
  "col",
  "embed",
  "hr",
  "img",
  "input",
  "link",
  "meta",
  "source",
  "track",
  "wbr",
]);

const named: Readonly<Record<string, string>> = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'", nbsp: " " };

/** `text` with its character references read. */
function decoded(text: string): string {
  return text.replaceAll(/&(#x[0-9a-f]+|#\d+|\w+);/gi, (whole: string, name: string) => {
    if (name.startsWith("#x") || name.startsWith("#X")) return String.fromCodePoint(Number.parseInt(name.slice(2), 16));
    if (name.startsWith("#")) return String.fromCodePoint(Number.parseInt(name.slice(1), 10));
    return named[name] ?? whole;
  });
}

const token = /<\/([\w:-]+)\s*>|<([\w:-]+)((?:\s+[^\s=>/]+(?:="[^"]*")?)*)\s*(\/?)>|([^<]+)/g;
const attribute = /([^\s=>/]+)(?:="([^"]*)")?/g;

/**
 * The tree of `html`, under a root that is no element of it. Throws on what it cannot read (a comment, a tag left
 * open, text with a bare `<`): static markup of React has none of them.
 */
export function read(html: string): Element {
  const root: Element = { tag: "#root", attributes: {}, children: [] };
  const open: Element[] = [root];
  let at = 0;
  for (const found of html.matchAll(token)) {
    if (found.index !== at) break;
    at += found[0].length;
    const [, closing, opening, attributes = "", selfClosing, text] = found;
    const holder = open.at(-1) ?? root;
    if (text !== undefined) holder.children.push(decoded(text));
    else if (opening !== undefined) {
      const element: Element = {
        tag: opening.toLowerCase(),
        attributes: Object.fromEntries(
          [...attributes.matchAll(attribute)].map(([, name = "", value = ""]) => [name, decoded(value)]),
        ),
        children: [],
      };
      holder.children.push(element);
      if (selfClosing !== "/" && !voidTags.has(element.tag)) open.push(element);
    } else if (closing !== undefined) {
      const ended = open.pop();
      if (ended === undefined || ended === root || ended.tag !== closing.toLowerCase())
        throw new Error(`test: </${closing}> ends <${ended?.tag ?? ""}> at ${String(at)}`);
    }
  }
  if (at !== html.length)
    throw new Error(`test: the markup is not read from ${String(at)}: ${html.slice(at, at + 60)}`);
  if (open.length !== 1) throw new Error(`test: <${open.at(-1)?.tag ?? ""}> is left open`);
  return root;
}

/** Whether `element` and what it holds are kept from assistive technology. */
const forTheEyeAlone = (element: Element): boolean => element.attributes["aria-hidden"] === "true";

/** A test of an element's tag. */
export const tagged =
  (...tags: string[]) =>
  (element: Element): boolean =>
    tags.includes(element.tag);

/**
 * The elements under `part` that `matches` holds for, in the markup's order: all of them, or with `spoken` those
 * assistive technology reads, leaving out what stands in a part for the eye alone.
 */
export function elementsOf(
  part: Element,
  matches: (element: Element) => boolean,
  { spoken = false }: { spoken?: boolean } = {},
): Element[] {
  const found: Element[] = [];
  for (const child of part.children) {
    if (typeof child === "string") continue;
    if (spoken && forTheEyeAlone(child)) continue;
    if (matches(child)) found.push(child);
    found.push(...elementsOf(child, matches, { spoken }));
  }
  return found;
}

/** The pictures of `part`: its outermost parts for the eye alone, but a link's glyph. */
export function picturesOf(part: Element): Element[] {
  const found: Element[] = [];
  for (const child of part.children) {
    if (typeof child === "string" || child.tag === "a") continue;
    if (forTheEyeAlone(child)) found.push(child);
    else found.push(...picturesOf(child));
  }
  return found;
}

function textOf(part: Element, spoken: boolean): string {
  return part.children
    .map((child) => {
      if (typeof child === "string") return child;
      return spoken && forTheEyeAlone(child) ? " " : ` ${textOf(child, spoken)} `;
    })
    .join("");
}

const folded = (text: string): string => text.replaceAll(/\s+/g, " ").trim();

/** Everything `part` says, each element's words apart, with the white space between them folded to one space. */
export const words = (part: Element): string => folded(textOf(part, false));

/** What `part` says to assistive technology: its words but those of its parts for the eye alone. */
export const spokenWords = (part: Element): string => folded(textOf(part, true));
