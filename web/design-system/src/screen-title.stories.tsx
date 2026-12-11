// SPDX-License-Identifier: AGPL-3.0-only

// The head of a screen of one thing a timeline is of, in the reader's language (the toolbar's locale): a hashtag the
// reader does not follow, one they follow, one whose name runs long (it breaks before its capitals), and a list of
// theirs, which has nothing to do yet (making and changing lists comes later); and the head of a screen of one account's
// things, its row under the way back (its held-back notifications). A post under the first shows where the
// column starts. The words are placeholders of the features'.
//
// Share, where the head has no menu yet (#4055): a hashtag's, not followed, followed and long, and the reader's own
// profile, under Edit profile, as the options `share-head`:
//
// - menu: More at the end, after the main button, holding Share, as a profile's and an event's head end in More and
//   Share sits in the menu of a post, a profile and an event.
// - icon: Share's own icon button before the main button, which stays at the end, as an event's calendar file sits
//   before its More.

import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { Options } from "@my/devtools/options";
import type { ReactNode } from "react";
import { useLocale } from "react-aria-components";
import { Avatar } from "./avatar";
import { BannerHead } from "./banner-head";
import { Button } from "./button";
import { Byline, Entry, Stamp } from "./entry";
import { IconButton } from "./icon-button";
import { AccountRow, BackButton, ScreenHead, ScreenStack, ScreenTitle } from "./list";
import { MenuButton, MenuGroup, MenuItem } from "./menu";
import { images } from "./samples";

const rem = (px: number) => `${px / rootPx}rem`;

type Lang = "en" | "ja";
const useLang = (): Lang => (new Intl.Locale(useLocale().locale).language === "ja" ? "ja" : "en");

const words = {
  en: {
    back: "Back",
    lists: "Lists",
    follow: "Follow",
    following: "Following",
    members: (n: number) => `${String(n)} members`,
    post: "Day 3 of the sourdough experiment. The crumb is finally open enough to call it bread. #baking",
    list: "Close friends",
    held: "Held-back notifications",
    dismiss: "Dismiss",
    accept: "Accept",
    share: "Share",
    more: "More",
    editProfile: "Edit profile",
  },
  ja: {
    back: "戻る",
    lists: "リスト",
    follow: "フォロー",
    following: "フォロー中",
    members: (n: number) => `${String(n)} 人`,
    post: "サワードウの実験 3 日目。やっとパンと呼べるくらい気泡が開いた。#baking",
    list: "親しい友だち",
    held: "保留中の通知",
    dismiss: "消す",
    accept: "受け入れる",
    share: "共有",
    more: "その他",
    editProfile: "プロフィールを編集",
  },
} as const;

/** A column of the timeline's width, with its side margin. */
const Column = ({ children }: { children: ReactNode }) => (
  <div style={{ maxWidth: rem(600), paddingInline: rem(16), display: "grid", gap: rem(48) }}>{children}</div>
);

function Titles() {
  const w = words[useLang()];
  const back = (text: string) => <BackButton onPress={() => undefined}>{text}</BackButton>;
  const follow = (on: boolean) => (
    <Button size="timeline" kind={on ? "secondary" : "primary"}>
      {on ? w.following : w.follow}
    </Button>
  );
  return (
    <Column>
      <ScreenStack>
        <ScreenTitle back={back(w.back)} actions={follow(false)}>
          #baking
        </ScreenTitle>
        <Entry labelledBy="screen-title-post">
          <Byline
            avatar={<Avatar name="Sam" src={images.dusk} size="post" decorative />}
            name="Sam"
            nameId="screen-title-post"
            handle="@sam@my.example"
            end={<Stamp glyph={{ icon: "public", label: "Public" }} date={new Date(Date.now() - 3_600_000)} />}
          />
          <p className="m-0">{w.post}</p>
        </Entry>
      </ScreenStack>
      <ScreenTitle back={back(w.back)} actions={follow(true)}>
        #coffee
      </ScreenTitle>
      <ScreenTitle back={back(w.back)} actions={follow(false)}>
        #TheLongestHashtagSomebodyEverWroteAboutSlowMorningsByTheSea2026
      </ScreenTitle>
      <ScreenTitle back={back(w.lists)} glyph="list" count={w.members(12)}>
        {w.list}
      </ScreenTitle>
      <ScreenHead back={back(w.held)}>
        <AccountRow
          heading
          avatar={<Avatar name="Kiri" src={images.dusk} size="post" decorative />}
          name="Kiri 霧"
          handle="@kiri@far.example"
          href="/@kiri@far.example"
          end={
            <>
              <Button size="timeline">{w.dismiss}</Button>
              <Button size="timeline" kind="primary">
                {w.accept}
              </Button>
            </>
          }
        />
      </ScreenHead>
    </Column>
  );
}

/**
 * Heads that had no menu, with Share: `menu`, More at the end holding it; `icon`, its own icon button before the main
 * button. A hashtag's, not followed, followed and long; the reader's own profile.
 */
function WithShare({ way }: { way: "menu" | "icon" }) {
  const w = words[useLang()];
  const { direction } = useLocale();
  const back = <BackButton onPress={() => undefined}>{w.back}</BackButton>;
  const actions = (main: ReactNode) =>
    way === "menu" ? (
      <>
        {main}
        <MenuButton icon="more" label={w.more} tip>
          <MenuGroup>
            <MenuItem id="share" icon="share">
              {w.share}
            </MenuItem>
          </MenuGroup>
        </MenuButton>
      </>
    ) : (
      <>
        <IconButton icon="share" label={w.share} tip />
        {main}
      </>
    );
  const follow = (on: boolean) => (
    <Button size="timeline" kind={on ? "secondary" : "primary"}>
      {on ? w.following : w.follow}
    </Button>
  );
  return (
    <Column>
      <ScreenTitle back={back} actions={actions(follow(false))}>
        #baking
      </ScreenTitle>
      <ScreenTitle back={back} actions={actions(follow(true))}>
        #coffee
      </ScreenTitle>
      <ScreenTitle back={back} actions={actions(follow(true))}>
        #TheLongestHashtagSomebodyEverWroteAboutSlowMorningsByTheSea2026
      </ScreenTitle>
      <BannerHead
        banner={images.dusk}
        lead={<Avatar name="Yuki" src={images.dusk} size="preview" decorative />}
        end={actions(<Button size="timeline">{w.editProfile}</Button>)}
        labelledBy={`share-head-${way}`}
        dir={direction}
      >
        <h2 id={`share-head-${way}`} className="m-0">
          Yuki 雪
        </h2>
      </BannerHead>
    </Column>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Screen title", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

export const Heads: Story = { render: () => <Titles /> };
/** Share in a head with no menu yet, a hashtag's and the reader's own profile's: the options `share-head`. */
export const ShareHeads: Story = {
  render: () => (
    <Options id="share-head" variants={{ menu: <WithShare way="menu" />, icon: <WithShare way="icon" /> }} />
  ),
};
