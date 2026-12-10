// SPDX-License-Identifier: AGPL-3.0-only

// The scenes of a tour of the product for someone who might run a server (shell/tour-scenes.tsx), which the
// documentation site's landing page draws: each beside a heading and lines as that page has them, the scene on the
// side it stands on there; the product at a glance in the hero; the tiles of everything else a member can do; and
// all of them in Japanese. The words beside a scene are the documentation site's, written out here to fill their
// place: the scenes' own words come from the catalogs.

import {
  LandingActions,
  LandingFrame,
  LandingHero,
  LandingIntro,
  LandingSection,
  LinkButton,
  useLocale,
} from "@my/design-system";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import {
  BooksScene,
  ExtendScene,
  ModerationScene,
  ProductGlimpse,
  ScaleScene,
  SupportersScene,
  TourTiles,
} from "./scenes";

type Words = { readonly heading: string; readonly lines: readonly string[] };

/** The words beside each scene, in English and in Japanese. */
const words = {
  moderation: {
    en: {
      heading: "Moderation",
      lines: [
        "Reports come into a queue the moderators share, and a person can appeal an action taken on their account.",
        "Domain blocks and an audit log are built in.",
      ],
    },
    ja: {
      heading: "モデレーション",
      lines: [
        "通報はモデレーターが共有するキューに届き、処分を受けた人は異議を申し立てられます。",
        "ドメインブロックと監査ログも備えています。",
      ],
    },
  },
  supporters: {
    en: {
      heading: "Supporters",
      lines: [
        "Supporters choose a plan, monthly or yearly, or send a tip.",
        "A plan can grant badges and the right to add custom emoji. Supporters choose whether they are listed.",
      ],
    },
    ja: {
      heading: "サポーター",
      lines: [
        "サポーターは月払いか年払いのプランを選ぶか、チップを贈れます。",
        "プランにはバッジやカスタム絵文字を追加する権利を付けられます。一覧に載るかどうかは本人が選びます。",
      ],
    },
  },
  books: {
    en: {
      heading: "Open books",
      lines: [
        "Record what the server costs, by hand or imported from your providers' bills.",
        "Publish the costs, the income from supporters and this month's funding, as much as you choose.",
      ],
    },
    ja: {
      heading: "会計を公開",
      lines: [
        "サーバーにかかる費用を、手入力か請求の取り込みで記録します。",
        "費用、サポーターからの収入、今月の運営資金を、選んだ範囲で公開できます。",
      ],
    },
  },
  scale: {
    en: {
      heading: "Start small, scale out",
      lines: [
        "One binary holds the server, the job worker and the web app. It starts on SQLite, with media on disk.",
        "As the community grows, settings move it to PostgreSQL, media in a bucket, and separate web and worker processes.",
      ],
    },
    ja: {
      heading: "小さく始めて、大きく育てる",
      lines: [
        "サーバー、ジョブワーカー、Web アプリが 1 つのバイナリに入っています。最初は SQLite とディスク上のメディアで動きます。",
        "コミュニティが育ったら、設定で PostgreSQL、バケットのメディア、別々の Web とワーカーに移せます。",
      ],
    },
  },
  extend: {
    en: {
      heading: "Extend it",
      lines: [
        "Plugins take over narrow jobs such as translation, search and media conversion.",
        "Apps and bots use OAuth and the client libraries for Go and TypeScript.",
      ],
    },
    ja: {
      heading: "拡張する",
      lines: [
        "翻訳、検索、メディア変換などの仕事はプラグインに任せられます。",
        "アプリやボットは OAuth と、Go と TypeScript のクライアントライブラリを使います。",
      ],
    },
  },
  hero: {
    en: {
      heading: "A microblog for the fediverse.",
      lines: ["Start with one binary and SQLite on one machine, and grow with your community."],
    },
    ja: {
      heading: "フェディバースのためのマイクロブログ。",
      lines: ["1 台のマシンと 1 つのバイナリ、SQLite から始めて、コミュニティとともに育てられます。"],
    },
  },
  tiles: {
    en: { heading: "And everything else a microblog needs", lines: [] },
    ja: { heading: "マイクロブログに必要なものはほかにも", lines: [] },
  },
} as const satisfies Record<string, { readonly en: Words; readonly ja: Words }>;

/** The words of `of` in the story's language. */
function useWords(of: keyof typeof words): Words {
  return words[of][useLocale().locale.startsWith("ja") ? "ja" : "en"];
}

/** The page the scenes stand on: its column, with nothing in its bar. */
function Page({ children }: { children: ReactNode }) {
  return (
    <LandingFrame mark={null} actions={null} footer={null}>
      {children}
    </LandingFrame>
  );
}

/** A section of the tour: the words of `of` beside its scene, on the side it stands on in the tour (`flip`). */
function Section({ of, flip = false, children }: { of: keyof typeof words; flip?: boolean; children: ReactNode }) {
  const { heading, lines } = useWords(of);
  return (
    <LandingSection heading={heading} lines={lines} flip={flip}>
      {children}
    </LandingSection>
  );
}

/** The tour's hero: its words and its way on, beside the product at a glance. */
function Hero() {
  const { heading, lines } = useWords("hero");
  return (
    <LandingHero
      intro={
        <LandingIntro name={heading} summary={lines[0]}>
          <LandingActions>
            <LinkButton href="#" kind="primary">
              mycroblog
            </LinkButton>
          </LandingActions>
        </LandingIntro>
      }
      glimpse={<ProductGlimpse />}
    />
  );
}

/** The tiles under their heading. */
function HeadedTiles() {
  return <TourTiles heading={useWords("tiles").heading} />;
}

const moderation = (
  <Section of="moderation" flip>
    <ModerationScene />
  </Section>
);
const supporters = (
  <Section of="supporters">
    <SupportersScene />
  </Section>
);
const books = (
  <Section of="books" flip>
    <BooksScene />
  </Section>
);
const scale = (
  <Section of="scale">
    <ScaleScene />
  </Section>
);
const extend = (
  <Section of="extend" flip>
    <ExtendScene />
  </Section>
);

const meta = {
  title: "Landing/Tour scenes",
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The queue of reports, a reported account with Resolve's menu open, and the audit log's entry. */
export const Moderation: Story = { render: () => <Page>{moderation}</Page> };
/** Two plans, and the supporters listed under them. */
export const Supporters: Story = { render: () => <Page>{supporters}</Page> };
/** This month's funding meter, and the totals of the latest months. */
export const Books: Story = { render: () => <Page>{books}</Page> };
/** The settings and commands of one machine, and the settings that change as the server grows. */
export const Scale: Story = { render: () => <Page>{scale}</Page> };
/** The source of the echo bot, a post that mentions it and its reply. */
export const Extend: Story = { render: () => <Page>{extend}</Page> };
/** The product at a glance, in the hero: a post and its reply, a voice chat room and an event. */
export const Glimpse: Story = {
  render: () => (
    <Page>
      <Hero />
    </Page>
  ),
};
/** The tiles of everything else a member can do, all six. */
export const Tiles: Story = {
  render: () => (
    <Page>
      <HeadedTiles />
    </Page>
  ),
};
/** All of them in Japanese, in the tour's order. */
export const Japanese: Story = {
  globals: { locale: "ja" },
  render: () => (
    <Page>
      <Hero />
      {moderation}
      {supporters}
      {books}
      {scale}
      {extend}
      <HeadedTiles />
    </Page>
  ),
};
