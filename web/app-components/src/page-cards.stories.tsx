// SPDX-License-Identifier: AGPL-3.0-only

// The cards of the pages of this server that a post links to (ADR-0062 §21), each in a post of a timeline: among their
// neighbours, the card of an outside page and of a voice chat room; an event in each of its states; a post with a
// picture above and beside its text, behind a content warning, with sensitive media and without text; an article with
// and without a cover; a profile with and without a bio; long titles, names and handles, in en and ja; and a post that
// quotes one with such a link, which draws none. Each is the post itself, from a status with what its link names.

import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { accountPath, eventPath, statusPath } from "./paths";
import { Post } from "./post";
import { ServerDomain } from "./post-content";
import { accountOf, blurhashes, mediaPosts, roomPosts, scenes, statusOf, type TimelinePost } from "./post.samples";
import type { PostAccount, PostEvent, PostLinkedAccount, PostLinkedStatus } from "./status";

const hour = 3_600_000;
const day = 24 * hour;
// The stories' events, on fixed days, so that a shot shows the same ones: ahead of any reader, or past for all. A card
// names no year.
const ahead = Date.parse("2096-11-15T03:00:00Z");
const past = Date.parse("2026-11-19T03:00:00Z");
const iso = (ms: number) => new Date(ms).toISOString();

const sampled = (id: string): TimelinePost => {
  const post = [...mediaPosts, ...roomPosts].find((p) => p.id === id);
  if (post === undefined) throw new Error(`no sample post ${id}`);
  return post;
};

const hana: PostAccount = accountOf(sampled("card-ja").author);
const lena: PostAccount = accountOf(sampled("card-large").author);
const sora: PostAccount = accountOf(sampled("room-ended").author);
const longNamed: PostAccount = accountOf({
  name: "Bartholomew Fitzgerald-Montgomery, keeper of the very small server",
  handle: "@bartholomew.fitzgerald.montgomery@a-rather-long-instance-name.example.social",
});
const longNamedJa: PostAccount = accountOf({
  name: "写真と本とお茶が好きな山田はなこ（小さなサーバーの管理人をしています）",
  handle: "@yamada_hanako_photos_books_tea@my.example",
});

const event = (over: Partial<PostEvent> = {}): PostEvent => ({
  id: "1",
  title: "Book club: The Left Hand of Darkness",
  starts_at: iso(ahead + 2 * day),
  ends_at: iso(ahead + 2 * day + 2 * hour),
  time_zone: "Asia/Tokyo",
  state: "scheduled",
  organizer: sora,
  ...over,
});

const picture = (src: string, description?: string): NonNullable<PostLinkedStatus["image"]> => ({
  url: src,
  width: 1200,
  height: 750,
  blurhash: blurhashes.get(src),
  description,
});

const linked = (over: Partial<PostLinkedStatus> = {}): PostLinkedStatus => ({
  id: "2",
  account: lena,
  excerpt:
    "The harbour was empty this morning, so I walked the whole wall to the lighthouse and back. The keeper waved. I think that was the first time anyone has seen him outside in the daylight.",
  language: "en",
  sensitive: false,
  ...over,
});

const article = (over: Partial<PostLinkedStatus> = {}): PostLinkedStatus =>
  linked({
    id: "3",
    title: "Running a small server for five years",
    excerpt: "What it cost, what broke, who helped, and why I would start it again tomorrow with the same three rules.",
    ...over,
  });

const profile = (over: Partial<PostLinkedAccount> = {}): PostLinkedAccount => ({
  ...sora,
  note: "<p>Radio at night, bread in the morning.</p><p>I host the study room on weekdays and answer slowly on purpose.</p>",
  ...over,
});

/** What a post links to, one of the three, as its status has it. */
type Links = { event: PostEvent } | { linked_status: PostLinkedStatus } | { linked_account: PostLinkedAccount };

