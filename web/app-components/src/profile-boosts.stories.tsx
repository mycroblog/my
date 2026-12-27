// SPDX-License-Identifier: AGPL-3.0-only

// Hiding the boosts of an account the reader follows, on its profile, in the reader's language (the toolbar's locale;
// ja, else en). The more menu holds it, under the account's handle between Add to list and Mute: Hide boosts, and once
// they are hidden Show boosts, its glyph on. While they are hidden the head says so in a caption line, where a mute's
// stands, with Show boosts at its end; while they are shown the head says nothing. While the account is muted the
// mute's line stands alone, as its posts are out of the timelines altogether. Pressing either changes the state. The
// menu has no such item for an account the reader does not follow. The words are copies of the
// feature's (appfeatures:profile.*), kept to them by hand.

import { Avatar, Button, CaptionLine, MenuButton, MenuGroup, MenuItem, TextButton, useLocale } from "@my/design-system";
import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { ProfileHead } from "./profile";

const rem = (px: number) => `${px / rootPx}rem`;

const words = {
  en: {
    more: "More",
    share: "Share",
    follow: "Follow",
    following: "Following",
    addToList: "Add to list",
    followedOnly: "You can add only accounts you follow",
    hide: "Hide boosts",
    show: "Show boosts",
    hidden: "You hid this account's boosts from your home timeline and lists. Its own posts still show.",
    mute: "Mute",
    unmute: "Unmute",
    muted: "You muted this account. Its posts stay out of your timelines.",
    block: "Block…",
    report: "Report…",
    bio: "Bread, bicycles and the odd photo of a cat.",
  },
  ja: {
    more: "その他",
    share: "共有",
    follow: "フォロー",
    following: "フォロー中",
    addToList: "リストに追加",
    followedOnly: "フォロー中のアカウントのみ",
    hide: "ブーストを隠す",
    show: "ブーストを表示",
    hidden: "このアカウントのブーストを、ホームとリストから隠しています。アカウント自身の投稿は表示されます。",
    mute: "ミュート",
    unmute: "ミュートを解除",
    muted: "このアカウントをミュートしています。タイムラインには投稿が表示されません。",
    block: "ブロック…",
    report: "通報…",
    bio: "パンと自転車、ときどき猫の写真。",
  },
} as const;

/** The head of sam's profile and its more menu, open at first with `menu`. */
function Head({
  followed = true,
  hidden: first = false,
  muted = false,
  menu = false,
}: {
  followed?: boolean;
  hidden?: boolean;
  muted?: boolean;
  menu?: boolean;
}) {
  const w = words[new Intl.Locale(useLocale().locale).language === "ja" ? "ja" : "en"];
  const [hidden, setHidden] = useState(first);
  const [open, setOpen] = useState(menu);
  const toggle = () => {
    setHidden(!hidden);
  };
  return (
    <div style={{ maxWidth: rem(600), padding: rem(16) }}>
      <ProfileHead
        nameId="sam"
        avatar={<Avatar name="Sam Rivera" size="preview" decorative />}
        name="Sam Rivera"
        handle="@sam"
        actions={
          <>
            <Button size="timeline" kind={followed ? "secondary" : "primary"}>
              {followed ? w.following : w.follow}
            </Button>
            <MenuButton icon="more" label={w.more} open={open} onOpenChange={setOpen}>
              <MenuGroup>
                <MenuItem id="share" icon="share">
                  {w.share}
                </MenuItem>
              </MenuGroup>
              <MenuGroup title="@sam">
                <MenuItem
                  id="add-to-list"
                  icon="list"
                  opens=""
                  disabled={!followed}
                  about={followed ? undefined : w.followedOnly}
                >
                  {w.addToList}
                </MenuItem>
                {followed && (
                  <MenuItem id="boosts" icon="hidden" on={hidden} onAction={toggle}>
                    {hidden ? w.show : w.hide}
                  </MenuItem>
                )}
                <MenuItem id="mute" icon="mute" on={muted} opens={muted ? undefined : ""}>
                  {muted ? w.unmute : w.mute}
                </MenuItem>
                <MenuItem id="block" icon="block">
                  {w.block}
                </MenuItem>
                <MenuItem id="report" icon="report">
                  {w.report}
                </MenuItem>
              </MenuGroup>
            </MenuButton>
          </>
        }
      >
        {muted && (
          <CaptionLine icon="mute" action={<TextButton>{w.unmute}</TextButton>}>
            {w.muted}
          </CaptionLine>
        )}
        {followed && hidden && !muted && (
          <CaptionLine icon="hidden" action={<TextButton onPress={toggle}>{w.show}</TextButton>}>
            {w.hidden}
          </CaptionLine>
        )}
        <p>{w.bio}</p>
      </ProfileHead>
    </div>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Profile boosts", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Boosts shown, as after every follow: the head says nothing of them. */
export const Shown: Story = { render: () => <Head /> };
/** Boosts shown, the menu open: Hide boosts. */
export const ShownMenu: Story = { render: () => <Head menu /> };
/** Boosts hidden: the line says so, and shows them again. */
export const Hidden: Story = { render: () => <Head hidden /> };
/** Boosts hidden, the menu open: Show boosts, its glyph on. */
export const HiddenMenu: Story = { render: () => <Head hidden menu /> };
/** Boosts hidden and the account muted: the mute's line alone. */
export const HiddenAndMuted: Story = { render: () => <Head hidden muted /> };
/** An account the reader does not follow: the menu has no such item. */
export const NotFollowedMenu: Story = { render: () => <Head followed={false} menu /> };
