// SPDX-License-Identifier: AGPL-3.0-only

// The look of what people write, such as a post's body (ADR-0025 §4): the parts that @my/app-components' one content
// renderer draws it with. The body styles the plain elements it holds (paragraphs, quotes, lists, code), so that the
// renderer writes them without a class; a link, a part of a shortened URL and a custom emoji are parts of their own.
// Long words and URLs wrap anywhere, so that no body scrolls sideways on a phone; code wraps where the renderer marks
// a break first (after a slash or a question mark, before a pipe).

import { use, useRef, type MouseEvent, type PointerEvent, type ReactNode } from "react";
import { useLink } from "react-aria";
import { Link } from "react-aria-components";
import { tv } from "tailwind-variants/lite";
import { EntryPress } from "./entry";
import { Box, Pin } from "./layout";
import { useImagesMove } from "./reduced-motion";

// The body is a layout part, the flow of a text people wrote: it places the blocks of a renderer that writes them without
// a class, so that its rules for the elements inside it (the gap of a nested quote, the indent of a list) are its own.
// A quote is marked by a bar at its start and muted text, never by a surface, which means code or a quoted post; its
// blocks sit a paragraph's gap apart, a nested quote as close as the lines around it. Code sits on the raised surface,
// inline as a chip; a code block wraps and never scrolls, a wrapped line's continuation indented. What its glyphs paint
// stays near its box (`clip="marks"`), so that marks stacked by the dozen on a letter paint over no other post.
const body = tv({
  base: [
    "grid grid-cols-[minmax(0,1fr)] gap-content-paragraph text-body text-text wrap-anywhere",
    "[&_blockquote]:border-s-content-quote [&_blockquote]:border-s-quote-bar",
    "[&_blockquote]:[border-inline-start-style:solid] [&_blockquote]:ps-content-quote [&_blockquote]:text-muted-text",
    "[&_blockquote>*+*]:mt-content-paragraph [&_blockquote>blockquote]:mt-0 [&_blockquote>blockquote+*]:mt-0",
    "[&_ol]:list-decimal [&_ol]:ps-content-indent [&_ul]:list-disc [&_ul]:ps-content-indent",
    "[&_code]:rounded-control [&_code]:bg-surface-raised [&_code]:px-content-code-chip",
    "[&_pre]:rounded-control [&_pre]:bg-surface-raised [&_pre]:px-content-code-inline [&_pre]:py-content-code-block",
    "[&_pre]:whitespace-pre-wrap [&_pre]:[text-indent:var(--content-code-hang)_hanging_each-line]",
    "[&_pre_code]:bg-transparent [&_pre_code]:p-0",
  ],
  // Under a link that reaches over it (`Box reach`), its own links are positioned, so that they stand over that link's
  // press, which comes before them, and keep their own targets.
  variants: {
    reached: { true: "[&_a]:relative" },
    // A text that opens a page: the pointer says it may be pressed, over the text alone.
    opens: { true: "cursor-pointer" },
  },
});

/** What keeps its own press inside a text that opens a page: a link (a mention, a hashtag), a control, a focusable. */
const ownPress = "a[href], button, input, select, textarea, summary, label, [role='button'], [role='link'], [tabindex]";

/** Whether `target` is, or is inside, a part of `body` with a press of its own. */
function pressedOwn(target: EventTarget, body: Element): boolean {
  const own = target instanceof Element ? target.closest(ownPress) : null;
  return own !== null && body.contains(own);
}

export type ContentBodyProps = {
  /** The blocks of the text: paragraphs, quotes, lists and code. */
  children: ReactNode;
  /** The language of the text, when it is known (a BCP 47 tag). */
  lang?: string | undefined;
  /**
   * A link before it reaches over it (a quoted post's time, `Stamp reach`): its own links stand over that one and keep
   * their own targets, and a press anywhere else on it follows that one.
   */
  reached?: boolean | undefined;
  /**
   * Where a click or a tap on it leads, through the app's router (a post's own page, from a timeline), as the link of
   * its time does, with the same keys held (a new tab); its links and controls keep their own press, and a selection of
   * its text opens nothing. It adds no tab stop: the keyboard and assistive technology reach the page by that link.
   * Inside an `Entry`, the entry shows the pressed surface from its pointerdown to its pointerup.
   */
  opens?: string | undefined;
};

/**
 * The body of a text people wrote: its blocks one under another, a paragraph's gap apart. With `opens`, a press on it
 * outside its own links and controls clicks a link to `opens` that no one sees or hears (React Aria's, which goes
 * through the app's router, or opens a new tab with a key held), so that it leads where the entry's time does, by the
 * same means.
 */