const pathOf = (links: Links) =>
  "event" in links
    ? eventPath(links.event.id)
    : "linked_status" in links
      ? statusPath(links.linked_status)
      : accountPath(links.linked_account);

/** A post of a timeline that says `text` and ends with the link to the page of `links`, whose card it draws. */
function Linking({
  text,
  links,
  small = false,
  sensitive = false,
}: {
  text: string;
  links: Links;
  small?: boolean;
  sensitive?: boolean;
}) {
  const status = statusOf(
    {
      ...sampled("card-ja"),
      id: text,
      lang: "en",
      text: `${text} https://my.example${pathOf(links)}`,
      card: undefined,
    },
    text,
  );
  return (
    <Post status={{ ...status, ...links, sensitive }} cardSize={small ? "small" : "large"} onAction={() => undefined} />
  );
}

/** One of the sample posts, as a timeline draws it. */
function Neighbour({ id }: { id: string }) {
  return <Post status={statusOf(sampled(id), id)} onAction={() => undefined} />;
}

const rem = (px: number) => `${px / rootPx}rem`;

/** A column of the timeline's width, with its side margin, which a post's surface and focus ring reach into. */
const Column = ({ children }: { children: ReactNode }) => (
  <ServerDomain value="my.example">
    <div style={{ maxWidth: rem(600), paddingInline: rem(16) }}>{children}</div>
  </ServerDomain>
);

