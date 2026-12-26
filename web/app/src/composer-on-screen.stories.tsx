// SPDX-License-Identifier: AGPL-3.0-only

// The composer kept on the screen (ADR-0110 §11, #4214): the whole app on the fake server of @my/e2e, for a reader who
// chose "Keep the post form on Home" on this device, at Home in each state of the composer, and on another timeline and
// another screen, where the app is as without the choice. From `tablet` the composer stands at the head of Home's
// column; narrower (the toolbar's viewport) every story shows the app as without it.
//
// The rules live with what keeps them: the composer's frame, how it is held and cut, and its edges in the design
// system's composer-on-screen.tsx; what each way of leaving it does in app-features' compose/on-screen.tsx; where it
// stands and what New post does there in shell/composer-on-screen.ts and shell/shell.tsx.
//
// A story stands the composer with what its state holds (the feature's specimen), and where its state is further down
// the timeline, has the caret or the drafts' menu open, or follows a post, it does as the reader would once the screen
// is there: scrolls the page, asks for the caret as New post does, presses the menu's button, presses Post. The fake
// keeps what is posted, so a posted story's post is in the timeline.

import { defaultComposeSettings } from "@my/app-data";
import {
  emptyComposeDraft,
  giveComposerCaret,
  StandingComposerSpecimen,
  type ComposeDraft,
  type StandingSpecimen,
} from "@my/app-features";
import { useLocale } from "@my/design-system";
import { images } from "@my/design-system/samples";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect } from "react";
import { StoryApp } from "./app.samples";
import { keepsComposerOnScreen } from "./composer-on-screen.samples";

/**
 * What the composer holds: nothing; a text; a text and an image; a text and four images; a poll; a content warning
 * over a text; a long text; a long text and four images; a text that the story posts.
 */
type Holds = "rest" | "writing" | "image" | "images" | "poll" | "warning" | "long" | "tallest" | "posted";

/**
 * A scene of a story: what the composer holds, whether the caret is in it, the screen the reader is on, whether they
 * scrolled further down it, whether the drafts' menu is open, and whether the post got no answer.
 */
type Scene = {
  holds: Holds;
  caret?: true;
  at: "/home" | "/local" | "/notifications";
  /** Further down: far down, or by so many px. */
  down?: true | number;
  menu?: true;
  failed?: true;
};

const words = {
  en: {
    writing: "Walked along the river this morning. The first frost turned every leaf on the path silver, and the",
    posted: "Walked along the river this morning. The first frost turned every leaf on the path silver.",
    pictured: "The view from the ridge before the fog came in.",
    long: "Notes from the first month of running a small server, for anyone who is thinking about it. The hardware was the easy part: an old laptop and a backup drive did the job, and the setup took one evening. What took longer was deciding what kind of place it should be. We wrote three rules, read them aloud at the first meetup, and changed two of them a week later. The timeline is slow and that is the point. People reply to each other instead of broadcasting, and nobody has",
    warned: "Spoilers for the season finale",
    warnedText:
      "I did not expect the lighthouse keeper to be the narrator all along. Rewatching the first episode now.",
    asked: "Which day works for the next meetup?",
    options: ["Saturday morning", "Saturday evening", "Sunday afternoon"],
    alts: [
      "Low hills under a dusk sky, a sun just above the ridge",
      "",
      "The mark of the server on a pale ground",
      "The same hills an hour later, the sun gone",
    ],
  },
  ja: {
    writing: "今朝は川沿いを歩いた。初霜で道の葉っぱがぜんぶ銀色になっていて、",
    posted: "今朝は川沿いを歩いた。初霜で道の葉っぱがぜんぶ銀色になっていた。",
    pictured: "霧が出る前の尾根からの眺め。",
    long: "小さなサーバーを一か月動かしてみての覚え書き。これから立てようと思っている人のために。機材はいちばん簡単だった。古いノートパソコンとバックアップ用のディスクで足りて、設定はひと晩で終わった。時間がかかったのは、どんな場所にしたいかを決めることのほう。ルールを三つ書いて、最初のオフ会で読み上げて、一週間後に二つ書き直した。タイムラインはゆっくり流れるけれど、それでいい。みんな発信するより返事をしていて、トレンドの画面がほしいと言った人はまだいない。もし立てるなら、なぜ立てるのかを書いておくこと。ルールは短く。それから、ひとりで抱えないこと。困ったら手伝ってくれる人は思ったよりいる。サーバーの名前は三回変えたけれど、最初の名前がいちばん好きだったので、結局それに戻した。次は絵文字を増やす予定。みんなが描いた絵をそのまま使えるようにしたい。週末に集まって描く会をやるので、",
    warned: "最終回のネタバレ",
    warnedText: "灯台守がずっと語り手だったとは思わなかった。いま第一話を見直している。",
    asked: "次のオフ会、どの日がいい？",
    options: ["土曜の午前", "土曜の夜", "日曜の午後"],
    alts: [
      "夕暮れの空の下の低い丘。尾根のすぐ上に太陽",
      "",
      "淡い地にサーバーのマーク",
      "一時間後の同じ丘。日は沈んだ",
    ],
  },
};
type Words = (typeof words)["en"];

