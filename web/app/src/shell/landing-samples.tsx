// SPDX-License-Identifier: AGPL-3.0-only

// The sample content of the landing page: made-up people with drawn faces, their posts, and, for each tile of what
// else a member can do, a screen of it in miniature, drawn with the parts the app draws it with. Nothing here is a
// member's: the page shows no one's content, not even what is public. The drawings are the demo's (@my/platform's
// drawing), shown through `blob:` URLs, which the shell's policy allows.

import { handleOf, nameOf, Post, PostContent, type PostAccount, type PostStatus } from "@my/app-components";
import { Avatar, Byline, CaptionLine, SearchField, Stack, Stamp, useLocale } from "@my/design-system";
import { dawn, drawingObjectURL, portrait, sparkle, type Drawing, type RGB } from "@my/platform/drawing";
import type { ReactNode } from "react";
import { useStrings } from "../locale";

export const minute = 60_000;
export const hour = 60 * minute;
export const day = 24 * hour;

/** The color of each made-up person's face: those of this server, and four of other servers. */
const colors = {
  hana: [214, 92, 120],
  marco: [64, 120, 200],
  yuki: [90, 170, 210],
  sam: [230, 150, 60],
  layla: [120, 90, 190],
  ren: [70, 160, 110],
  mio: [240, 130, 90],
  theo: [96, 125, 139],
  echo: [72, 148, 164],
  far1: [52, 140, 140],
  far2: [160, 120, 70],
  far3: [110, 130, 170],
  far4: [180, 100, 150],
} as const satisfies Record<string, RGB>;

/** A made-up person, by the name their face is kept under. */
export type SampleFace = keyof typeof colors;

const portraits = Object.fromEntries(Object.entries(colors).map(([who, color]) => [who, portrait(color)])) as Record<
  SampleFace,
  Drawing
>;

/** The address of the drawn face of `who`. */
export const faceOf = (who: SampleFace): string => drawingObjectURL(portraits[who]);

/** The address of the sample photo, a ridge at dawn, and its size. */
export const samplePhoto = () => ({ url: drawingObjectURL(dawn), width: dawn.width, height: dawn.height });

/** The sample of a server's own emoji, a sparkle, as a reaction and a post carry it. */
export const sampleEmoji = () => {
  const url = drawingObjectURL(sparkle);
  return { shortcode: "sparkle", url, static_url: url };
};

/** The made-up people of this server, and Echo, a made-up bot of it, whose names are data, the same in every language. */
const locals = {
  hana: "Hana",
  marco: "Marco",
  yuki: "Yuki",
  sam: "Sam",
  layla: "Layla",
  ren: "Ren",
  mio: "Mio",
  theo: "Theo",
  echo: "Echo",
} as const satisfies Partial<Record<SampleFace, string>>;

/** A made-up person of this server. */
export type SampleLocal = keyof typeof locals;

/** The display name of a made-up person of this server. */
export const sampleName = (who: SampleLocal): string => locals[who];

function person(username: string, name: string, domain: string, face: SampleFace): PostAccount {
  return {
    id: `sample-${username}`,
    username,
    acct: username,
    domain,
    display_name: name,
    emojis: [],
    avatar: { small: { url: faceOf(face) } },
  };
}

/**
 * The domain of the made-up people: one reserved for examples, which no server has, so that a made-up post never bears
 * the handle of an account of this server.
 */
const sampleDomain = "mycroblog.example";

/** The made-up people, as accounts. */
export function samplePeople(): Record<SampleLocal, PostAccount> {
  const account = (who: SampleLocal) => person(who, locals[who], sampleDomain, who);
  return {
    hana: account("hana"),
    marco: account("marco"),
    yuki: account("yuki"),
    sam: account("sam"),
    layla: account("layla"),
    ren: account("ren"),
    mio: account("mio"),
    theo: account("theo"),
    echo: account("echo"),
  };
}

/** The domain of the made-up people of another server, reserved for examples too. */
const otherDomain = "another.example";

/** A made-up person of another server, named with its domain as the API names a remote account. */
export const sampleStranger = (username: string, name: string, face: SampleFace): PostAccount => ({
  ...person(username, name, otherDomain, face),
  acct: `${username}@${otherDomain}`,
});

/** The characters of `text` as HTML holds them. */
const escaped = (text: string) => text.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");

/** A text as the server renders a post's: one paragraph, its characters escaped. */
const paragraph = (text: string) => `<p>${escaped(text)}</p>`;

