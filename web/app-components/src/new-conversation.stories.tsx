// SPDX-License-Identifier: AGPL-3.0-only

// Starting a direct message from the Direct messages screen (FR-212, #3661), in grey, as live options for the decider
// (ADR-0168 §1, ADR-0169 §9), with static samples: where New message sits on the list (with conversations, and with
// none), and the screen it opens, where the reader picks people by search, sees and removes whom they picked, and
// writes in the reply in place's box, whose audience is Direct and nothing else. Each screen is shown empty, with
// accounts found, with people picked and written to, and with a send refused. The words are placeholders.

import { rootPx } from "@my/design-tokens";
import { Options } from "@my/devtools/options";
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
  GroupHeading,
  IconButton,
  OpenRow,
  Row,
  RowItem,
  RowList,
  ScreenStack,
  ScreenTitle,
  SearchField,
  Stack,
  StateText,
  useLocale,
} from "@my/design-system";
import { PlainTextEditor } from "@my/design-system/editor";
import { ago, images } from "@my/design-system/samples";
import { AccountLine } from "./account";
import { ConversationHead, ConversationLine, ConversationReply, ConversationText } from "./conversation";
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
    entryHint: "Pick people, then write. Only they can see it.",
    entryField: "New message to…",
    empty: "No direct messages yet.",
    unread: "Unread",
    more: "More",
    to: "To",
    find: "Find people",
    findHint: "A name, or a whole @user@server of another server.",
    found: "People found",
    picked: "People to send to",
    add: "Add",
    added: "Added",
    remove: "Remove",
    removeName: (name: string) => `Remove ${name}`,
    clear: "Clear",
    write: "Write",
    change: "Change people",
    nobody: "Pick who to send to",
    toNames: (names: string) => `To ${names}`,
    form: (names: string) => `Your message to ${names}`,
    sendTo: (names: string) => `Send to ${names}`,
    direct: "Direct",
    attach: "Add images",
    emoji: "Add emoji",
    send: "Send",
    text: "Message",
    placeholder: "Write a message",
    written: "Hi! Are you both coming to the photo walk on Saturday? I can bring the spare tripod.",
    refused: "Sora's server did not accept the message. What you wrote is kept; try again later.",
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
    entryHint: "相手を選んでから書きます。見られるのは相手だけです。",
    entryField: "新しいメッセージの宛先…",
    empty: "DM はまだありません。",
    unread: "未読",
    more: "その他",
    to: "宛先",
    find: "相手を探す",
    findHint: "名前か、ほかのサーバーの人は @user@server を丸ごと。",
    found: "見つかった人",
    picked: "送る相手",
    add: "追加",
    added: "追加済み",
    remove: "外す",
    removeName: (name: string) => `${name} を外す`,
    clear: "消去",
    write: "書く",
    change: "相手を変える",
    nobody: "送る相手を選んでください",
    toNames: (names: string) => `宛先: ${names}`,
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
      "そらさんのサーバーがメッセージを受け付けませんでした。書いた内容は残っています。時間をおいてもう一度送ってください。",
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

/** A column of the timeline's width, with its side margin, in grey: the information design before any colour. */
const Column = ({ children }: { children: ReactNode }) => (
  <div style={{ maxWidth: rem(600), paddingInline: rem(16), paddingBlock: rem(16), filter: "grayscale(1)" }}>
    {children}
  </div>
);

const names = (lang: Lang, list: Account[]) =>
  new Intl.ListFormat(lang, { type: "conjunction" }).format(list.map((a) => a.display_name));

// ---------------------------------------------------------------------------------------------------------------------
// The list, and where New message sits on it.

/** The entry to a new message, by where it sits. */
type EntryPlace = "button" | "row" | "field";

