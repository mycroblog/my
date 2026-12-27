// SPDX-License-Identifier: AGPL-3.0-only

// The menus of a post, open at rest under the button that opened it (pressed, as while the menu is open), a story per
// menu: the more menu on another's post, with one item hovered and one focused from the keyboard; the more menu on
// one's own post, bookmarked; the boost button's menu of a boosted post, its count and on state kept; and the more menu
// of a profile of another server's account and of an event, for its organizer, for its organizer once it was cancelled
// (Share alone) and for another reader, each named More and opening with what reaches the page (its original, Share)
// as a post's does. Their labels are samples in the reader's language
// (`lang`); a label whose action asks for a confirmation ends in "…".

import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { IconButton } from "./icon-button";
import { MenuButton, MenuGroup, MenuItem, MenuPanel } from "./menu";
import { Preview, PreviewItems, type PreviewState } from "./preview";

const rem = (px: number) => `${px / rootPx}rem`;

type Lang = "en" | "ja";

// The design system reads no catalog: these are copies of the app's words (appcomponents:post.*, appfeatures:profile.*,
// events.*, report.*), kept to them by hand.
const labels = {
  en: {
    boost: "Boost",
    quote: "Quote",
    more: "More",
    link: "Copy link",
    open: "Open original page",
    share: "Share",
    bookmark: "Bookmark",
    unbookmark: "Remove bookmark",
    edit: "Edit",
    redraft: "Delete and redraft…",
    delete: "Delete…",
    boostWaits: "Your boost goes out once @layla approves it",
    quoteWaits: "Your quote shows this post once @layla approves it",
    addToList: "Add to list",
    hideBoosts: "Hide boosts",
    mute: "Mute",
    block: "Block…",
    report: "Report…",
    muteServer: "Mute server",
    change: "Change the event",
    invitations: "Invitations",
    coorganizers: "Co-organizers",
    cancel: "Cancel the event…",
    reportEvent: "Report the event…",
  },
  ja: {
    boost: "ブースト",
    quote: "引用",
    more: "その他",
    link: "リンクをコピー",
    open: "元のページを開く",
    share: "共有",
    bookmark: "ブックマーク",
    unbookmark: "ブックマークを外す",
    edit: "編集",
    redraft: "削除して書き直す…",
    delete: "削除…",
    boostWaits: "@laylaさんが承認すると、ブーストされます",
    quoteWaits: "@laylaさんが承認すると、引用にこの投稿が表示されます",
    addToList: "リストに追加",
    hideBoosts: "ブーストを隠す",
    mute: "ミュート",
    block: "ブロック…",
    report: "通報…",
    muteServer: "サーバーをミュート",
    change: "イベントを変更",
    invitations: "招待",
    coorganizers: "共同主催者",
    cancel: "イベントを中止…",
    reportEvent: "イベントを通報…",
  },
} as const;

// The space between a button and its menu, as the popover places it, in px.
const menuOffset = 4;

// A post's more menu: what reaches the post (copy link, open original, share), then the bookmark toggle on its own;
// then for one's own post edit, then delete-and-redraft and delete last and apart.
function MoreItems({ lang, own, bookmarked }: { lang: Lang; own: boolean; bookmarked: boolean }) {
  const l = labels[lang];
  return (
    <>
      <MenuGroup>
        <MenuItem id="link" icon="link">
          {l.link}
        </MenuItem>
        {!own && (
          <MenuItem id="open" icon="open">
            {l.open}
          </MenuItem>
        )}
        <MenuItem id="share" icon="share">
          {l.share}
        </MenuItem>
      </MenuGroup>
      <MenuGroup>
        <MenuItem id="bookmark" icon="bookmark" on={bookmarked}>
          {bookmarked ? l.unbookmark : l.bookmark}
        </MenuItem>
      </MenuGroup>
      {own && (
        <>
          <MenuGroup>
            <MenuItem id="edit" icon="edit">
              {l.edit}
            </MenuItem>
          </MenuGroup>
          <MenuGroup>
            <MenuItem id="redraft" icon="redraft">
              {l.redraft}
            </MenuItem>
            <MenuItem id="delete" icon="delete">
              {l.delete}
            </MenuItem>
          </MenuGroup>
        </>
      )}
    </>
  );
}

/** The more button pressed and its menu under it, its end at the button's end; `states` shows items in a state. */
function MoreMenu({
  lang,
  own = false,
  bookmarked = false,
  states = {},
}: {
  lang: Lang;
  own?: boolean;
  bookmarked?: boolean;
  states?: Record<string, PreviewState>;
}) {
  return (
    <div lang={lang} style={{ display: "grid", gap: rem(menuOffset), justifyItems: "end", maxWidth: rem(360) }}>
      <Preview state="pressed">
        <IconButton icon="more" label={labels[lang].more} />
      </Preview>
      <PreviewItems states={states}>
        <MenuPanel label={labels[lang].more}>
          <MoreItems lang={lang} own={own} bookmarked={bookmarked} />
        </MenuPanel>
      </PreviewItems>
    </div>
  );
}

/** A more button pressed, named `label`, and its menu of `children` under it, its end at the button's end. */
function PageMenu({ lang, label, children }: { lang: Lang; label: string; children: ReactNode }) {
  return (
    <div lang={lang} style={{ display: "grid", gap: rem(menuOffset), justifyItems: "end", maxWidth: rem(360) }}>
      <Preview state="pressed">
        <IconButton icon="more" label={label} />
      </Preview>
      <MenuPanel label={label}>{children}</MenuPanel>
    </div>
  );
}

/**
 * A profile's more menu, of another server's account the reader follows: what reaches the profile (its original page,
 * Share), then what the reader does with the account, under its handle, then with its server, under the server's name.
 */
