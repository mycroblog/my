// SPDX-License-Identifier: AGPL-3.0-only

// The composer kept on the screen (composer-on-screen.tsx) at the head of the frame's main column, over a column of
// posts long enough to scroll under it, beside the frame's New post that leads to it (`FrameAction`'s `leads`: its
// glyph alone in the rail, tonal with its label in the sidebar, by the toolbar's viewport): at rest; with a text taller
// than half the viewport leaves it, which the page cuts as it scrolls; with the form's error over its row; and the
// room held for it while it arrives. Scroll the page to see it held, its edge's shadow, and the cut. Its words are
// samples in English.

import { color } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState, type ReactNode } from "react";
import { Avatar } from "./avatar";
import { Button } from "./button";
import { CharCount, ComposerText } from "./composer";
import { ComposerOnScreen, ComposerOnScreenRoom } from "./composer-on-screen";
import { PlainTextEditor } from "./editor";
import { Byline, Entry, Stamp } from "./entry";
import { FormAlert } from "./form-page";
import { IconButton } from "./icon-button";
import { images } from "./samples";
import { Frame, FrameAction, FrameHeading, FrameMain, FrameMark, FrameSide, NavItem, NavList } from "./shell";

// A stand-in for the brand's wordmark, in the text's color of a scheme.
const wordmark = (fill: string) =>
  `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 44 24" width="44" height="24"><text x="2" y="19" font-family="system-ui, sans-serif" font-size="21" font-style="italic" font-weight="800" fill="${fill}">my</text></svg>`)}`;

const limit = 3000;
const line = "Notes from the first month of running a small server, for anyone who is thinking about it.";
/** A text of many lines, taller than half a viewport leaves the composer. */
const tall = Array.from({ length: 24 }, (_, n) => `${String(n + 1)}. ${line}`).join("\n");

const authors = [
  { name: "Mika", handle: "@mika@my.example", avatar: images.dusk },
  { name: "Ren", handle: "@ren@my.example", avatar: images.snow },
  { name: "Sora", handle: "@sora@my.example", avatar: images.logo },
];

/** A column of posts, long enough to scroll under the composer. */
function Posts() {
  return (
    <div className="grid gap-feed">
      {Array.from({ length: 16 }, (_, i) => {
        const author = authors[i % authors.length];
        if (author === undefined) return null;
        return (
          <Entry key={i} labelledBy={`post-${String(i)}`}>
            <Byline
              avatar={<Avatar name={author.name} src={author.avatar} size="post" decorative />}
              name={author.name}
              nameId={`post-${String(i)}`}
              handle={author.handle}
              end={
                <Stamp glyph={{ icon: "public", label: "Public" }} date={new Date(Date.now() - (i + 1) * 3_600_000)} />
              }
            />
            <p className="m-0">{`${line} The timeline is slow and that is the point.`}</p>
          </Entry>
        );
      })}
    </div>
  );
}

/** The frame at Home, its New post leading to what stands at the head of its main column. */
function Home({ children }: { children: ReactNode }) {
  return (
    <Frame>
      <FrameSide label="Main">
        <FrameMark href="/" label="my.example" light={wordmark(color.text.light)} dark={wordmark(color.text.dark)} />
        <FrameAction icon="compose" label="New post" leads onPress={() => undefined} />
        <NavList>
          <NavItem href="/" icon="home" label="Home" current />
          <NavItem href="/notifications" icon="notifications" label="Notifications" />
          <NavItem href="/settings" icon="settings" label="Settings" />
        </NavList>
      </FrameSide>
      <FrameMain>
        <FrameHeading>Home</FrameHeading>
        {children}
        <Posts />
      </FrameMain>
    </Frame>
  );
}

/** The composer with `text` written, and the form's error when `refused`. */
function Standing({ text = "", refused = false }: { text?: string; refused?: boolean }) {
  const [value, setValue] = useState(text);
  const left = limit - value.length;
  return (
    <Home>
      <ComposerOnScreen
        label="New post"
        onEscape={() => {
          setValue("");
        }}
        alert={refused ? <FormAlert>Posting did not finish. Try again.</FormAlert> : undefined}
        tools={
          <>
            <IconButton icon="attach" label="Add images" />
            <IconButton icon="poll" label="Add a poll" />
            <IconButton icon="drafts" label="Drafts" />
          </>
        }
        count={<CharCount left={left} near={20} label={`${String(left)} characters left`} />}
        action={
          <Button kind="primary" size="timeline" isDisabled={value === ""}>
            Post
          </Button>
        }
      >
        <ComposerText field end={<IconButton icon="emojiSmileys" label="Add emoji" />}>
          <PlainTextEditor
            namespace="story"
            look="composer"
            value={value}
            onChange={setValue}
            label="Text"
            placeholder="What's on your mind?"
            field
            ended
          />
        </ComposerText>
      </ComposerOnScreen>
    </Home>
  );
}

// Tagged `themes`: the check of every story shows each in dark too.
const meta = {
  title: "Composer on screen",
  tags: ["themes"],
  parameters: { layout: "fullscreen" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Nothing written: the field two lines tall, the row under it, and the posts the feed's gap under that. */
export const AtRest: Story = { render: () => <Standing /> };
/** A text taller than half the viewport leaves it: whole at the page's head, cut as the page scrolls. */
export const Tall: Story = { render: () => <Standing text={tall} /> };
/** The form's error directly over the row. */
export const Refused: Story = { render: () => <Standing text={line} refused /> };
/** The room held for it while it arrives: what follows stands where it will. */
export const Arriving: Story = {
  render: () => (
    <Home>
      <ComposerOnScreenRoom />
    </Home>
  ),
};