const scenes = [images.dusk, images.snow, images.logo];
/** An image the composer holds, uploaded, with its description. */
const image = (n: number, description: string) => ({
  key: `sample-${String(n)}`,
  preview: scenes[n % scenes.length],
  state: "ready" as const,
  description,
  media: {
    id: `sample-${String(n)}`,
    type: "image" as const,
    state: "ready" as const,
    meta: { focus: { x: 0, y: 0 } },
  },
});
const pictures = (w: Words, count: number) => w.alts.slice(0, count).map((alt, n) => image(n, alt));

/** The draft the composer stands with. */
function held(base: ComposeDraft, w: Words, holds: Holds): ComposeDraft {
  switch (holds) {
    case "rest":
      return base;
    case "writing":
      return { ...base, text: w.writing };
    case "image":
      return { ...base, text: w.pictured, attachments: pictures(w, 1) };
    case "images":
      return { ...base, text: w.pictured, attachments: pictures(w, 4) };
    case "poll":
      return {
        ...base,
        text: w.asked,
        poll: { options: w.options, duration: 259200, multiple: false, hideTotals: true },
      };
    case "warning":
      return { ...base, cw: w.warned, text: w.warnedText };
    case "long":
      return { ...base, text: w.long };
    case "tallest":
      return { ...base, text: w.long, attachments: pictures(w, 4) };
    case "posted":
      return { ...base, text: w.posted };
  }
}

/** How often a scene looks whether the screen is there for its next step, and how many times before it gives up. */
const lookMs = 50;
const looks = 400;

/** The composer's controls, in their order: its tools, the drafts' menu the last of them, then Post. */
const controls = () => [...document.querySelectorAll<HTMLButtonElement>("[data-composer-on-screen] button")];

/** Presses `button` if it can be pressed; whether it did. */
function press(button: HTMLButtonElement | undefined): boolean {
  if (button === undefined || button.disabled) return false;
  button.click();
  return true;
}

/**
 * Does what the reader did before the scene, once Home shows its composer, with its text, and its posts, a step at
 * each look: scrolls the page down, asks for the caret as New post does, opens the drafts' menu, presses Post.
 */
function useStaged({ down, caret, menu, holds }: Scene) {
  const posts = holds === "posted";
  useEffect(() => {
    const steps: (() => boolean)[] = [];
    if (down !== undefined)
      steps.push(() => {
        window.scrollTo(0, down === true ? 2 * window.innerHeight : down);
        return true;
      });
    if (caret) steps.push(giveComposerCaret);
    if (menu) steps.push(() => press(controls().at(-2)));
    if (posts) steps.push(() => press(controls().at(-1)));
    if (steps.length === 0) return undefined;
    let left = looks;
    const timer = setInterval(() => {
      // Under `tablet` no composer stands: the scene is the app as without the choice.
      if (--left === 0) clearInterval(timer);
      if (!document.querySelector("[data-composer-on-screen] [contenteditable]")) return;
      if (!document.querySelector("[data-entry]")) return;
      if (steps[0]?.()) steps.shift();
      if (steps.length === 0) clearInterval(timer);
    }, lookMs);
    return () => {
      clearInterval(timer);
    };
  }, [down, caret, menu, posts]);
}