function NewEntry({ place, w }: { place: EntryPlace; w: W }) {
  const id = useId();
  if (place === "button")
    return (
      <Row justify="end">
        <Button kind="secondary" size="target">
          {w.newMessage}
        </Button>
      </Row>
    );
  if (place === "row") return <OpenRow href="/conversations/new" icon="add" title={w.newMessage} hint={w.entryHint} />;
  return <SearchField id={id} label={w.entryField} labelHidden clearLabel={w.clear} onChange={() => undefined} />;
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

/** The Direct messages list with each place of New message; `empty`, with no conversation. */
function ListEntry({ empty = false }: { empty?: boolean }) {
  const lang = useLang();
  const w = words[lang];
  const list = (place: EntryPlace) => (
    <ScreenStack>
      <NewEntry place={place} w={w} />
      {empty ? <FeedNotice>{w.empty}</FeedNotice> : <Conversations lang={lang} w={w} />}
    </ScreenStack>
  );
  return (
    <Column>
      <Options id="dm-new-entry" variants={{ button: list("button"), row: list("row"), field: list("field") }} />
    </Column>
  );
}

// ---------------------------------------------------------------------------------------------------------------------
// The new message's screen.

/** What the screen shows: nothing yet, accounts found while one is picked, two picked and written to, a send refused. */
type State = "empty" | "found" | "picked" | "refused";

/** Whom each state has picked, what it found, and what was written. */
function sampleOf(lang: Lang, state: State) {
  const a = accounts[lang];
  const w = words[lang];
  return {
    picked: state === "empty" ? [] : state === "found" ? [a.mika] : [a.mika, a.sora],
    found: state === "found" ? [a.sora, a.sorawit, a.sota] : [],
    query: state === "found" ? w.query : "",
    text: state === "picked" || state === "refused" ? w.written : "",
    refused: state === "refused",
  };
}

type Sample = ReturnType<typeof sampleOf>;

/** The reply in place's box: to whom (or that nobody is picked yet), Direct, the text, tools, count and Send. */
function MessageBox({ s, w, lang, to = true }: { s: Sample; w: W; lang: Lang; to?: boolean }) {
  const who = names(lang, s.picked);
  const nobody = s.picked.length === 0;
  return (
    <ConversationReply
      label={w.form(nobody ? w.to : who)}
      to={to ? (nobody ? w.nobody : w.toNames(who)) : w.direct}
      visibility={w.direct}
      tools={
        <>
          <IconButton icon="attach" label={w.attach} />
          <IconButton icon="emojiSmileys" label={w.emoji} />
        </>
      }
      count={<CharCount left={500 - s.text.length} near={20} label={String(500 - s.text.length)} />}
      action={
        <Button kind="primary" size="timeline" isDisabled={nobody} aria-label={nobody ? w.send : w.sendTo(who)}>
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

/** A person picked, as a chip: their face and name, and × to remove them. */
function Chip({ a, w, inField = false }: { a: Account; w: W; inField?: boolean }) {
  return (
    <span
      style={{
        display: "inline-flex",
        alignItems: "center",
        gap: rem(6),
        paddingInlineStart: rem(4),
        borderRadius: rem(999),
        background: inField ? "var(--color-surface)" : "var(--color-surface-raised)",
        maxWidth: "100%",
      }}
    >
      <Avatar name={a.display_name} src={a.avatar?.small.url} size="inline" decorative />
      <bdi style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{a.display_name}</bdi>
      <IconButton icon="close" label={w.removeName(a.display_name)} />
    </span>
  );
}

/**
 * Chips: one form, as mail writes it. Its first line is the To field: whom the reader picked as chips, each with ×,
 * then where they type a name; what it finds opens under it, inside the form; then the text and Send.
 */
function ChipsScreen({ s, w, lang }: { s: Sample; w: W; lang: Lang }) {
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
          <Row wrap align="center" gap="entry-caption">
            <label htmlFor={id} style={{ opacity: 0.7 }}>
              {w.to}
            </label>
            {s.picked.map((a) => (
              <Chip key={a.id} a={a} w={w} inField />
            ))}
            <input
              id={id}
              type="search"
              defaultValue={s.query}
              placeholder={s.picked.length === 0 ? w.find : undefined}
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
          </Row>
        </div>
        <FoundPeople s={s} w={w} />
      </Stack>
      <MessageBox s={s} w={w} lang={lang} to={false} />
    </ScreenStack>
  );
}

/**
 * Rows: the list members' screen, as it is. The field finds people, what it found under it with Add; whom the reader
 * picked as rows under To, each with Remove; then the reply in place's box, its line naming them.
 */
function RowsScreen({ s, w, lang }: { s: Sample; w: W; lang: Lang }) {
  const id = useId();
  return (
    <ScreenStack>
      {head(w)}
      <SearchField
        id={id}
        label={w.find}
        hint={w.findHint}
        defaultValue={s.query}
        clearLabel={w.clear}
        onChange={() => undefined}
      />
      <FoundPeople s={s} w={w} />
      {s.picked.length > 0 && (
        <Stack gap="entry-caption">
          <GroupHeading>{w.to}</GroupHeading>
          <RowList label={w.picked}>
            {s.picked.map((a) => (
              <RowItem key={a.id}>
                <AccountLine
                  account={a}
                  end={
                    <Button size="timeline" kind="quiet" aria-label={w.removeName(a.display_name)}>
                      {w.remove}
                    </Button>
                  }
                />
              </RowItem>
            ))}
          </RowList>
        </Stack>
      )}
      <MessageBox s={s} w={w} lang={lang} />
    </ScreenStack>
  );
}

/**
 * Steps: first whom, then what. The first step picks: the chips of whom the reader picked, the field, what it found,
 * and Write, which needs one picked. The second writes under the head the conversation will have (the people's faces
 * and names, Change to go back to the first step), so the reader sees the conversation it starts.
 */
function StepsScreen({ s, w, lang }: { s: Sample; w: W; lang: Lang }) {
  const id = useId();
  if (s.text === "")
    return (
      <ScreenStack>
        {head(w)}
        {s.picked.length > 0 && (
          <Row wrap gap="chip-spacing" role="group" aria-label={w.picked}>
            {s.picked.map((a) => (
              <Chip key={a.id} a={a} w={w} />
            ))}
          </Row>
        )}
        <SearchField
          id={id}
          label={w.find}
          hint={w.findHint}
          defaultValue={s.query}
          clearLabel={w.clear}
          onChange={() => undefined}
        />
        <FoundPeople s={s} w={w} />
        <Row justify="end">
          <Button kind="primary" size="target" isDisabled={s.picked.length === 0}>
            {w.write}
          </Button>
        </Row>
      </ScreenStack>
    );
  return (
    <ScreenStack>
      <ConversationHead
        back={<BackButton onPress={() => undefined}>{w.back}</BackButton>}
        faces={s.picked.map((a) => (
          <Avatar key={a.id} name={a.display_name} src={a.avatar?.small.url} size="row" decorative />
        ))}
        more={<IconButton icon="edit" label={w.change} />}
      >
        {names(lang, s.picked)}
      </ConversationHead>
      <MessageBox s={s} w={w} lang={lang} to={false} />
    </ScreenStack>
  );
}

function NewMessage({ state }: { state: State }) {
  const lang = useLang();
  const w = words[lang];
  const s = sampleOf(lang, state);
  return (
    <Column>
      <Options
        id="dm-new-message"
        variants={{
          chips: <ChipsScreen s={s} w={w} lang={lang} />,
          rows: <RowsScreen s={s} w={w} lang={lang} />,
          steps: <StepsScreen s={s} w={w} lang={lang} />,
        }}
      />
    </Column>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "New direct message", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The list with conversations, New message in each place. */
export const ListWithEntry: Story = { render: () => <ListEntry /> };
/** The list with none: New message stays where it is, over a line that says there is none yet. */
export const ListEmpty: Story = { render: () => <ListEntry empty /> };
/** Nobody picked, nothing written: Send cannot be pressed. */
export const Empty: Story = { render: () => <NewMessage state="empty" /> };
/** Mika picked; "so" finds Sora, Sorawit and Sōta. */
export const Found: Story = { render: () => <NewMessage state="found" /> };
/** Mika, of this server, and Sora, of another, picked, and a message written. */
export const Picked: Story = { render: () => <NewMessage state="picked" /> };
/** The send refused: what was written stays, a line before Send says why. */
export const Refused: Story = { render: () => <NewMessage state="refused" /> };