const meta = { title: "Page cards", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Each card between its neighbours, the card of an outside page and of a voice chat room, in one timeline. */
export const Timeline: Story = {
  render: () => (
    <Column>
      <Neighbour id="card-text" />
      <Linking text="Come along on Saturday, newcomers welcome." links={{ event: event() }} />
      <Linking text="This one stayed with me all day." links={{ linked_status: linked() }} />
      <Linking
        text="Worth the ten minutes if you ever thought of hosting."
        links={{ linked_status: article({ image: picture(scenes.sea, "A calm sea") }) }}
      />
      <Linking text="Everyone should follow Sora." links={{ linked_account: profile() }} />
      <Neighbour id="room-start" />
      <Neighbour id="card-large" />
    </Column>
  ),
};

/** An event: ahead, in another zone than the reader's, its date polled, cancelled, ended, its organizer unavailable. */
export const Events: Story = {
  render: () => (
    <Column>
      <Linking text="Ahead." links={{ event: event() }} />
      <Linking text="In New York." links={{ event: event({ time_zone: "America/New_York" }) }} />
      <Linking text="Its date is polled." links={{ event: event({ state: "unscheduled" }) }} />
      <Linking text="Cancelled." links={{ event: event({ state: "canceled" }) }} />
      <Linking text="Over." links={{ event: event({ starts_at: iso(past), ends_at: iso(past + 2 * hour) }) }} />
      <Linking
        text="Its organizer is unavailable."
        links={{ event: event({ organizer: { ...accountOf({ name: "", handle: "" }), unavailable: true } }) }}
      />
    </Column>
  ),
};

/** A post: its text alone, with a picture, behind a warning, with sensitive media, and without text. */
export const Posts: Story = {
  render: () => (
    <Column>
      <Linking text="Text alone." links={{ linked_status: linked() }} />
      <Linking text="One line." links={{ linked_status: linked({ excerpt: "Good morning, harbour." }) }} />
      <Linking
        text="With a picture."
        links={{ linked_status: linked({ image: picture(scenes.dawn, "The harbour wall at dawn") }) }}
      />
      <Linking
        text="Behind a content warning."
        links={{
          linked_status: linked({ excerpt: "", content_warning: "The season finale, in detail", sensitive: true }),
        }}
      />
      <Linking text="With sensitive media." links={{ linked_status: linked({ sensitive: true }) }} />
      <Linking
        text="A picture without text."
        links={{ linked_status: linked({ excerpt: "", image: picture(scenes.forest, "A path between firs") }) }}
      />
      <Linking
        text="Sensitive media without text."
        links={{ linked_status: linked({ excerpt: "", sensitive: true }) }}
      />
    </Column>
  ),
};

/** An article: with a cover and without, and sensitive. */
export const Articles: Story = {
  render: () => (
    <Column>
      <Linking text="With a cover." links={{ linked_status: article({ image: picture(scenes.autumn) }) }} />
      <Linking text="Without a cover." links={{ linked_status: article() }} />
      <Linking text="Without a summary." links={{ linked_status: article({ excerpt: "" }) }} />
      <Linking text="Sensitive." links={{ linked_status: article({ sensitive: true }) }} />
    </Column>
  ),
};

/** The picture beside the text, for a reader who chose small cards, and covered, in a post that is sensitive. */
export const Pictures: Story = {
  render: () => (
    <Column>
      <Linking
        text="A post, small."
        links={{ linked_status: linked({ image: picture(scenes.dawn, "The harbour wall at dawn") }) }}
        small
      />
      <Linking text="An article, small." links={{ linked_status: article({ image: picture(scenes.autumn) }) }} small />
      <Linking
        text="In a sensitive post."
        links={{ linked_status: article({ image: picture(scenes.autumn) }) }}
        sensitive
      />
    </Column>
  ),
};

/** A profile: with a bio, without one, and without a picture. */
export const Profiles: Story = {
  render: () => (
    <Column>
      <Linking text="With a bio." links={{ linked_account: profile() }} />
      <Linking text="Without a bio." links={{ linked_account: profile({ note: "" }) }} />
      <Linking text="Without a picture." links={{ linked_account: { ...hana, note: "<p>お茶と本。</p>" } }} />
    </Column>
  ),
};

const longTitle =
  "An evening of slow readings, shared soup and unhurried arguments about what a small server owes the people on it";
const longTitleJa =
  "小さなサーバーの管理人が集まって、これまでに困ったことと助けられたことをゆっくり話す夜の会（途中参加も歓迎）";

/** Long titles, names and handles, in en and ja. */
export const Long: Story = {
  render: () => (
    <Column>
      <Linking text="An event." links={{ event: event({ title: longTitle, organizer: longNamed }) }} />
      <Linking
        text="A cancelled event."
        links={{ event: event({ title: longTitleJa, organizer: longNamedJa, state: "canceled" }) }}
      />
      <Linking
        text="A post."
        links={{
          linked_status: linked({
            account: longNamed,
            excerpt: `https://example.social/${"a-very-long-path-".repeat(8)}`,
          }),
        }}
      />
      <Linking
        text="An article, small."
        links={{
          linked_status: article({
            account: longNamedJa,
            title: longTitleJa,
            language: "ja",
            image: picture(scenes.snow),
          }),
        }}
        small
      />
      <Linking
        text="A content warning."
        links={{ linked_status: linked({ account: longNamed, excerpt: "", content_warning: longTitle }) }}
      />
      <Linking text="A profile." links={{ linked_account: profile({ ...longNamed }) }} />
      <Linking text="A profile, in ja." links={{ linked_account: profile({ ...longNamedJa }) }} />
    </Column>
  ),
};

/** A post that quotes one with a link to an event: the quote keeps the plain link and draws no card. */
export const InQuote: Story = {
  render: () => {
    const quoting: TimelinePost = {
      ...sampled("card-large"),
      id: "quoting",
      text: "Who is coming with me?",
      quote: {
        lang: "en",
        author: sampled("room-ended").author,
        ago: 3 * hour,
        visibility: "public",
        text: `The book club meets again on Saturday. https://my.example${eventPath(event().id)}`,
      },
    };
    const status = statusOf(quoting, quoting.id);
    const quoted = status.quote?.quoted_status;
    return (
      <Column>
        <Post
          status={{
            ...status,
            quote: {
              state: "accepted",
              quoted_status: quoted === undefined ? undefined : { ...quoted, event: event() },
            },
          }}
          onAction={() => undefined}
        />
      </Column>
    );
  },
};