/**
 * What a post that mentions the made-up people `whom` before its `text` carries, as the server renders it: each
 * mention a link to its account's profile, and the accounts mentioned.
 */
export function mentioning(whom: readonly PostAccount[], text: string): Pick<PostStatus, "content" | "mentions"> {
  const url = (account: PostAccount) => `https://${account.domain}/@${account.username}`;
  const links = whom.map(
    (account) =>
      `<span class="h-card"><a href="${url(account)}" class="u-url mention">@<span>${escaped(account.username)}</span></a></span>`,
  );
  return {
    content: `<p>${[...links, escaped(text)].join(" ")}</p>`,
    mentions: whom.map((account) => ({
      id: account.id,
      username: account.username,
      acct: account.acct,
      url: url(account),
    })),
  };
}

/** A public post of the samples by `account`, written in `language` at the instant `at`. */
export function samplePost(
  id: string,
  account: PostAccount,
  text: string,
  language: string,
  at: number,
  more: Partial<PostStatus> = {},
): PostStatus {
  return {
    id: `sample-${id}`,
    account,
    content: paragraph(text),
    spoiler_text: "",
    visibility: "public",
    language,
    created_at: new Date(at).toISOString(),
    media_attachments: [],
    mentions: [],
    emojis: [],
    replies_count: 0,
    boosts_count: 0,
    favourites_count: 0,
    reactions: [],
    ...more,
  };
}

/** The sample of each tile of what else a member can do, by its key (landingFeatures). */
export function useLandingSamples(): Readonly<Record<string, ReactNode>> {
  const t = useStrings();
  const { locale } = useLocale();
  const now = Date.now();
  const people = samplePeople();
  // Someone on another server, who writes in another language than the reader's.
  const far = sampleStranger("ines", "Ines", "far2");
  const theirs = locale.startsWith("ja") ? "en" : "ja";
  const post = t("app.landing_sample_post");
  const poll = samplePost("poll", people.marco, t("app.landing_sample_poll"), locale, now - 2 * hour, {
    poll: {
      id: "sample-poll",
      expired: false,
      multiple: false,
      votes_count: 19,
      voters_count: 19,
      options: [
        { title: t("app.landing_sample_poll_first"), votes_count: 11 },
        { title: t("app.landing_sample_poll_second"), votes_count: 8 },
      ],
      voted: true,
      own_votes: [0],
    },
  });
  const warned = samplePost("cw", people.layla, t("app.landing_sample_cw_text"), locale, now - 4 * hour, {
    spoiler_text: t("app.landing_sample_cw"),
  });
  const quoted = samplePost("quoted", people.ren, t("app.landing_sample_quoted"), locale, now - 6 * hour);
  const quote = samplePost("quote", people.hana, t("app.landing_sample_quote"), locale, now - 5 * hour, {
    quote: { state: "accepted", quoted_status: quoted },
  });
  const article: PostStatus = {
    ...samplePost("article", people.hana, "", locale, now - 5 * hour),
    content: "",
    article: { title: t("app.landing_sample_article_title"), summary: t("app.landing_sample_article_summary") },
  };
  return {
    polls: <Post status={poll} review />,
    cw: <Post status={warned} review />,
    quotes: <Post status={quote} review />,
    articles: <Post status={article} review />,
    search: (
      <Stack gap="entry-room">
        {/* Hidden from assistive technology, its field's names are never heard: search's own word stands in. Its words
            are shown alone, with no clear. */}
        <SearchField
          id="landing-sample-search"
          label={t("app.search")}
          labelHidden
          value={t("app.landing_sample_search")}
          onChange={() => undefined}
          clearLabel={t("app.search")}
          readOnly
        />
        <Post status={samplePost("found", people.sam, post, locale, now - 2 * hour)} review />
      </Stack>
    ),
    // A post of someone on another server in their language, as the reader reads it translated: its byline, the
    // translation, and the line that says it was translated, without Show original, which a sample cannot do.
    translation: (
      <Stack gap="entry-line">
        <Byline
          avatar={<Avatar name={nameOf(far)} src={far.avatar?.small.url} size="post" decorative />}
          name={nameOf(far)}
          handle={handleOf(far)}
          end={<Stamp date={new Date(now - 40 * minute)} />}
        />
        <PostContent html={paragraph(post)} lang={locale} />
        <CaptionLine icon="translate">
          {t("app.landing_sample_translated", {
            language: new Intl.DisplayNames([locale], { type: "language" }).of(theirs) ?? theirs,
          })}
        </CaptionLine>
      </Stack>
    ),
  };
}
