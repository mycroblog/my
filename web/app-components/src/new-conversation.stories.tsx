// SPDX-License-Identifier: AGPL-3.0-only

// Starting a direct message from the Direct messages screen (FR-212, #3661), with static samples: New message on the
// list, a row of its own over the conversations (the pick dm-new-entry row), also over the line of an empty list; and
// the screen it opens (the pick dm-new-message chips), one form under the back button: the To field, whom the reader
// picked as chips (face, name, handle, ×) before where they type, what the search found opening under it, then the
// reply in place's box, its audience Direct and nothing else, Send unusable until someone is picked. Each screen is
// shown empty, with accounts found, with text written and nobody picked, with people picked, and with a send refused.
// The words, in `words`, are the catalogs': conversations.new.*, conversations.back, conversations.empty,
// compose.in_place.*, compose.visibility.direct, compose.attach, compose.emoji, timeline.list_add_button,
// timeline.list_added and events.people.found; the refusal is a reason the server gives
// (server:errors.status.posting_restricted).

import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useId, type ReactNode } from "react";
import {
  Avatar,
  BackButton,
  Button,
  CharCount,
  ComposerText,
  Entry,
  Feed,
  FeedItem,
  FeedNotice,
  FormAlert,
  FoundRows,
  IconButton,
  OpenRow,
  ScreenStack,
  ScreenTitle,
  Stack,
  StateText,
  useLocale,
} from "@my/design-system";
import { PlainTextEditor } from "@my/design-system/editor";
import { ago, images } from "@my/design-system/samples";
import { AccountLine } from "./account";
import { ConversationLine, ConversationReply, ConversationText } from "./conversation";
import { accountOf } from "./post.samples";

const rem = (px: number) => `${px / rootPx}rem`;
const minute = 60_000;
const hour = 60 * minute;

type Lang = "en" | "ja";
const useLang = (): Lang => (new Intl.Locale(useLocale().locale).language === "ja" ? "ja" : "en");

const words = {
  en: {
    list: "Direct messages",
    back: "Direct messages",
    title: "New message",
    newMessage: "New message",
    entryHint: "Only the people you pick can see it.",
    empty: "No direct messages yet.",
    unread: "Unread",
    more: "More",
    to: "To",
    find: "Name or @name@example.com",
    found: "People found",
    add: "Add",
    added: "Added",
    removeName: (name: string) => `Remove ${name}`,
    form: (names: string) => `Your message to ${names}`,
    sendTo: (names: string) => `Send to ${names}`,
    direct: "Direct",
    attach: "Add images",
    emoji: "Add emoji",
    send: "Send",
    text: "Message",
    placeholder: "Write a message",
    written: "Hi! Are you both coming to the photo walk on Saturday? I can bring the spare tripod.",
    refused:
      "A moderation action keeps your account from posting for now. To see why or to appeal, open “Account status” under “Account and data” in the settings.",
    query: "so",
    texts: [
      "Are you still coming on Saturday? I can bring the spare tripod if you need one.",
      "Sounds good to me. Let's meet at the station at 9.",
      "Thanks for the recommendation! The book arrived today.",
    ],
  },
  ja: {
    list: "DM",
    back: "DM",
    title: "新しいメッセージ",
    newMessage: "新しいメッセージ",
    entryHint: "見られるのは選んだ相手だけです。",
    empty: "DM はまだありません。",
    unread: "未読",
    more: "その他",
    to: "宛先",
    find: "名前か @name@example.com",
    found: "見つかった人",
    add: "追加",
    added: "追加済み",
    removeName: (name: string) => `${name} を外す`,
    form: (names: string) => `${names} へのメッセージ`,
    sendTo: (names: string) => `${names} に送信する`,
    direct: "ダイレクト",
    attach: "画像を添付",
    emoji: "絵文字を入れる",
    send: "送信する",
    text: "メッセージ",
    placeholder: "メッセージを書く",
    written: "こんにちは！ 土曜日の撮影散歩、2 人とも来られそう？ 予備の三脚を持っていくよ。",
    refused:
      "モデレーションの処分により、今はこのアカウントで投稿できません。理由の確認と異議申し立ては、設定の「アカウントとデータ」にある「アカウントの状態」からできます。",
    query: "so",
    texts: [
      "土曜日まだ来られそう？ 予備の三脚、必要なら持っていくよ。",
      "いいね。9 時に駅で待ち合わせよう。",
      "おすすめありがとう！ 本、今日届きました。",
    ],
  },
} as const;

