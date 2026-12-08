// SPDX-License-Identifier: AGPL-3.0-only

// The editor of the navigation's order, in a section of a settings screen, in a column of the main column's width, in
// the reader's language (the toolbar's locale; ja, else en): seven places in the bar, two more than a phone's tab bar
// holds, and the rest in the menu; two places in the bar; and its save state, failed, in the line about it. Each
// moves by its handle, by its arrows and by the keyboard. The places are those of ADR-0110 §11 a server offers.

import { Options } from "@my/devtools/options";
import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState, type ReactNode } from "react";
import { useLocale } from "react-aria-components";
import { NavOrder, navOrderDivider, type NavOrderPhone, type NavOrderPlace } from "./nav-order";
import { SaveState } from "./save-state";
import { SettingsSection } from "./settings";

const rem = (px: number) => `${px / rootPx}rem`;

const words = {
  en: {
    heading: "Navigation",
    label: "Order of the navigation",
    about: "Drag a place by its handle, or move it with its arrows. The navigation follows at once.",
    places: {
      home: "Home",
      notifications: "Notifications",
      local: "Local",
      federated: "Federated",
      search: "Search",
      directMessages: "Direct messages",
      profile: "Profile",
      bookmark: "Bookmarks",
      favourite: "Favourites",
      list: "Lists",
      events: "Events",
      room: "Voice rooms",
      announcements: "Announcements",
      funding: "Funding",
      settings: "Settings",
    },
  },
  ja: {
    heading: "ナビゲーション",
    label: "ナビゲーションの順番",
    about: "場所をハンドルでドラッグするか、矢印で移動します。ナビゲーションはすぐに変わります。",
    places: {
      home: "ホーム",
      notifications: "通知",
      local: "ローカル",
      federated: "連合",
      search: "検索",
      directMessages: "ダイレクトメッセージ",
      profile: "プロフィール",
      bookmark: "ブックマーク",
      favourite: "お気に入り",
      list: "リスト",
      events: "イベント",
      room: "ボイスルーム",
      announcements: "お知らせ",
      funding: "資金",
      settings: "設定",
    },
  },
} as const;

type PlaceId = keyof (typeof words)["en"]["places"];

const useWords = () => words[new Intl.Locale(useLocale().locale).language === "ja" ? "ja" : "en"];

function usePlaces(): NavOrderPlace[] {
  const w = useWords();
  return (Object.keys(w.places) as PlaceId[]).map((id) => ({ id, icon: id, label: w.places[id] }));
}

/** Seven places in the bar, two more than a phone's tab bar holds, and the rest in the menu. */
const many = [
  "home",
  "notifications",
  "local",
  "federated",
  "search",
  "directMessages",
  "profile",
  navOrderDivider,
  "bookmark",
  "favourite",
  "list",
  "events",
  "room",
  "announcements",
  "funding",
  "settings",
];

/** Two places in the bar: a phone's tab bar holds them and Menu. */
const few = [
  "home",
  "notifications",
  navOrderDivider,
  "local",
  "federated",
  "search",
  "directMessages",
  "profile",
  "bookmark",
  "favourite",
  "list",
  "events",
  "room",
  "announcements",
  "funding",
  "settings",
];

function Column({ children }: { children: ReactNode }) {
  return <div style={{ maxWidth: rem(600), padding: rem(16), display: "grid", gap: rem(16) }}>{children}</div>;
}

function Editor({ start, phone, save = null }: { start: string[]; phone?: NavOrderPhone; save?: ReactNode }) {
  const w = useWords();
  const places = usePlaces();
  const [order, setOrder] = useState(start);
  return (
    <SettingsSection heading={w.heading}>
      <NavOrder
        label={w.label}
        about={w.about}
        places={places}
        order={order}
        onChange={setOrder}
        save={save}
        phone={phone}
      />
    </SettingsSection>
  );
}

/** The ways the editor shows the places a phone's tab bar cannot hold. */
function Phone({ start }: { start: string[] }) {
  return (
    <Options
      id="nav-order-phone"
      variants={{
        caption: <Editor start={start} phone="caption" />,
        cut: <Editor start={start} phone="cut" />,
        preview: <Editor start={start} phone="preview" />,
      }}
    />
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Nav order", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Seven places in the bar, two of them in the menu on a phone, and eight in the menu. */
export const Order: Story = {
  render: () => (
    <Column>
      <Phone start={many} />
    </Column>
  ),
};
/** Two places in the bar, which a phone's tab bar holds with Menu. */
export const FewInTheBar: Story = {
  render: () => (
    <Column>
      <Editor start={few} />
    </Column>
  ),
};
/** The order could not be saved: the save state stands in the line about the editor. */
export const SaveFailed: Story = {
  render: () => (
    <Column>
      <Editor start={many} save={<SaveState state="failed" onRetry={() => undefined} />} />
    </Column>
  ),
};