export function ContentBody({ children, lang, reached = false, opens }: ContentBodyProps) {
  const press = use(EntryPress);
  const ref = useRef<HTMLAnchorElement>(null);
  const { linkProps } = useLink(opens === undefined ? {} : { href: opens }, ref);
  const onPointerDown = (e: PointerEvent<HTMLElement>) => {
    if (e.button !== 0 || pressedOwn(e.target, e.currentTarget) || press === undefined) return;
    press(true);
    const release = () => {
      press(false);
      window.removeEventListener("pointerup", release);
      window.removeEventListener("pointercancel", release);
    };
    window.addEventListener("pointerup", release);
    window.addEventListener("pointercancel", release);
  };
  const onClick = (e: MouseEvent<HTMLElement>) => {
    if (e.button !== 0 || e.defaultPrevented || pressedOwn(e.target, e.currentTarget)) return;
    // A press that selected text (a drag, a long press on a touch screen) leaves the selection to the reader.
    const selection = window.getSelection();
    if (selection !== null && !selection.isCollapsed) return;
    const { ctrlKey, metaKey, shiftKey, altKey } = e;
    ref.current?.dispatchEvent(
      new window.MouseEvent("click", {
        bubbles: true,
        cancelable: true,
        detail: 1,
        ctrlKey,
        metaKey,
        shiftKey,
        altKey,
      }),
    );
  };
  return (
    <Box
      clip="marks"
      className={body({ reached, opens: opens !== undefined })}
      lang={lang}
      {...(opens === undefined ? {} : { onPointerDown, onClick })}
    >
      {children}
      {opens !== undefined && <a {...linkProps} ref={ref} href={opens} hidden tabIndex={-1} aria-hidden="true" />}
    </Box>
  );
}

/** What a link in a text is: a link to a page, a mention of an account, or a hashtag. */
export type ContentLinkKind = "link" | "mention" | "hashtag";

// A link takes the accent and is underlined as the design system's text links are, so that it tells from the text
// around it without its color (WCAG 1.4.1); its target reaches the minimum around its text without moving the line
// (WCAG 2.5.8); a mention or a hashtag breaks only around it, and inside only when it is longer than its line, as a
// long word does: its text is a box in the line as wide as its line at most (`word-break: keep-all` still lets a
// browser break between "#" and an ideograph), which carries the underline, since a box takes none from its link.
const link = tv({
  base: "text-accent-text py-content-link-reach",
  variants: { kind: { link: "underline underline-offset-[0.15em]", mention: "", hashtag: "" } },
});

/** The text of a link: a mention's or a hashtag's kept whole. */
function linkText(kind: ContentLinkKind, children: ReactNode): ReactNode {
  if (kind === "link") return children;
  return (
    <Box as="span" display="inline-block" max="full" className="underline underline-offset-[0.15em]">
      {children}
    </Box>
  );
}

export type ContentLinkProps = {
  href: string;
  kind: ContentLinkKind;
  children: ReactNode;
  /** The language of the link's text, when it differs from the text around it. */
  lang?: string | undefined;
  /** `no` when the link's text is a name or a handle that no translation may change. */
  translate?: "no" | undefined;
  /** The link is an address of the app (`href` a path), which opens in place through the app's navigation. */
  inApp?: boolean | undefined;
};

/**
 * A link in a text, which opens in a new tab and tells the page it leads to nothing of where it came from; a link of
 * the app opens in place.
 */
export function ContentLink({ href, kind, children, lang, translate, inApp = false }: ContentLinkProps) {
  if (inApp)
    return (
      <Link className={link({ kind })} href={href} lang={lang} translate={translate}>
        {linkText(kind, children)}
      </Link>
    );
  return (
    <a
      className={link({ kind })}
      href={href}
      rel="nofollow noopener noreferrer"
      target="_blank"
      lang={lang}
      translate={translate}
    >
      {linkText(kind, children)}
    </a>
  );
}

// The server shortens the text of a URL as Mastodon does: the scheme and what follows its first characters are
// hidden, and the shown part ends in an ellipsis when the rest is cut. A hidden part takes no room but stays in the
// text, so that copying the link copies the whole URL. The shown part of a cut URL never breaks (after a hyphen or a
// slash): it moves whole to the next line, and on a line narrower than itself it ends in the ellipsis there.
export type UrlPartProps = {
  /** `hidden` for a part that is not shown, `cut` for the shown part that the rest follows. */
  part: "hidden" | "cut";
  children: ReactNode;
};

/** A part of a shortened URL in a link's text. */
export function UrlPart({ part, children }: UrlPartProps) {
  if (part === "hidden")
    return (
      <Pin as="span" clip className="size-0 text-[0px] leading-[0]">
        {children}
      </Pin>
    );
  return (
    <Box as="span" display="inline-block" max="full" lines={1} baseline="bottom" className="after:content-['…']">
      {children}
    </Box>
  );
}

export type CustomEmojiProps = {
  /** The shortcode, without the colons around it. */
  shortcode: string;
  /** The image, animated when the emoji is. */
  url: string;
  /** A still image of the emoji; the same as `url` when it has none. */
  staticUrl: string;
};

/**
 * A custom emoji (ADR-0051 §4): its image at the size of the text around it, read and copied as `:shortcode:`. It
 * moves where an animated image may (reduced-motion.tsx), and shows its still image otherwise.
 */
export function CustomEmoji({ shortcode, url, staticUrl }: CustomEmojiProps) {
  const code = `:${shortcode}:`;
  const moves = useImagesMove();
  return (
    <picture>
      {url !== staticUrl && moves && <source srcSet={url} />}
      <Box
        as={<img src={staticUrl} alt={code} title={code} draggable={false} />}
        display="inline"
        baseline="middle"
        spaceBefore="content-emoji-side"
        spaceAfter="content-emoji-side"
        spaceAbove="content-emoji-line"
        spaceBelow="content-emoji-line"
        className="size-content-emoji"
      />
    </picture>
  );
}