type W = (typeof words)[Lang];

/** The people of the samples: Mika of this server, and Sora, Sorawit and Sōta, whom a search for "so" finds. */
const accounts = {
  en: {
    mika: accountOf({ name: "Mika", handle: "@mika@my.example", avatar: images.dusk }),
    ren: accountOf({ name: "Ren", handle: "@ren@my.example", avatar: images.snow }),
    aoi: accountOf({ name: "Aoi Tanaka", handle: "@aoi@my.example" }),
    sora: accountOf({ name: "Sora", handle: "@sora@social.example", avatar: images.logo }),
    sorawit: accountOf({ name: "Sorawit", handle: "@sorawit@my.example" }),
    sota: accountOf({ name: "Sōta", handle: "@sota@photos.example", avatar: images.snow }),
  },
  ja: {
    mika: accountOf({ name: "みか", handle: "@mika@my.example", avatar: images.dusk }),
    ren: accountOf({ name: "レン", handle: "@ren@my.example", avatar: images.snow }),
    aoi: accountOf({ name: "田中 葵", handle: "@aoi@my.example" }),
    sora: accountOf({ name: "そら", handle: "@sora@social.example", avatar: images.logo }),
    sorawit: accountOf({ name: "Sorawit", handle: "@sorawit@my.example" }),
    sota: accountOf({ name: "そうた", handle: "@sota@photos.example", avatar: images.snow }),
  },
};

type Account = ReturnType<typeof accountOf>;

/** A column of the timeline's width, with its side margin. */
const Column = ({ children }: { children: ReactNode }) => (
  <div style={{ maxWidth: rem(600), paddingInline: rem(16), paddingBlock: rem(16) }}>{children}</div>
);

const names = (lang: Lang, list: Account[]) =>
  new Intl.ListFormat(lang, { type: "conjunction" }).format(list.map((a) => a.display_name));

// ---------------------------------------------------------------------------------------------------------------------
// The list, and where New message sits on it.

/**
 * New message: a row that opens the new message's screen, its glyph, its name over the line that says who sees what is
 * sent, and the chevron; on the raised surface, a group of its own apart from the conversations under it.
 */
function NewEntry({ w }: { w: W }) {
  return (
    <div style={{ background: "var(--color-surface-raised)", borderRadius: rem(8), paddingInline: rem(12) }}>
      <OpenRow href="/conversations/new" icon="add" title={w.newMessage} hint={w.entryHint} />
    </div>
  );
}

function Conversations({ lang, w }: { lang: Lang; w: W }) {
  const a = accounts[lang];
  const rows = [
    { id: "c1", with: [a.mika], text: 0, at: 5 * minute, unread: true },
    { id: "c2", with: [a.ren, a.aoi], text: 1, at: hour, unread: false },
    { id: "c3", with: [a.sota], text: 2, at: 26 * hour, unread: false },
  ];
  return (
    <Feed label={w.list} count={rows.length} more={false} busy={false}>
      {rows.map((c, i) => (
        <FeedItem key={c.id} id={c.id} position={i + 1}>
          <Entry labelledBy={`${c.id}-names`}>
            <ConversationLine
              faces={c.with.map((p) => (
                <Avatar key={p.id} name={p.display_name} src={p.avatar?.small.url} size="row" decorative />
              ))}
              names={names(lang, c.with)}
              namesId={`${c.id}-names`}
              date={ago(c.at)}
              unread={c.unread ? w.unread : undefined}
              more={<IconButton icon="more" label={w.more} />}
            >
              <ConversationText lang={lang}>{w.texts[c.text]}</ConversationText>
            </ConversationLine>
          </Entry>
        </FeedItem>
      ))}
    </Feed>
  );
}

