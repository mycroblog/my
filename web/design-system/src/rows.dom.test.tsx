// SPDX-License-Identifier: AGPL-3.0-only

// Moving through a screen's rows (#4357): which element takes the focus, where the moves start and end, and what they
// leave to the feed. What shows in view is the browser's to lay out: happy-dom has every row at the top.

import { expect, test } from "bun:test";
import { render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { AccountRow, OpenRow, RowItem, RowList } from "./list";
import { Feed, FeedItem } from "./feed";
import { ShowMore } from "./pager";
import { moveItemFocus } from "./rows";

const show = (children: ReactNode) => render(<main>{children}</main>);
const next = () => moveItemFocus(document, 1);
const previous = () => moveItemFocus(document, -1);
const focused = () => document.activeElement?.textContent;

const lists = (
  <>
    <RowList label="Lists">
      {["One", "Two"].map((name) => (
        <RowItem key={name}>
          <OpenRow href={`/${name}`} title={name} />
        </RowItem>
      ))}
    </RowList>
    <ShowMore more onPress={() => undefined} />
  </>
);

test("the focus goes from row to row, on to Show more, and back; past either end it stays", () => {
  show(lists);

  expect(previous()).toBe(false);
  expect(next()).toBe(true);
  expect(focused()).toBe("One");
  expect(previous()).toBe(false);
  next();
  expect(focused()).toBe("Two");
  next();
  expect(document.activeElement).toBe(screen.getByRole("button", { name: "Show more" }));
  expect(next()).toBe(false);
  previous();
  expect(focused()).toBe("Two");
});

test("a row with actions is one stop, left from any of them, and one with nothing to press is none", () => {
  const account = (name: string, href?: string) => (
    <RowItem key={name}>
      <AccountRow
        avatar={null}
        name={name}
        handle={`@${name}`}
        href={href}
        end={href && <button>Allow {name}</button>}
      />
    </RowItem>
  );
  show(<RowList label="Requests">{[account("kai", "/@kai"), account("gone"), account("mio", "/@mio")]}</RowList>);

  next();
  expect(document.activeElement?.getAttribute("href")).toBe("/@kai");
  screen.getByRole("button", { name: "Allow kai" }).focus();
  next();
  expect(document.activeElement?.getAttribute("href")).toBe("/@mio");
});

test("a screen's feed comes before its rows, and a held key does not enter it", () => {
  show(
    <>
      {lists}
      <Feed label="Posts" busy={false} count={1} more={false}>
        <FeedItem id="1" position={1}>
          <article data-entry="" tabIndex={-1}>
            Post
          </article>
        </FeedItem>
      </Feed>
    </>,
  );

  expect(moveItemFocus(document, 1, { repeat: true })).toBe(false);
  next();
  expect(focused()).toBe("Post");
});

test("a screen with no row moves nothing", () => {
  show(<p>Nothing</p>);

  expect(next()).toBe(false);
});
