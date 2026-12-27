// SPDX-License-Identifier: AGPL-3.0-only

// The cards of the pages of this server that a post links to (ADR-0062 §21), each in a post of a timeline: among their
// neighbours, the card of an outside page and of a voice chat room; an event in each of its states; a post with a
// picture above and beside its text, behind a content warning, with sensitive media and without text; an article with
// and without a cover; a profile with and without a bio; long titles, names and handles, in en and ja; and a post that
// quotes one with such a link, which draws none. The words are the catalog's (`useWords`), but for an article's.

import { Avatar, dateFormat, EventTime, PageCard, useLocale, useTimeZone } from "@my/design-system";
import { rootPx } from "@my/design-tokens";
import { Options } from "@my/devtools/options";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { AccountName, handleOf, nameOf } from "./account";
import { plainText } from "./diff";
import { useEventWhen } from "./event-time";
import { stringsIn } from "./locale";
import {
  PostAccountCard,
  PostEventCard,
  PostStatusCard,
  type PostEvent,
  type PostLinkedAccount,
  type PostLinkedStatus,
} from "./page-cards";
import { accountPath, eventPath, statusPath } from "./paths";
import { Post } from "./post";
import { accountOf, blurhashes, mediaPosts, roomPosts, scenes, statusOf, type TimelinePost } from "./post.samples";
import type { PostAccount } from "./status";

/** The words of the cards, in the story's locale; an article's is a sample of the design system's `article.kind`. */
function useWords() {
  const { t, lang } = stringsIn(useLocale().locale);
  return {
    event: t("page_card.event"),
    post: t("page_card.post"),
    article: lang === "ja" ? "記事" : "Article",
    profile: t("page_card.profile"),
    withheld: t("page_card.sensitive_media"),
  };
}

const hour = 3_600_000;
const day = 24 * hour;
// The stories' moment, fixed so that a shot shows the same days.
const now = Date.parse("2026-11-19T03:00:00Z");
const at = (ms: number) => new Date(now + ms).toISOString();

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
  starts_at: at(2 * day),
  ends_at: at(2 * day + 2 * hour),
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

/** A post of a timeline that says `text`, with `card` where its link card would be. */
function Linking({ text, card }: { text: string; card: ReactNode }) {
  const status = statusOf({ ...sampled("card-ja"), id: text, lang: "en", text, card: undefined }, text);
  return <Post status={{ ...status, card: undefined }} details={card} onAction={() => undefined} />;
}

/** One of the sample posts, as a timeline draws it. */
function Neighbour({ id }: { id: string }) {
  return <Post status={statusOf(sampled(id), id)} onAction={() => undefined} />;
}

const rem = (px: number) => `${px / rootPx}rem`;

/** A column of the timeline's width, with its side margin, which a post's surface and focus ring reach into. */
const Column = ({ children }: { children: ReactNode }) => (
  <div style={{ maxWidth: rem(600), paddingInline: rem(16) }}>{children}</div>
);

const EventCard = ({ of = event() }: { of?: PostEvent }) => (
  <PostEventCard event={of} now={now} kind={useWords().event} />
);

const StatusCard = ({ of, ...rest }: { of: PostLinkedStatus; size?: "large" | "small"; sensitive?: boolean }) => {
  const words = useWords();
  return (
    <PostStatusCard
      status={of}
      kind={of.title === undefined ? words.post : words.article}
      withheld={words.withheld}
      {...rest}
    />
  );
};

const ProfileCard = ({ of = profile() }: { of?: PostLinkedAccount }) => (
  <PostAccountCard account={of} kind={useWords().profile} />
);

/** Option `lead`: the day an event starts on, in a box at the card's start. */
function DateLead({ of }: { of: PostEvent }) {
  const start = new Date(of.starts_at);
  const { locale } = useLocale();
  const zone = useTimeZone();
  const part = (options: Intl.DateTimeFormatOptions) => dateFormat(locale, zone, options).format(start);
  return (
    <span
      style={{
        display: "grid",
        placeContent: "center",
        justifyItems: "center",
        flexShrink: 0,
        width: "var(--event-date-box)",
        height: "var(--event-date-box)",
        borderRadius: "var(--radius-control)",
        background: "var(--color-surface)",
        lineHeight: 1,
      }}
    >
      <span style={{ fontSize: "var(--text-caption)", color: "var(--color-muted-text)" }}>
        {part({ month: "short" })}
      </span>
      <span style={{ fontSize: "var(--text-title)" }}>{part({ day: "numeric" })}</span>
    </span>
  );
}