/** The Direct messages list, New message over it; `empty`, with no conversation. */
function ListEntry({ empty = false }: { empty?: boolean }) {
  const lang = useLang();
  const w = words[lang];
  return (
    <Column>
      <ScreenStack>
        <NewEntry w={w} />
        {empty ? <FeedNotice>{w.empty}</FeedNotice> : <Conversations lang={lang} w={w} />}
      </ScreenStack>
    </Column>
  );
}

// ---------------------------------------------------------------------------------------------------------------------
// The new message's screen.

/**
 * What the screen shows: nothing yet; accounts found while one is picked; text written with nobody picked; two picked
 * and written to; a send refused.
 */
type State = "empty" | "found" | "nobody" | "picked" | "refused";

/** Whom each state has picked, what it found, and what was written. */
function sampleOf(lang: Lang, state: State) {
  const a = accounts[lang];
  const w = words[lang];
  return {
    picked: state === "empty" || state === "nobody" ? [] : state === "found" ? [a.mika] : [a.mika, a.sora],
    found: state === "found" ? [a.sora, a.sorawit, a.sota] : [],
    query: state === "found" ? w.query : "",
    text: state === "nobody" || state === "picked" || state === "refused" ? w.written : "",
    refused: state === "refused",
  };
}

type Sample = ReturnType<typeof sampleOf>;

/** The reply in place's box: Direct, which nothing changes, the text, its tools, the count, and Send. */
function MessageBox({ s, w, lang }: { s: Sample; w: W; lang: Lang }) {
  const who = names(lang, s.picked);
  const nobody = s.picked.length === 0;
  return (
    <ConversationReply
      label={nobody ? w.title : w.form(who)}
      to={w.direct}
      visibility={w.direct}
      tools={
        <>
          <IconButton icon="attach" label={w.attach} />
          <IconButton icon="emojiSmileys" label={w.emoji} />
        </>
      }
      count={<CharCount left={500 - s.text.length} near={20} label={String(500 - s.text.length)} />}
      action={
        <Button
          // With nobody picked, Send loses its fill as well as its use: a faded primary still read as one to press.
          kind={nobody ? "secondary" : "primary"}
          size="timeline"
          isDisabled={nobody}
          aria-label={nobody ? w.send : w.sendTo(who)}
        >
          {w.send}
        </Button>
      }
    >
      <ComposerText roomy={false}>
        <PlainTextEditor
          namespace="story"
          look="composer"
          value={s.text}
          onChange={() => undefined}
          label={w.text}
          placeholder={w.placeholder}
        />
      </ComposerText>
      {s.refused && <FormAlert>{w.refused}</FormAlert>}
    </ConversationReply>
  );
}

const head = (w: W) => (
  <ScreenTitle back={<BackButton onPress={() => undefined}>{w.back}</BackButton>} glyph="direct">
    {w.title}
  </ScreenTitle>
);

/** What a search found, each with Add, or Added once picked. */
function FoundPeople({ s, w }: { s: Sample; w: W }) {
  if (s.found.length === 0) return null;
  const picked = new Set(s.picked.map((p) => p.id));
  return (
    <FoundRows label={w.found}>
      {s.found.map((a) => (
        <AccountLine
          key={a.id}
          account={a}
          end={picked.has(a.id) ? <StateText>{w.added}</StateText> : <Button size="timeline">{w.add}</Button>}
        />
      ))}
    </FoundRows>
  );
}