function ProfileMenu({ lang }: { lang: Lang }) {
  const l = labels[lang];
  return (
    <PageMenu lang={lang} label={l.more}>
      <MenuGroup>
        <MenuItem id="open" icon="open">
          {l.open}
        </MenuItem>
        <MenuItem id="share" icon="share">
          {l.share}
        </MenuItem>
      </MenuGroup>
      <MenuGroup title="@sora@photos.example">
        <MenuItem id="add-to-list" icon="list" opens="">
          {l.addToList}
        </MenuItem>
        <MenuItem id="boosts" icon="hidden">
          {l.hideBoosts}
        </MenuItem>
        <MenuItem id="mute" icon="mute" opens="">
          {l.mute}
        </MenuItem>
        <MenuItem id="block" icon="block">
          {l.block}
        </MenuItem>
        <MenuItem id="report" icon="report">
          {l.report}
        </MenuItem>
      </MenuGroup>
      <MenuGroup title="photos.example">
        <MenuItem id="mute-server" icon="mute">
          {l.muteServer}
        </MenuItem>
      </MenuGroup>
    </PageMenu>
  );
}

/**
 * An event's More: Share first, as a post's and a profile's; then, for its organizer (`organizer`), changing it, its
 * invitations and co-organizers, and cancelling it last and apart, none of them once it was cancelled; for another
 * reader (`reader`), reporting it.
 */
function EventMenu({ lang, as }: { lang: Lang; as: "organizer" | "cancelled" | "reader" }) {
  const l = labels[lang];
  return (
    <PageMenu lang={lang} label={l.more}>
      <MenuGroup>
        <MenuItem id="share" icon="share">
          {l.share}
        </MenuItem>
      </MenuGroup>
      {as === "organizer" && (
        <>
          <MenuGroup>
            <MenuItem id="edit" icon="edit">
              {l.change}
            </MenuItem>
            <MenuItem id="invitations" icon="invite">
              {l.invitations}
            </MenuItem>
            <MenuItem id="coorganizers" icon="members">
              {l.coorganizers}
            </MenuItem>
          </MenuGroup>
          <MenuGroup>
            <MenuItem id="cancel" icon="eventCancelled">
              {l.cancel}
            </MenuItem>
          </MenuGroup>
        </>
      )}
      {as === "reader" && (
        <MenuGroup>
          <MenuItem id="report" icon="report">
            {l.reportEvent}
          </MenuItem>
        </MenuGroup>
      )}
    </PageMenu>
  );
}

/**
 * The boost button, boosted, with its count, pressed, and its menu under it: boost (on) and quote; or, `waits`, not
 * boosted, each item with a quiet line that it waits for the author's approval.
 */
function BoostMenu({ lang, waits = false }: { lang: Lang; waits?: boolean }) {
  const l = labels[lang];
  if (waits)
    return (
      <div lang={lang}>
        <MenuPanel label={l.boost}>
          <MenuGroup>
            <MenuItem id="boost" icon="boost" about={l.boostWaits}>
              {l.boost}
            </MenuItem>
            <MenuItem id="quote" icon="quote" about={l.quoteWaits}>
              {l.quote}
            </MenuItem>
          </MenuGroup>
        </MenuPanel>
      </div>
    );
  return (
    <div lang={lang} style={{ display: "grid", gap: rem(menuOffset), justifyItems: "start" }}>
      <Preview state="pressed">
        <MenuButton icon="boost" label={l.boost} count={1_234} pressed align="start">
          <MenuItem id="boost" icon="boost" on>
            {l.boost}
          </MenuItem>
        </MenuButton>
      </Preview>
      <MenuPanel label={l.boost}>
        <MenuGroup>
          <MenuItem id="boost" icon="boost" on>
            {l.boost}
          </MenuItem>
          <MenuItem id="quote" icon="quote">
            {l.quote}
          </MenuItem>
        </MenuGroup>
      </MenuPanel>
    </div>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = {
  title: "Menu",
  tags: ["themes"],
  args: { lang: "en" },
  argTypes: { lang: { control: "select", options: ["en", "ja"], description: "The reader's language" } },
} satisfies Meta<{ lang: Lang }>;
export default meta;

type Story = StoryObj<Meta<{ lang: Lang }>>;

export const OnAnothersPost: Story = {
  render: ({ lang }) => <MoreMenu lang={lang} states={{ open: "hover", bookmark: "focus-visible" }} />,
};
export const OnOwnPost: Story = { render: ({ lang }) => <MoreMenu lang={lang} own bookmarked /> };
export const Boost: Story = { render: ({ lang }) => <BoostMenu lang={lang} /> };
/** Items with a quiet line under each: the boost and the quote of a post whose author approves them by hand. */
export const BoostWaitingForApproval: Story = { render: ({ lang }) => <BoostMenu lang={lang} waits /> };
/** The same in Japanese, whose line wraps between phrases. */
export const BoostWaitingForApprovalJapanese: Story = {
  args: { lang: "ja" },
  render: ({ lang }) => <BoostMenu lang={lang} waits />,
};
/** The more menu of a profile of another server's account: its original page and Share first, as on a post. */
export const OnProfile: Story = { render: ({ lang }) => <ProfileMenu lang={lang} /> };
/** An event's More for its organizer: Share, then what they manage. */
export const OnEventOrganizer: Story = { render: ({ lang }) => <EventMenu lang={lang} as="organizer" /> };
/** The same once the event was cancelled: Share alone. */
export const OnCancelledEventOrganizer: Story = { render: ({ lang }) => <EventMenu lang={lang} as="cancelled" /> };
/** An event's More for another reader: Share, then Report the event…. */
export const OnEvent: Story = { render: ({ lang }) => <EventMenu lang={lang} as="reader" /> };