const face = (account: PostAccount) => (
  <Avatar name={nameOf(account)} src={account.avatar?.small.url} size="post" decorative />
);

/** Option `lead`: every card opens with a picture of its page, as a voice chat room's does with its icon. */
function LeadEvent({ of = event() }: { of?: PostEvent }) {
  const when = useEventWhen(of);
  return (
    <PageCard
      href={eventPath(of.id)}
      kind={useWords().event}
      lead={<DateLead of={of} />}
      title={of.title}
      time={<EventTime {...when} />}
      author={{ shown: `By ${nameOf(of.organizer)}` }}
    />
  );
}

const LeadStatus = ({ of }: { of: PostLinkedStatus }) => {
  const words = useWords();
  return (
    <PageCard
      href={statusPath(of)}
      kind={of.title === undefined ? words.post : `${words.article} · ${nameOf(of.account)}`}
      lead={face(of.account)}
      title={of.title ?? <AccountName account={of.account} />}
      text={of.excerpt}
      image={
        of.image === undefined
          ? undefined
          : { src: of.image.url, width: of.image.width, height: of.image.height, alt: of.image.description }
      }
    />
  );
};

const LeadProfile = ({ of = profile() }: { of?: PostLinkedAccount }) => (
  <PageCard
    href={accountPath(of)}
    kind={useWords().profile}
    lead={face(of)}
    title={<AccountName account={of} />}
    handle={handleOf(of)}
    text={plainText(of.note)}
  />
);