/**
 * A person picked, as a chip on the page's surface in the To field: their face, their name over their whole handle,
 * muted and small, which breaks anywhere rather than lose its server (two people of one name told apart, at 320 px
 * too), and × to remove them, a finger's target at every pointer.
 */
function Chip({ a, w }: { a: Account; w: W }) {
  return (
    <span
      style={{
        display: "inline-flex",
        alignItems: "center",
        gap: rem(8),
        paddingInlineStart: rem(8),
        paddingBlock: rem(2),
        borderRadius: rem(12),
        background: "var(--color-surface)",
        maxWidth: "100%",
        minWidth: 0,
      }}
    >
      <Avatar name={a.display_name} src={a.avatar?.small.url} size="inline" decorative />
      <span style={{ display: "flex", flexDirection: "column", minWidth: 0, lineHeight: 1.25 }}>
        <bdi>{a.display_name}</bdi>
        <bdi
          dir="ltr"
          style={{
            fontSize: "0.8125em",
            color: "var(--color-muted-text)",
            overflowWrap: "anywhere",
            textAlign: "start",
          }}
        >
          @{a.username}@{a.domain}
        </bdi>
      </span>
      <IconButton icon="close" square label={w.removeName(a.display_name)} />
    </span>
  );
}

/**
 * The new message: one form, as mail writes it. Its first line is the To field: whom the reader picked as chips, each
 * with ×, then where they type a name or a handle; what it finds opens under it; then the reply in place's box.
 */
function NewMessageScreen({ s, w, lang }: { s: Sample; w: W; lang: Lang }) {
  const id = useId();
  return (
    <ScreenStack>
      {head(w)}
      <Stack gap="entry">
        <div
          style={{
            background: "var(--color-surface-raised)",
            borderRadius: rem(8),
            paddingInline: rem(12),
            paddingBlock: rem(4),
          }}
        >
          <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: rem(6) }}>
            <label htmlFor={id} style={{ opacity: 0.7 }}>
              {w.to}
            </label>
            {s.picked.map((a) => (
              <Chip key={a.id} a={a} w={w} />
            ))}
            <input
              id={id}
              type="search"
              defaultValue={s.query}
              placeholder={w.find}
              autoComplete="off"
              style={{
                flex: `1 1 ${rem(96)}`,
                minWidth: rem(96),
                border: "none",
                background: "transparent",
                color: "inherit",
                font: "inherit",
                paddingBlock: rem(8),
                outline: "none",
              }}
            />
          </div>
        </div>
        <FoundPeople s={s} w={w} />
      </Stack>
      <MessageBox s={s} w={w} lang={lang} />
    </ScreenStack>
  );
}

function NewMessage({ state }: { state: State }) {
  const lang = useLang();
  const w = words[lang];
  return (
    <Column>
      <NewMessageScreen s={sampleOf(lang, state)} w={w} lang={lang} />
    </Column>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "New direct message", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The list with conversations, New message over them. */
export const ListWithEntry: Story = { render: () => <ListEntry /> };
/** The list with none: New message stays where it is, over a line that says there is none yet. */
export const ListEmpty: Story = { render: () => <ListEntry empty /> };
/** Nobody picked, nothing written: Send cannot be pressed. */
export const Empty: Story = { render: () => <NewMessage state="empty" /> };
/** Mika picked; "so" finds Sora, Sorawit and Sōta. */
export const Found: Story = { render: () => <NewMessage state="found" /> };
/** A message written, nobody picked: Send still cannot be pressed. */
export const NobodyPicked: Story = { render: () => <NewMessage state="nobody" /> };
/** Mika, of this server, and Sora, of another, picked, and a message written: Send can be pressed. */
export const Picked: Story = { render: () => <NewMessage state="picked" /> };
/** The send refused: what was written stays, a line before Send says why. */
export const Refused: Story = { render: () => <NewMessage state="refused" /> };