function Staged({ id, scene }: { id: string; scene: Scene }) {
  const { locale } = useLocale();
  const lang = locale.startsWith("ja") ? "ja" : "en";
  useStaged(scene);
  const specimen: StandingSpecimen = {
    initial: held(
      { ...emptyComposeDraft({ kind: "new" }, defaultComposeSettings, `standing-${id}`), language: lang },
      words[lang],
      scene.holds,
    ),
    // Unanswered, the server said nothing: the composer's own words.
    ...(scene.failed ? { phase: { kind: "failed" as const, reason: undefined } } : {}),
    // The notice of a post sent from further down stays for the shot.
    ...(scene.holds === "posted" && scene.down !== undefined ? { sent: true } : {}),
  };
  return (
    <StandingComposerSpecimen value={specimen}>
      <StoryApp at={scene.at} stream={undefined} />
    </StandingComposerSpecimen>
  );
}

const meta = {
  title: "Composer on screen",
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  beforeEach: keepsComposerOnScreen,
  render: (_: unknown, { id, globals, parameters }: StoryContext) => (
    <Staged key={`${id}-${String(globals["locale"])}`} id={id} scene={(parameters as { scene: Scene }).scene} />
  ),
} satisfies Meta;

export default meta;
type Story = StoryObj<typeof meta>;

/** Home, before the reader writes: the composer live at the head of the main column, its tools and Post there. */
export const AtRest: Story = { parameters: { scene: { holds: "rest", at: "/home" } } };
/** The reader writes: the text where the placeholder stood, the count, and Post. */
export const Writing: Story = { parameters: { scene: { holds: "writing", caret: true, at: "/home" } } };
/** A text with an image: its row of the thumbnail and the description, whose cross removes it. */
export const WithImage: Story = { parameters: { scene: { holds: "image", caret: true, at: "/home" } } };
/** Four images, as many as a post takes: at the head of the timeline the composer shows them all. */
export const FourImages: Story = { parameters: { scene: { holds: "images", caret: true, at: "/home" } } };
/** A poll: its card under the text. */
export const Poll: Story = { parameters: { scene: { holds: "poll", caret: true, at: "/home" } } };
/** A content warning: its band over the text. */
export const ContentWarning: Story = { parameters: { scene: { holds: "warning", caret: true, at: "/home" } } };
/** A long post, near the limit. */
export const LongPost: Story = { parameters: { scene: { holds: "long", caret: true, at: "/home" } } };
/** Just after posting: the composer at rest again, the post right under it, the focus on the screen's heading. */
export const Posted: Story = { parameters: { scene: { holds: "posted", at: "/home" } } };
/** Further down the home timeline, nothing written, the caret not in it: the composer whole, as at the top. */
export const FurtherDown: Story = { parameters: { scene: { holds: "rest", at: "/home", down: true } } };
/** Further down, a post with four images written and left there: the caret is not in the composer. */
export const FurtherDownWritten: Story = { parameters: { scene: { holds: "images", at: "/home", down: true } } };
/** Further down, writing that post: the caret is in the composer. */
export const FurtherDownWriting: Story = {
  parameters: { scene: { holds: "images", caret: true, at: "/home", down: true } },
};
/** Further down, the tallest post there is, the caret in it: a long text and four images, cut at half the viewport. */
export const FurtherDownTallest: Story = {
  parameters: { scene: { holds: "tallest", caret: true, at: "/home", down: true } },
};
/** A little down, a post half under the composer's lower edge: what holds the edge against the text under it. */
export const UnderTheEdge: Story = { parameters: { scene: { holds: "rest", at: "/home", down: 96 } } };
/** A little down with four images written: the composer's lower edge goes up with the timeline, the images cut. */
export const ScrollingTall: Story = { parameters: { scene: { holds: "images", at: "/home", down: 96 } } };
/** Further down, the drafts' menu open on that post: Discard the post empties the composer, with Undo in the dock. */
export const FurtherDownDiscarding: Story = {
  parameters: { scene: { holds: "images", at: "/home", down: true, menu: true } },
};
/** A post that got no answer: Post at rest again, the alert directly over the row, what is written still there. */
export const PostUnsent: Story = {
  parameters: { scene: { holds: "writing", caret: true, at: "/home", failed: true } },
};
/** Further down, just after posting: the composer empty in place, the timeline where it was, and the notice. */
export const FurtherDownPosted: Story = { parameters: { scene: { holds: "posted", at: "/home", down: true } } };
/** Another timeline (the local one): the composer is Home's alone, where every post of the reader's lands. */
export const AnotherTimeline: Story = { parameters: { scene: { holds: "rest", at: "/local" } } };
/** Another screen (the notifications): the composer is Home's alone, and New post, the accent's, opens the dialog. */
export const Elsewhere: Story = { parameters: { scene: { holds: "rest", at: "/notifications" } } };