const meta = { title: "Page cards", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Each card between its neighbours, the card of an outside page and of a voice chat room, in one timeline. */
export const Timeline: Story = {
  render: () => (
    <Column>
      <Neighbour id="card-text" />
      <Options
        id="own-link-cards"
        variants={{
          line: (
            <>
              <Linking text="Come along on Saturday, newcomers welcome." card={<EventCard />} />
              <Linking text="This one stayed with me all day." card={<StatusCard of={linked()} />} />
              <Linking
                text="Worth the ten minutes if you ever thought of hosting."
                card={<StatusCard of={article({ image: picture(scenes.sea, "A calm sea") })} />}
              />
              <Linking text="Everyone should follow Sora." card={<ProfileCard />} />
            </>
          ),
          lead: (
            <>
              <Linking text="Come along on Saturday, newcomers welcome." card={<LeadEvent />} />
              <Linking text="This one stayed with me all day." card={<LeadStatus of={linked()} />} />
              <Linking
                text="Worth the ten minutes if you ever thought of hosting."
                card={<LeadStatus of={article({ image: picture(scenes.sea, "A calm sea") })} />}
              />
              <Linking text="Everyone should follow Sora." card={<LeadProfile />} />
            </>
          ),
        }}
      />
      <Neighbour id="room-start" />
      <Neighbour id="card-large" />
    </Column>
  ),
};

/** An event: ahead, in another zone than the reader's, its date polled, cancelled, ended, its organizer unavailable. */
export const Events: Story = {
  render: () => (
    <Column>
      <Linking text="Ahead." card={<EventCard />} />
      <Linking text="In New York." card={<EventCard of={event({ time_zone: "America/New_York" })} />} />
      <Linking text="Its date is polled." card={<EventCard of={event({ state: "unscheduled" })} />} />
      <Linking text="Cancelled." card={<EventCard of={event({ state: "canceled" })} />} />
      <Linking text="Over." card={<EventCard of={event({ starts_at: at(-3 * hour), ends_at: at(-hour) })} />} />
      <Linking
        text="Its organizer is unavailable."
        card={<EventCard of={event({ organizer: { ...accountOf({ name: "", handle: "" }), unavailable: true } })} />}
      />
    </Column>
  ),
};

/** A post: its text alone, with a picture, behind a warning, with sensitive media, and without text. */
export const Posts: Story = {
  render: () => (
    <Column>
      <Linking text="Text alone." card={<StatusCard of={linked()} />} />
      <Linking text="One line." card={<StatusCard of={linked({ excerpt: "Good morning, harbour." })} />} />
      <Linking
        text="With a picture."
        card={<StatusCard of={linked({ image: picture(scenes.dawn, "The harbour wall at dawn") })} />}
      />
      <Linking
        text="Behind a content warning."
        card={
          <StatusCard of={linked({ excerpt: "", content_warning: "The season finale, in detail", sensitive: true })} />
        }
      />
      <Linking text="With sensitive media." card={<StatusCard of={linked({ sensitive: true })} />} />
      <Linking
        text="A picture without text."
        card={<StatusCard of={linked({ excerpt: "", image: picture(scenes.forest, "A path between firs") })} />}
      />
      <Linking
        text="Sensitive media without text."
        card={<StatusCard of={linked({ excerpt: "", sensitive: true })} />}
      />
    </Column>
  ),
};

/** An article: with a cover and without, and sensitive. */
export const Articles: Story = {
  render: () => (
    <Column>
      <Linking text="With a cover." card={<StatusCard of={article({ image: picture(scenes.autumn) })} />} />
      <Linking text="Without a cover." card={<StatusCard of={article()} />} />
      <Linking text="Without a summary." card={<StatusCard of={article({ excerpt: "" })} />} />
      <Linking text="Sensitive." card={<StatusCard of={article({ sensitive: true })} />} />
    </Column>
  ),
};

/** The picture beside the text, for a reader who chose small cards, and covered, in a post that is sensitive. */
export const Pictures: Story = {
  render: () => (
    <Column>
      <Linking
        text="A post, small."
        card={<StatusCard of={linked({ image: picture(scenes.dawn, "The harbour wall at dawn") })} size="small" />}
      />
      <Linking
        text="An article, small."
        card={<StatusCard of={article({ image: picture(scenes.autumn) })} size="small" />}
      />
      <Linking
        text="In a sensitive post."
        card={<StatusCard of={article({ image: picture(scenes.autumn) })} sensitive />}
      />
    </Column>
  ),
};

/** A profile: with a bio, without one, and without a picture. */
export const Profiles: Story = {
  render: () => (
    <Column>
      <Linking text="With a bio." card={<ProfileCard />} />
      <Linking text="Without a bio." card={<ProfileCard of={profile({ note: "" })} />} />
      <Linking text="Without a picture." card={<ProfileCard of={{ ...hana, note: "<p>お茶と本。</p>" }} />} />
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
      <Linking text="An event." card={<EventCard of={event({ title: longTitle, organizer: longNamed })} />} />
      <Linking
        text="A cancelled event."
        card={<EventCard of={event({ title: longTitleJa, organizer: longNamedJa, state: "canceled" })} />}
      />
      <Linking
        text="A post."
        card={
          <StatusCard
            of={linked({ account: longNamed, excerpt: `https://example.social/${"a-very-long-path-".repeat(8)}` })}
          />
        }
      />
      <Linking
        text="An article, small."
        card={
          <StatusCard
            of={article({
              account: longNamedJa,
              title: longTitleJa,
              language: "ja",
              image: picture(scenes.snow),
            })}
            size="small"
          />
        }
      />
      <Linking
        text="A content warning."
        card={<StatusCard of={linked({ account: longNamed, excerpt: "", content_warning: longTitle })} />}
      />
      <Linking text="A profile." card={<ProfileCard of={profile({ ...longNamed })} />} />
      <Linking text="A profile, in ja." card={<ProfileCard of={profile({ ...longNamedJa })} />} />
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
        text: "The book club meets again on Saturday. https://my.example/events/1",
      },
    };
    const status = statusOf(quoting, quoting.id);
    return (
      <Column>
        <Post status={{ ...status, card: undefined }} onAction={() => undefined} />
      </Column>
    );
  },
};
