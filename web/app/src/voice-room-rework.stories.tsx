// SPDX-License-Identifier: AGPL-3.0-only

// The voice chat room while the reader is in it (ADR-0100 §5, #4288), as it is to be built: the arrangement the decider
// picked (`band` of voice-room-rework), in color, at every state. The frame, the tiles, the controls and the surfaces
// are the design system's; the people, the words and the sound are samples, and a press does here what it would do in
// a room, on the samples alone.
//
// - The foot holds, from the top: what the call goes through and what became of a hand or an answer; the band of who
//   waits, for a host and the co-hosts while a hand is up; the controls. It grows upward, so nothing under a finger
//   moves when a line or the band comes or goes, and it rests at the viewport's bottom in a small room too.
// - The band: how many wait, the first in the order of raising with Decline and Let speak, and the others on a press.
//   A row keeps its place and its height whatever becomes of its hand.
// - Sound settings, one control, opens the devices together, the microphone with a level that shows it hears the
//   reader, its adjustments, the sound of a raised hand for a host and the co-hosts, and Stop speaking in words. The
//   microphone's part shows only to who speaks, may speak or asked to.
// - Nothing here moves on its way: a part comes, changes and goes at once (the motion role's decisions, `voice`), and
//   what a finger is about to press takes none for a moment once another control stands there (`useGuard`). `Live` and
//   `LiveListener` run it: hands rise and go down by themselves, and the microphone's level follows a voice.
// - The call's bar of another screen says how many wait, or that a listener may now speak, in place of the host.

import {
  Avatar,
  BackButton,
  Box,
  Button,
  Byline,
  CallBar,
  ChoiceList,
  Entry,
  FormAlert,
  FormPopup,
  Frame,
  FrameAside,
  FrameDock,
  FrameFoot,
  FrameHeading,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  GroupHeading,
  Icon,
  IconButton,
  MenuGroup,
  MenuItem,
  MenuSheet,
  MenuSurface,
  NavItem,
  NavList,
  ParticipantGrid,
  ParticipantTile,
  RoomControl,
  RoomControls,
  RoomTitle,
  raisedSurface,
  Row,
  ScreenHead,
  ScreenStack,
  SectionLine,
  SectionList,
  Select,
  Stack,
  Stamp,
  TextButton,
  useLocale,
  useMotionReduced,
} from "@my/design-system";
import { images } from "@my/design-system/samples";
import { voice } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type FocusEvent,
  type ReactNode,
  type RefObject,
} from "react";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";
import { useNarrowViewport } from "./shell/viewport";

/** A scene: who the reader is in the room, who waits, where they are, what is open, and what the call goes through. */
type Scene = {
  as: "host" | "cohost" | "speaker" | "listener";
  /** How many raised a hand before the scene. */
  hands: 0 | 1 | 4 | 12;
  at: "room" | "elsewhere";
  /** What is open as the scene starts: the settings of the sound, the list of who waits, or a speaker's menu. */
  open: "nothing" | "sound" | "hands" | "person";
  /** What the call goes through; `lost`: the chosen microphone went away. */
  call: "well" | "muted" | "held" | "refused" | "reconnecting" | "lost";
  /** What became of the hand of a listener: not raised, raised, let speak, or declined. */
  own: "down" | "raised" | "granted" | "declined";
  /** What became of the hands in the band: an answer on its way or failed, a hand lowered, or some answered. */
  answer: "none" | "going" | "failed" | "lowered" | "settled";
  /** Whether the browser lets the page choose the speaker. */
  outputs: boolean;
  /** A room of four in place of thirty. */
  small: boolean;
  /** The first who waits has a name of thirty characters. */
  long: boolean;
  /** The notices over the room: more people than its maximum, and someone the reader blocks in it. */
  notices: boolean;
  /** Hands rise and go down by themselves, and the microphone hears a voice. */
  live: boolean;
};

// Placeholders of the copy role's words, the catalog's where it has them.
const words = {
  en: {
    navigation: "Main",
    around: "Server activity",
    places: { home: "Home", local: "Local", notifications: "Notifications", search: "Search", room: "Voice chat" },
    back: "Voice chat rooms",
    room: "Morning coffee chat",
    about: "What we are brewing this week. Come and go as you like.",
    manage: "Manage the room",
    more: "More",
    invitations: "Invitations",
    end: "End the room…",
    speakers: "Speakers",
    listeners: "Listeners",
    host: "Host",
    cohost: "Co-host",
    you: "You",
    speaking: "Speaking",
    micOff: "Microphone off",
    hand: "Hand raised",
    controls: "Room controls",
    mute: "Mute",
    unmute: "Unmute",
    speak: "Speak",
    raise: "Raise hand",
    lower: "Lower hand",
    react: "React",
    leave: "Leave",
    sound: "Sound settings",
    soundShort: "Sound",
    output: "Speaker",
    input: "Microphone",
    adjust: "Microphone adjustments",
    noise: "Reduce background noise",
    noiseAbout: "Turn this off if your voice sounds muffled.",
    gain: "Adjust volume automatically",
    echo: "Reduce echo",
    echoAbout: "If you turn this off, use headphones. Otherwise others may hear their own voices.",
    hears: "Your voice is coming through",
    offNow: "Your microphone is off",
    handSound: "Play a sound when someone raises a hand",
    listen: "Stop speaking and listen",
    devices: ["System default", "Built-in microphone", "USB microphone"],
    outputs: ["System default", "Built-in speakers", "Headphones"],
    waiting: "Raised hands",
    hands: "Hands",
    grant: "Let speak",
    decline: "Decline",
    others: (n: number) => `${String(n)} more`,
    fold: "Show less",
    canSpeak: "Can speak now",
    wasDeclined: "Declined",
    wentDown: "Lowered their hand",
    failed: (name: string, granted: boolean) =>
      granted ? `${name} could not be let speak. Try again.` : `The hand of ${name} could not be declined. Try again.`,
    close: "Close",
    noOutputs: "This browser cannot choose a speaker. Change it in the settings of your device.",
    lost: "The microphone you chose is gone. The system default is in use.",
    waits: (n: number) => (n === 1 ? "1 hand raised" : `${String(n)} hands raised`),
    youMay: "You can speak now. Press Speak to turn your microphone on.",
    youMayShort: "You can speak now",
    youMayNot: "A host declined your raised hand.",
    muted: "Mika turned your microphone off. You can turn it on again.",
    held: "The browser is holding the room's sound back.",
    hear: "Hear the room",
    refused: "The browser was not allowed to use your microphone. Allow it in the site's settings, then try again.",
    reconnecting: "The connection was lost. Reconnecting…",
    over: "More people are in the room than its maximum, 25. No one was removed, but no one new can join until fewer are in it.",
    known: "Someone you block is in this room.",
    hosted: "Hosted by Mika",
    hostedByYou: "You host this room",
    count: (n: number) => `${String(n)} in the room`,
    remove: "Remove from the room…",
    listener: "Make a listener",
    muteThem: "Turn their microphone off",
    makeCohost: "Make a co-host",
    actions: (name: string) => `Actions for ${name}`,
    public: "Public",
    posts: [
      "The sunset over the bay tonight was something else.",
      "Day 3 of the sourdough experiment. The crumb is finally open enough to call it bread.",
      "Next week's gathering is settled: the second floor of the coffee shop by the station.",
      "Developed the first roll from the coast. The grain came out just right.",
      "Quotes, polls and the new composer are out. Tell me what breaks.",
      "Bring your own tea.",
    ],
    events: "Upcoming events",
    planned: ["Trail talk", "Coffee chat"],
    days: ["Sat, Jan 2, 19:00", "Sun, Jan 3, 10:00"],
  },
  ja: {
    navigation: "メイン",
    around: "サーバーの動き",
    places: { home: "ホーム", local: "ローカル", notifications: "通知", search: "検索", room: "通話" },
    back: "通話のルーム",
    room: "朝のコーヒー雑談",
    about: "今週淹れている豆の話。出入り自由です。",
    manage: "ルームの管理",
    more: "その他",
    invitations: "招待",
    end: "ルームを終了…",
    speakers: "話者",
    listeners: "聞き手",
    host: "ホスト",
    cohost: "共同ホスト",
    you: "あなた",
    speaking: "発話中",
    micOff: "マイクオフ",
    hand: "挙手中",
    controls: "ルームの操作",
    mute: "ミュート",
    unmute: "ミュートを解除",
    speak: "話す",
    raise: "挙手",
    lower: "挙手を取り下げる",
    react: "リアクション",
    leave: "退出",
    sound: "音の設定",
    soundShort: "音の設定",
    output: "スピーカー",
    input: "マイク",
    adjust: "マイクの調整",
    noise: "周りの雑音を抑える",
    noiseAbout: "声がこもって聞こえるときは、オフにしてください。",
    gain: "音量を自動で調整する",
    echo: "エコーを抑える",
    echoAbout:
      "オフにするときは、イヤホンを使ってください。スピーカーだと、ほかの人に自分の声が返って聞こえることがあります。",
    hears: "声が届いています",
    offNow: "マイクはオフです",
    handSound: "挙手があったら音で知らせる",
    listen: "話すのをやめて聞き手に戻る",
    devices: ["システムの既定", "内蔵マイク", "USB マイク"],
    outputs: ["システムの既定", "内蔵スピーカー", "イヤホン"],
    waiting: "挙手している人",
    hands: "挙手",
    grant: "話してもらう",
    decline: "断る",
    others: (n: number) => `ほか ${String(n)} 人`,
    fold: "たたむ",
    canSpeak: "話せるようになりました",
    wasDeclined: "断りました",
    wentDown: "挙手を取り下げました",
    failed: (name: string, granted: boolean) =>
      `${name} さん${granted ? "に話してもらう" : "の挙手を断る"}操作を完了できませんでした。もう一度試してください。`,
    close: "閉じる",
    noOutputs: "このブラウザーではスピーカーを選べません。端末の設定で変えてください。",
    lost: "選んだマイクが見つからなくなったため、システムの既定のマイクを使っています。",
    waits: (n: number) => `${String(n)} 人が挙手しています`,
    youMay: "話せるようになりました。「話す」を押すとマイクがオンになります。",
    youMayShort: "話せるようになりました",
    youMayNot: "ホストが挙手を断りました。",
    muted: "Mika さんがあなたのマイクをオフにしました。もう一度オンにできます。",
    held: "ブラウザーがルームの音声を止めています。",
    hear: "音声を聞く",
    refused: "ブラウザーがマイクを使えません。サイトの設定で許可してから、もう一度試してください。",
    reconnecting: "接続が切れました。再接続しています…",
    over: "ルームの人数が上限の 25 人を超えています。退出させられた人はいませんが、25 人より少なくなるまで新しい人は参加できません。",
    known: "このルームには、あなたがブロックしている人がいます。",
    hosted: "ホスト: Mika",
    hostedByYou: "あなたがホストです",
    count: (n: number) => `${String(n)} 人が参加中`,
    remove: "ルームから退出させる…",
    listener: "聞き手にする",
    muteThem: "マイクをオフにする",
    makeCohost: "共同ホストにする",
    actions: (name: string) => `${name} への操作`,
    public: "公開",
    posts: [
      "今夜の湾の夕焼けはすごかった。",
      "サワードウの実験 3 日目。やっとパンと呼べるくらい気泡が開いた。",
      "来週の集まりは、駅前の喫茶店の二階に決まりました。",
      "海辺で撮ったフィルムの一本目を現像した。粒子の出方がちょうどいい。",
      "引用と投票と新しい投稿欄を出しました。壊れたところがあれば教えてください。",
      "お茶は各自で。",
    ],
    events: "これからのイベント",
    planned: ["山道のおしゃべり会", "コーヒーチャット"],
    days: ["1月2日(土) 19:00", "1月3日(日) 10:00"],
  },
};
type Words = (typeof words)["en"];

// --- The people --------------------------------------------------------------------------------------------------

type Person = {
  id: string;
  name: string;
  src?: string | undefined;
  role: "speaker" | "listener";
  hosting?: boolean;
  cohosting?: boolean;
  self?: boolean;
  talking?: boolean;
  micOff?: boolean;
};

const guests = [
  "Sora そら",
  "Layla",
  "Marco Bianchi",
  "小林 千夏",
  "Tomás",
  "ねこやなぎ",
  "Aiko",
  "Jean-Baptiste Lefèvre",
  "たろう",
  "Noor",
  "水無月",
  "Ivy",
  "Kenji",
  "ゆず",
  "Priya Raman",
  "Olek",
  "あおい",
  "Fern",
  "Bo",
  "はるか",
  "Dmitri",
  "Suzu",
  "Mei",
  "かえで",
];

const pictures = [images.dusk, undefined, images.snow, undefined, undefined, images.logo];

/** The listeners who raise a hand, by their place among the guests, in the order the page saw them rise. */
const raisedBy = [9, 0, 17, 7, 2, 12, 5, 20, 14, 3, 22, 10];

/** A name of thirty characters. */
const longName = "Maximilian von Habsburg-Lorena";

/** Thirty people (or four): a host, two co-hosts and two speakers on the stage, the reader among them, and the listeners. */
function peopleOf({ as, long, small }: Scene): Person[] {
  const reader: Person = { id: "reader", name: "Yuki 雪", src: images.snow, role: "speaker", self: true };
  const mika: Person = { id: "mika", name: "Mika", src: images.dusk, role: "speaker", hosting: true, talking: true };
  const stage: Person[] = [
    { ...mika, hosting: as !== "host", ...(as === "host" ? { cohosting: true } : {}) },
    { id: "ren", name: "Ren 蓮", src: images.logo, role: "speaker", cohosting: true, micOff: true },
    { id: "hana", name: "Hana 花", src: images.snow, role: "speaker" },
    { id: "sam", name: "Sam Rivera", role: "speaker", micOff: true },
  ];
  const listeners: Person[] = guests.map((name, i) => ({
    id: `guest-${String(i)}`,
    name: long && i === raisedBy[0] ? longName : name,
    src: pictures[i % pictures.length],
    role: "listener",
  }));
  if (as === "listener") listeners.splice(11, 0, { ...reader, role: "listener" });
  else if (as === "host") stage.unshift({ ...reader, hosting: true });
  else stage.push({ ...reader, cohosting: as === "cohost" });
  if (small) return [...stage.slice(0, 2), ...listeners.slice(0, 2)];
  // One more listener, so that the room is of thirty.
  return [...stage, ...listeners, { id: "guest-last", name: "Wren", role: "listener" }];
}

// --- The room as the scene goes on -------------------------------------------------------------------------------

/** What became of a raised hand: it waits, an answer is on its way, or it is settled, in a word that holds its place. */
type Hand = {
  p: Person;
  is: "waiting" | "granting" | "declining" | "granted" | "declined" | "lowered";
  /** Which time they raised it: one raised again is another row, at the end. */
  raise: number;
};

const keyOf = (h: Hand) => `${h.p.id}-${String(h.raise)}`;

const isUp = (h: Hand) => h.is === "waiting" || h.is === "granting" || h.is === "declining";

/** How long an answer takes here, in ms. */
const answerTakes = 700;

/**
 * What the others do in a live room, by the ms since it opened and their place among the guests: two raise a hand
 * within 100 ms, the first lowers it, one raises and lowers it within 100 ms, and two more raise theirs. After each of
 * the reader's first two answers another raises theirs, 100 ms after the answer went through.
 */
const course: readonly (readonly [ms: number, guest: number, up: boolean])[] = [
  [800, 9, true],
  [900, 0, true],
  [3500, 9, false],
  [9000, 17, true],
  [9100, 17, false],
  [10000, 7, true],
  [10600, 2, true],
];
const afterAnswers = [12, 5];

type Room = {
  w: Words;
  scene: Scene;
  phone: boolean;
  people: Person[];
  /** The hands in the order they rose; what settled stays in its place until `clear`. */
  hands: Hand[];
  runs: boolean;
  speaks: boolean;
  own: Scene["own"];
  muted: boolean;
  /** Whose answer did not go through, and which. */
  failed: { name: string; granted: boolean } | null;
  answer: (p: Person, granted: boolean) => void;
  /** Takes the settled hands away. */
  clear: () => void;
  toggleMute: () => void;
  toggleHand: () => void;
  speak: () => void;
  listen: () => void;
};

function handsOf(scene: Scene, people: readonly Person[]): Hand[] {
  const up = (scene.live ? [] : raisedBy.slice(0, scene.hands)).flatMap((i) =>
    people.filter((p) => p.id === `guest-${String(i)}`),
  );
  return up.map((p, i) => {
    const raise = 0;
    if (scene.answer === "going" && i === 0) return { p, raise, is: "granting" };
    if (scene.answer === "lowered" && i === (scene.open === "hands" ? 1 : 0)) return { p, raise, is: "lowered" };
    if (scene.answer === "settled" && i === 0) return { p, raise, is: "granted" };
    if (scene.answer === "settled" && i === 2) return { p, raise, is: "declined" };
    return { p, raise, is: "waiting" };
  });
}

function useRoom(scene: Scene): Room {
  const { locale } = useLocale();
  const w = words[locale.startsWith("ja") ? "ja" : "en"];
  const phone = useNarrowViewport();
  const [people] = useState(() => peopleOf(scene));
  const [hands, setHands] = useState(() => handsOf(scene, people));
  const [failed, setFailed] = useState<Room["failed"]>(() =>
    scene.answer === "failed" ? { name: hands[0]?.p.name ?? "", granted: true } : null,
  );
  const [role, setRole] = useState<"speaker" | "listener">(scene.as === "listener" ? "listener" : "speaker");
  const [own, setOwn] = useState(scene.own);
  const [muted, setMuted] = useState(scene.call === "muted" || scene.call === "refused");
  const put = (p: Person, is: Hand["is"]) => {
    setHands((all) => all.map((h) => (h.p.id === p.id && isUp(h) ? { ...h, is } : h)));
  };
  const rise = useCallback(
    (guest: number) => {
      const p = people.find((one) => one.id === `guest-${String(guest)}`);
      if (p !== undefined) setHands((all) => [...all, { p, raise: performance.now(), is: "waiting" }]);
    },
    [people],
  );
  const { live } = scene;
  useEffect(() => {
    if (!live || scene.as === "listener") return undefined;
    const timers = course.map(([ms, guest, up]) =>
      setTimeout(() => {
        if (up) rise(guest);
        else
          setHands((all) =>
            all.map((h) => (h.p.id === `guest-${String(guest)}` && isUp(h) ? { ...h, is: "lowered" } : h)),
          );
      }, ms),
    );
    return () => {
      timers.forEach(clearTimeout);
    };
  }, [live, scene.as, rise]);
  const answers = useRef(0);
  const clear = useCallback(() => {
    setHands((all) => (all.every(isUp) ? all : all.filter(isUp)));
  }, []);
  return {
    w,
    scene,
    phone,
    people: people.map((p) => (p.self === true ? { ...p, role, micOff: muted, talking: false } : p)),
    hands,
    runs: scene.as === "host" || scene.as === "cohost",
    speaks: role === "speaker",
    own,
    muted,
    failed,
    answer: (p, granted) => {
      setFailed(null);
      put(p, granted ? "granting" : "declining");
      setTimeout(() => {
        put(p, granted ? "granted" : "declined");
      }, answerTakes);
      const next = live ? afterAnswers[answers.current++] : undefined;
      if (next !== undefined)
        setTimeout(() => {
          rise(next);
        }, answerTakes + 100);
    },
    clear,
    toggleMute: () => {
      setMuted((m) => !m);
    },
    toggleHand: () => {
      setOwn((o) => (o === "raised" ? "down" : "raised"));
      if (live && own !== "raised")
        setTimeout(() => {
          setOwn((o) => (o === "raised" ? "granted" : o));
        }, 2500);
    },
    speak: () => {
      setRole("speaker");
      setMuted(false);
      setOwn("granted");
    },
    listen: () => {
      setRole("listener");
    },
  };
}

/** Whether the microphone's settings are the reader's to make: they speak, may speak, or asked to. */
const usesMic = (r: Room) => r.speaks || r.own === "raised" || r.own === "granted";

// --- The settings of the sound: `SoundSettings` -------------------------------------------------------------------

const track: CSSProperties = {
  display: "block",
  blockSize: "0.25rem",
  borderRadius: "var(--radius-control)",
  background: "color-mix(in oklab, currentColor 25%, transparent)",
  overflow: "hidden",
};

/** The share of the bar that a voice fills where it does not follow it: in a scene that is not live, or moving less. */
const steady = 0.62;

/** The level a voice starts at, which the bar shows as empty, and the one that fills it (RMS, 0-1). */
const quiet = 0.02;
const loud = 0.3;

/** A voice in sentences of 3.4 s with 1.8 s between them, for a scene: its level (RMS) at `ms`. */
const voiceAt = (ms: number) =>
  ms % 5200 < 3400 ? quiet + 0.24 * Math.abs(Math.sin(ms / 190)) * (0.6 + 0.4 * Math.sin(ms / 700)) : quiet / 5;

/**
 * How loud the microphone hears the reader (`MicrophoneLevel`): a bar that rises with the voice at once and falls
 * from full to empty in `levelFall`, in steps that join, written to the element and never through a render; what is
 * under a voice's level leaves it empty, so that a room's noise does not tremble in it. Off, it is empty at once.
 * Moving less, it stands at one length while the reader talks, pauses shorter than `levelFall` included.
 */
function Level({ on, live, width }: { on: boolean; live: boolean; width: string }) {
  const bar = useRef<HTMLSpanElement>(null);
  const reduced = useMotionReduced();
  useEffect(() => {
    if (!on || !live) return undefined;
    const { level: step, levelFall } = voice.duration;
    const el = bar.current;
    let shown = 0;
    let heard = -Infinity;
    const timer = setInterval(() => {
      const now = performance.now();
      const rms = voiceAt(now);
      if (rms >= quiet) heard = now;
      const share = Math.min(1, Math.max(0, Math.log(rms / quiet) / Math.log(loud / quiet)));
      shown = reduced ? (now - heard < levelFall ? steady : 0) : Math.max(share, shown - step / levelFall);
      el?.style.setProperty("--level", String(shown));
    }, step);
    return () => {
      clearInterval(timer);
      el?.style.setProperty("--level", "0");
    };
  }, [on, live, reduced]);
  return (
    <span aria-hidden="true" style={{ ...track, inlineSize: width }}>
      <span
        ref={bar}
        style={{
          display: "block",
          blockSize: "100%",
          background: "currentColor",
          transform: `translateX(calc((${live ? "var(--level, 0)" : String(on ? steady : 0)} - 1) * 100% * var(--my-direction)))`,
          transition:
            on && live && !reduced ? "transform var(--voice-level-duration) var(--voice-level-ease)" : undefined,
        }}
      />
    </span>
  );
}

function Device({ name, options }: { name: string; options: readonly string[] }) {
  const [value, setValue] = useState("0");
  return (
    <Select
      label={name}
      options={options.map((label, i) => ({ value: String(i), label }))}
      value={value}
      onChange={setValue}
    />
  );
}

function Named({ name, children }: { name: string; children: ReactNode }) {
  return (
    <Stack gap="entry-line">
      <GroupHeading>{name}</GroupHeading>
      {children}
    </Stack>
  );
}

function Adjustments({ w }: { w: Words }) {
  const [chosen, setChosen] = useState<readonly number[]>([0, 1, 2]);
  return (
    <Named name={w.adjust}>
      <ChoiceList
        label={w.adjust}
        multiple
        items={[
          { key: "noise", label: w.noise, nested: w.noiseAbout },
          { key: "gain", label: w.gain },
          { key: "echo", label: w.echo, nested: w.echoAbout },
        ]}
        chosen={[...chosen]}
        onChange={(on) => {
          setChosen(on);
        }}
      />
    </Named>
  );
}

// In a popover: a form's width, no taller than leaves the room in sight, scrolling inside.
const panel: CSSProperties = {
  boxSizing: "border-box",
  inlineSize: "22rem",
  maxInlineSize: "100%",
  maxBlockSize: "min(40rem, 80dvh)",
  padding: "var(--dialog-row-gap, 0.75rem)",
  overflowY: "auto",
};

/**
 * The settings of the sound: the two devices together, the microphone with its level, then the microphone's
 * adjustments, the sound of a raised hand for who runs the room, and Stop speaking, last and apart.
 */
function SoundPanel({ r, onDone }: { r: Room; onDone: () => void }) {
  const { w, scene } = r;
  const [handSound, setHandSound] = useState(true);
  const mic = usesMic(r);
  const heard = r.speaks && !r.muted;
  return (
    <div style={r.phone ? {} : panel}>
      <Stack gap="screen-focus-gap">
        {mic && (
          <Named name={w.input}>
            <Box>
              <Device name={w.input} options={scene.call === "lost" ? w.devices.slice(0, 2) : w.devices} />
            </Box>
            {scene.call === "lost" && (
              <Box as="p" text="caption" tone="muted">
                {w.lost}
              </Box>
            )}
            {r.speaks && (
              <Row align="center" gap="entry-caption">
                <Level on={heard} live={scene.live} width="6rem" />
                <Box as="span" text="caption" tone="muted">
                  {heard ? w.hears : w.offNow}
                </Box>
              </Row>
            )}
          </Named>
        )}
        <Named name={w.output}>
          {scene.outputs ? (
            <Box>
              <Device name={w.output} options={w.outputs} />
            </Box>
          ) : (
            <Box as="p" text="body" tone="muted">
              {w.noOutputs}
            </Box>
          )}
        </Named>
        {mic && <Adjustments w={w} />}
        {r.runs && (
          <Named name={w.hands}>
            <ChoiceList
              label={w.hands}
              multiple
              items={[{ key: "hand-sound", label: w.handSound }]}
              chosen={handSound ? [0] : []}
              onChange={(on) => {
                setHandSound(on.length > 0);
              }}
            />
          </Named>
        )}
        {r.speaks && (
          <Box>
            <Button
              size="timeline"
              touch
              onPress={() => {
                onDone();
                r.listen();
              }}
            >
              {w.listen}
            </Button>
          </Box>
        )}
      </Stack>
    </div>
  );
}

/** The control that opens the settings: a sheet on a phone, a popover from `tablet`. */
function Sound({ r }: { r: Room }) {
  const [open, setOpen] = useState(r.scene.open === "sound");
  return (
    <FormPopup
      open={open}
      onOpenChange={setOpen}
      trigger={<RoomControl icon="display" label={r.w.soundShort} />}
      label={r.w.sound}
    >
      <SoundPanel
        r={r}
        onDone={() => {
          setOpen(false);
        }}
      />
    </FormPopup>
  );
}

// --- Who waits: `RaisedHands` ------------------------------------------------------------------------------------

/**
 * Lets `ref` take no pointer for `guard` from when it comes, and each time `what` stands there changes: a press that
 * soon was aimed at what was there before. It ends on what holds it and does nothing. The keyboard is not held.
 */
function useGuard(ref: RefObject<HTMLElement | null>, what: string) {
  useLayoutEffect(() => {
    const held = ref.current?.animate({ pointerEvents: ["none", "none"] }, { duration: voice.duration.guard });
    return () => {
      held?.cancel();
    };
  }, [ref, what]);
}

/** Moves the focus to what `next` gives when what had it in here is gone, and leaves it anywhere else. */
function useFocusKept(next: () => HTMLElement | null | undefined) {
  const within = useRef(false);
  useLayoutEffect(() => {
    if (!within.current || document.activeElement !== document.body) return;
    within.current = false;
    next()?.focus({ preventScroll: true });
  });
  return {
    onFocus: () => {
      within.current = true;
    },
    // What React takes away tells no blur, and a window that loses the focus keeps its active element.
    onBlur: (e: FocusEvent) => {
      if (document.activeElement !== e.target) within.current = false;
    },
  };
}

/** A row is this tall in every state, two lines of a name or a button, so that no answer moves the row beside it. */
const rowHeight = 2.75;

/** The most rows that show at once: five and a half, so that a cut row says that more follow. */
const rowsShown = 5.5;

/**
 * One whose hand is up: their face, their name on two lines at most, Decline, then the answer that lets them speak.
 * While an answer is on its way, its button spins and the other waits; once settled, a word holds the row's place.
 */
function HandRow({ r, h }: { r: Room; h: Hand }) {
  const { w } = r;
  const { p } = h;
  const row = useRef<HTMLLIElement>(null);
  const up = isUp(h);
  useGuard(row, "row");
  // The button that had the focus is gone, by an answer or by their own hand: the row takes it.
  const kept = useFocusKept(() => row.current);
  const press = (granted: boolean) => () => {
    r.answer(p, granted);
  };
  return (
    <li
      ref={row}
      tabIndex={-1}
      {...kept}
      style={{ display: "grid", alignItems: "center", blockSize: `${String(rowHeight)}rem` }}
    >
      <Row align="center" gap="entry-caption">
        <Avatar name={p.name} src={p.src} size="row" decorative />
        <Box grow lines={2} dir="auto" text="body" weight="label" leading="entry" tone={up ? "text" : "muted"}>
          {p.name}
        </Box>
        {up ? (
          <Row rigid align="center" gap="entry-caption">
            <Button
              size="timeline"
              kind="quiet"
              touch
              busy={h.is === "declining"}
              isDisabled={h.is === "granting"}
              aria-label={`${w.decline}: ${p.name}`}
              onPress={press(false)}
            >
              {w.decline}
            </Button>
            <Button
              size="timeline"
              kind="primary"
              touch
              busy={h.is === "granting"}
              isDisabled={h.is === "declining"}
              aria-label={`${w.grant}: ${p.name}`}
              onPress={press(true)}
            >
              {w.grant}
            </Button>
          </Row>
        ) : (
          <Box as="span" words text="caption" tone="muted">
            {h.is === "granted" ? w.canSpeak : h.is === "declined" ? w.wasDeclined : w.wentDown}
          </Box>
        )}
      </Row>
    </li>
  );
}

/**
 * The band of who waits, over the controls: how many, the first with both answers, and the others on a press, which
 * unfolds the list upward to a height it then keeps. A hand that rises joins at the end; one that settles keeps its
 * place, folded for a moment before the next takes it, unfolded until the list is folded or nobody waits, so that no
 * button changes whose it is under a finger.
 */
function Band({ r }: { r: Room }) {
  const [open, setOpen] = useState(r.scene.open === "hands");
  const { w, hands, clear } = r;
  const [tall, setTall] = useState(hands.length);
  const up = hands.filter(isUp);
  const shown = open ? hands : hands.slice(0, 1);
  const leaves = hands.length > 0 && (open ? up.length === 0 : shown.every((h) => !isUp(h)));
  // Whom the time is for: nothing else that renders the room starts it again.
  const holding = leaves ? shown.map(keyOf).join(" ") : "";
  useEffect(() => {
    if (holding === "") return undefined;
    const timer = setTimeout(clear, voice.duration.settled);
    return () => {
      clearTimeout(timer);
    };
  }, [holding, clear]);
  // Where the row or the button that had the focus is gone, the first row takes it, never a button of its; with the
  // band gone too, the first of the room's controls.
  const list = useRef<HTMLUListElement>(null);
  const kept = useFocusKept(
    () => list.current?.querySelector<HTMLElement>("li") ?? document.querySelector<HTMLElement>("[data-room-control]"),
  );
  if (!r.runs || hands.length === 0) return null;
  const others = up.filter((h) => !shown.includes(h)).length;
  return (
    <div {...kept}>
      <Stack gap="hair" surface="raised" radius="control" pad="embed" {...raisedSurface}>
        <Row align="center" gap="entry-caption">
          <Icon name="hand" place="action" />
          <Box as="span" grow text="body" weight="label">
            {up.length === 0 ? w.hands : w.waits(up.length)}
          </Box>
          {(open || others > 0) && (
            <Row rigid bleedBlock="control-timeline-line" bleedEnd="control-timeline-inline">
              <Button
                size="timeline"
                kind="quiet"
                touch
                aria-expanded={open}
                onPress={() => {
                  clear();
                  setTall(up.length);
                  setOpen(!open);
                }}
              >
                <Row as="span" inline align="center" gap="hair">
                  {open ? w.fold : w.others(others)}
                  {!open && <Icon name="expand" place="caption" />}
                </Row>
              </Button>
            </Row>
          )}
        </Row>
        <ul
          ref={list}
          aria-label={w.waiting}
          style={{
            margin: 0,
            padding: 0,
            listStyle: "none",
            ...(open
              ? {
                  blockSize: `min(${String(Math.min(tall, rowsShown) * rowHeight)}rem, 30dvh)`,
                  overflowY: "auto",
                }
              : {}),
          }}
        >
          {shown.map((h) => (
            <HandRow key={keyOf(h)} r={r} h={h} />
          ))}
        </ul>
      </Stack>
    </div>
  );
}

// --- The room's controls -----------------------------------------------------------------------------------------

type Said = { words: string; action?: string; closes?: true };

/** What the call goes through, and what became of a hand or of an answer. */
function saidNow(r: Room): Said[] {
  const { w, scene } = r;
  const lines: Said[] = [];
  if (scene.call === "reconnecting") lines.push({ words: w.reconnecting });
  if (scene.call === "held") lines.push({ words: w.held, action: w.hear });
  if (scene.call === "muted" && r.muted) lines.push({ words: w.muted });
  if (scene.call === "refused" && r.muted) lines.push({ words: w.refused });
  if (scene.call === "lost" && usesMic(r)) lines.push({ words: w.lost, closes: true });
  if (!r.speaks && r.own === "granted") lines.push({ words: w.youMay });
  if (!r.speaks && r.own === "declined") lines.push({ words: w.youMayNot, closes: true });
  if (r.failed !== null) lines.push({ words: w.failed(r.failed.name, r.failed.granted), closes: true });
  return lines;
}

/**
 * The lines over the band and the controls, the foot's first part, so that one that comes or goes moves neither the
 * controls under it nor the participants. The page's own live region says them.
 */
function Status({ r }: { r: Room }) {
  const [closed, setClosed] = useState<readonly string[]>([]);
  const lines = saidNow(r).filter((line) => !closed.includes(line.words));
  if (lines.length === 0) return null;
  return (
    <Stack gap="entry-line">
      {lines.map((line) => (
        <Row key={line.words} align="start" gap="entry-caption">
          <Row grow wrap align="baseline" gapX="entry-caption">
            <Box as="p" text="body" dir="auto">
              {line.words}
            </Box>
            {line.action !== undefined && (
              <Box as="span" text="body">
                <TextButton onPress={() => undefined}>{line.action}</TextButton>
              </Box>
            )}
          </Row>
          {line.closes === true && (
            <Row rigid bleedBlock="icon-button-inline" bleedEnd="icon-button-inline">
              <IconButton
                icon="close"
                label={r.w.close}
                onPress={() => {
                  setClosed([...closed, line.words]);
                }}
              />
            </Row>
          )}
        </Row>
      ))}
    </Stack>
  );
}

/**
 * The reader's first control: the microphone with its level, Speak once they may, or their hand. One button through
 * all of them, so that the focus stays on it as it turns from one into another.
 */
function First({ r }: { r: Room }) {
  const { w } = r;
  const control = r.speaks
    ? ({ icon: "microphone", label: r.muted ? w.unmute : w.mute, on: r.muted, onPress: r.toggleMute } as const)
    : r.own === "granted"
      ? ({ icon: "microphone", label: w.speak, onPress: r.speak } as const)
      : ({
          icon: "hand",
          label: r.own === "raised" ? w.lower : w.raise,
          on: r.own === "raised",
          onPress: r.toggleHand,
        } as const);
  return (
    <span style={{ position: "relative", display: "inline-grid" }}>
      <RoomControl {...control} />
      {r.speaks && !r.muted && (
        <span
          style={{
            position: "absolute",
            insetBlockStart: "2.4rem",
            insetInline: 0,
            display: "grid",
            justifyContent: "center",
            pointerEvents: "none",
          }}
        >
          <Level on live={r.scene.live} width="1.5rem" />
        </span>
      )}
    </span>
  );
}

function Foot({ r }: { r: Room }) {
  const { w } = r;
  // Let speak or declined, their hand's control becomes another under the finger that would have lowered it.
  const first = useRef<HTMLSpanElement>(null);
  useGuard(first, r.speaks ? "microphone" : r.own === "granted" || r.own === "declined" ? r.own : "hand");
  return (
    <FrameFoot>
      <Stack gap="screen-field-gap">
        <Status r={r} />
        <Band r={r} />
        <RoomControls label={w.controls} end={<RoomControl icon="leave" label={w.leave} onPress={() => undefined} />}>
          <span ref={first} style={{ display: "inline-grid" }}>
            <First r={r} />
          </span>
          <RoomControl icon="react" label={w.react} onPress={() => undefined} />
          <Sound r={r} />
        </RoomControls>
      </Stack>
    </FrameFoot>
  );
}

// --- The room ----------------------------------------------------------------------------------------------------

function Tile({ r, p }: { r: Room; p: Person }) {
  const { w } = r;
  const [open, setOpen] = useState(r.scene.open === "person" && p.id === "hana");
  const hand = r.hands.some((h) => h.p.id === p.id && isUp(h)) || (p.self === true && !r.speaks && r.own === "raised");
  const shown = {
    name: p.name,
    src: p.src,
    size: p.role === "speaker" ? ("stage" as const) : ("listener" as const),
    self: p.self === true ? w.you : undefined,
    role: p.hosting === true ? w.host : p.cohosting === true ? w.cohost : undefined,
    speaking: p.talking === true ? w.speaking : undefined,
    muted: p.role === "speaker" && p.micOff === true ? w.micOff : undefined,
    hand: hand ? w.hand : undefined,
  };
  if (!r.runs || p.self === true || p.hosting === true) return <ParticipantTile {...shown} />;
  return (
    <MenuSurface
      trigger={
        <ParticipantTile
          {...shown}
          onPress={() => {
            setOpen(true);
          }}
        />
      }
      label={w.actions(p.name)}
      placement="bottom start"
      open={open}
      onOpenChange={setOpen}
    >
      <MenuGroup>
        <MenuItem id="role" icon={p.role === "speaker" ? "listener" : "microphone"}>
          {p.role === "speaker" ? w.listener : w.grant}
        </MenuItem>
        {hand && (
          <MenuItem id="decline" icon="declineHand">
            {w.decline}
          </MenuItem>
        )}
        {p.role === "speaker" && (
          <MenuItem id="mute" icon="muteMicrophone">
            {w.muteThem}
          </MenuItem>
        )}
        {r.scene.as === "host" && (
          <MenuItem id="cohost" icon="members">
            {w.makeCohost}
          </MenuItem>
        )}
      </MenuGroup>
      <MenuGroup>
        <MenuItem id="remove" icon="leave">
          {w.remove}
        </MenuItem>
      </MenuGroup>
    </MenuSurface>
  );
}

const headcount = (r: Room) => {
  const n = r.people.length;
  return { shown: r.scene.notices ? `${String(n)}/25` : `${String(n)}/50`, label: r.w.count(n), full: r.scene.notices };
};

/**
 * The room at least as tall as what the viewport leaves it, its foot at the end: in a small room too the controls rest
 * at the viewport's bottom, over the dock on a phone, and stay there as people come and go.
 */
const heldFoot = (phone: boolean): CSSProperties => ({
  display: "flex",
  flexDirection: "column",
  justifyContent: "space-between",
  gap: "var(--entry-room)",
  minBlockSize: `calc(100dvh - var(--shell-gap)${phone ? " - var(--shell-dock, var(--shell-bar))" : ""})`,
});

/**
 * Keeps the participants where they are when the foot gets lower at the page's end, where the page would come down by
 * what it lost: the room stays, empty, after what `ref` holds until the reader has scrolled up past it, or the foot
 * takes it again.
 */
function useRoomKept(ref: RefObject<HTMLDivElement | null>) {
  useLayoutEffect(() => {
    const body = ref.current;
    const foot = body?.parentElement?.querySelector("[data-frame-foot]");
    if (body === null || foot === null || foot === undefined) return undefined;
    let tall = foot.getBoundingClientRect().height;
    let at = window.scrollY;
    let room = 0;
    const keep = (px: number) => {
      room = Math.max(0, px);
      body.style.paddingBlockEnd = `${String(room)}px`;
    };
    // Heard from both: a page that came down tells its scroll before the foot's size, or after it.
    const under = () => document.documentElement.scrollHeight - window.innerHeight - at;
    const settle = () => {
      const grown = foot.getBoundingClientRect().height - tall;
      tall += grown;
      const now = window.scrollY;
      if (grown < 0 && at > now) {
        keep(room + at - now);
        // What the room at least as tall as the viewport took of it, which made the page no longer.
        if (under() < 0) keep(room - under());
        window.scrollTo({ top: at, behavior: "instant" });
        return;
      }
      at = now;
      if (grown > 0) keep(room - grown);
      else if (room > 0) keep(room - Math.max(0, under()));
    };
    // Between the layout and the paint: the page never shows where it would have come down to.
    const sized = new ResizeObserver(settle);
    sized.observe(foot);
    window.addEventListener("scroll", settle, { passive: true });
    return () => {
      sized.disconnect();
      window.removeEventListener("scroll", settle);
    };
  }, [ref]);
}

function InRoom({ r }: { r: Room }) {
  const { w, scene } = r;
  const body = useRef<HTMLDivElement>(null);
  useRoomKept(body);
  const stage = r.people.filter((p) => p.role === "speaker");
  const listeners = r.people.filter((p) => p.role === "listener");
  return (
    <div style={heldFoot(r.phone)}>
      <div ref={body}>
        <ScreenStack>
          <ScreenHead back={<BackButton onPress={() => undefined}>{w.back}</BackButton>}>
            <Row align="start" gap="entry-caption">
              <Box grow>
                <RoomTitle icon="☕" name={w.room} count={headcount(r)} />
              </Box>
              <Box rigid>
                {r.runs ? (
                  <Button size="timeline" touch>
                    {w.manage}
                  </Button>
                ) : (
                  <IconButton icon="more" label={w.more} />
                )}
              </Box>
            </Row>
          </ScreenHead>
          <Box as="p" text="body" dir="auto">
            {w.about}
          </Box>
          {scene.notices && (
            <Box as="p" text="body" tone="muted">
              {w.known}
            </Box>
          )}
          {scene.notices && (
            <FormAlert regular announce={false}>
              {w.over}
            </FormAlert>
          )}
          <Named name={w.speakers}>
            <ParticipantGrid label={w.speakers} size="stage">
              {stage.map((p) => (
                <Tile key={p.id} r={r} p={p} />
              ))}
            </ParticipantGrid>
          </Named>
          <Named name={w.listeners}>
            <ParticipantGrid label={w.listeners} size="listener">
              {listeners.map((p) => (
                <Tile key={p.id} r={r} p={p} />
              ))}
            </ParticipantGrid>
          </Named>
        </ScreenStack>
      </div>
      <Foot r={r} />
    </div>
  );
}

// --- The frame ---------------------------------------------------------------------------------------------------

/** The call's bar on another screen, with what waits for the reader in the room in the place of who hosts it. */
function Bar({ r }: { r: Room }) {
  const { w, scene } = r;
  const up = r.runs ? r.hands.filter(isUp).length : 0;
  const may = !r.speaks && r.own === "granted";
  return (
    <CallBar
      href="#room"
      room={w.room}
      count={{ shown: String(r.people.length), label: w.count(r.people.length) }}
      detail={up > 0 ? w.waits(up) : may ? w.youMayShort : scene.as === "host" ? w.hostedByYou : w.hosted}
      mark={up > 0 ? { icon: "hand", figure: String(up) } : may ? { icon: "microphone" } : undefined}
      muted={r.muted}
      micLabel={r.muted ? w.unmute : w.mute}
      onMic={r.speaks ? r.toggleMute : undefined}
      leaveLabel={w.leave}
      onLeave={() => undefined}
    />
  );
}

function Elsewhere({ w }: { w: Words }) {
  return (
    <Stack gap="feed">
      {[...w.posts, ...w.posts].map((text, i) => {
        const id = `voice-room-rework-post-${String(i)}`;
        return (
          <Entry key={id} labelledBy={id}>
            <Byline
              avatar={<Avatar name={guests[i] ?? ""} src={pictures[i % pictures.length]} size="post" decorative />}
              name={guests[i] ?? ""}
              nameId={id}
              handle={`@guest${String(i)}@my.example`}
              end={
                <Stamp glyph={{ icon: "public", label: w.public }} date={new Date(Date.now() - (i + 1) * 3_600_000)} />
              }
            />
            <Box as="p">{text}</Box>
          </Entry>
        );
      })}
    </Stack>
  );
}

const placeIcons = ["home", "local", "notifications", "search", "room"] as const;

function PlaceItems({ w, at }: { w: Words; at: Scene["at"] }) {
  return (
    <NavList>
      {placeIcons.map((place) => (
        <NavItem
          key={place}
          href={`#${place}`}
          icon={place}
          label={w.places[place]}
          current={place === (at === "room" ? "room" : "home")}
        />
      ))}
    </NavList>
  );
}

function Rework(scene: Scene) {
  const r = useRoom(scene);
  const { w } = r;
  const away = scene.at === "elsewhere";
  return (
    <MenuSheet sheet={r.phone}>
      <Frame>
        <FrameSide label={w.navigation}>
          <FrameMark href="#" label="my.example" light={wordmarkLight} dark={wordmarkDark} />
          <PlaceItems w={w} at={scene.at} />
          {away && !r.phone && <Bar r={r} />}
        </FrameSide>
        <FrameMain>
          <FrameHeading>{away ? w.places.home : w.room}</FrameHeading>
          {away ? <Elsewhere w={w} /> : <InRoom r={r} />}
        </FrameMain>
        <FrameAside label={w.around}>
          <FrameSection id="voice-room-rework-events" icon="events" href="#events" heading={w.events}>
            <SectionList>
              {w.planned.map((title, i) => (
                <SectionLine key={title} href="#event" title={title} caption={w.days[i]} />
              ))}
            </SectionList>
          </FrameSection>
        </FrameAside>
        <FrameDock
          label={w.navigation}
          tabs={<PlaceItems w={w} at={scene.at} />}
          {...(away && r.phone ? { call: <Bar r={r} /> } : {})}
        />
      </Frame>
    </MenuSheet>
  );
}

const choice = <T,>(options: readonly T[]) => ({ control: { type: "inline-radio" as const }, options });

const meta = {
  title: "Voice room rework",
  parameters: { screen: true, layout: "fullscreen" },
  args: {
    as: "host",
    hands: 4,
    at: "room",
    open: "nothing",
    call: "well",
    own: "down",
    answer: "none",
    outputs: true,
    small: false,
    long: false,
    notices: false,
    live: false,
  },
  argTypes: {
    as: choice(["host", "cohost", "speaker", "listener"]),
    hands: choice([0, 1, 4, 12]),
    at: choice(["room", "elsewhere"]),
    open: choice(["nothing", "sound", "hands", "person"]),
    call: choice(["well", "muted", "held", "refused", "reconnecting", "lost"]),
    own: choice(["down", "raised", "granted", "declined"]),
    answer: choice(["none", "going", "failed", "lowered", "settled"]),
  },
  render: (scene) => <Rework key={JSON.stringify(scene)} {...scene} />,
} satisfies Meta<Scene>;
export default meta;

type Story = StoryObj<typeof meta>;

/** The host of a room of thirty while nobody waits: no band. */
export const NoHands: Story = { args: { hands: 0 } };
/** One waits: the band, with nothing to unfold. */
export const OneHand: Story = { args: { hands: 1 } };
/** Four wait: the first with both answers, the others on a press. */
export const FourHands: Story = {};
/** Four, unfolded: the band as tall as its four rows. */
export const HandsOpen: Story = { args: { open: "hands" } };
/** Twelve, unfolded: five rows and a half, or under a third of a low viewport, the rest scrolling inside. */
export const TwelveHandsOpen: Story = { args: { hands: 12, open: "hands" } };
/** An answer on its way: its button spins, the other cannot be pressed. */
export const AnswerGoing: Story = { args: { answer: "going" } };
/** An answer that failed: the line over the band, the row as it was, to press again. */
export const AnswerFailed: Story = { args: { answer: "failed" } };
/** The first lowered their hand while the band is folded: the word holds the place before the next takes it. */
export const HandLowered: Story = { args: { answer: "lowered" } };
/** The second lowered theirs while the list is open: the row stays, with the word. */
export const HandLoweredOpen: Story = { args: { answer: "lowered", open: "hands" } };
/** In the open list, one let speak and one declined, in their places. */
export const Answered: Story = { args: { answer: "settled", open: "hands" } };
/** A name of thirty characters first in the band. */
export const LongName: Story = { args: { long: true } };
/** The host's settings of the sound, open. */
export const SoundOpen: Story = { args: { open: "sound", hands: 0 } };
/** The same where the browser cannot choose a speaker. */
export const SoundNoOutputs: Story = { args: { open: "sound", hands: 0, outputs: false } };
/** What the host may do with a speaker: make them a listener, turn their microphone off. */
export const PersonOpen: Story = { args: { open: "person", hands: 0 } };
/** A small room: the controls rest at the viewport's bottom. */
export const SmallRoom: Story = { args: { small: true, hands: 0 } };
/** A co-host with everything at once: four wait, the sound held back, and both notices. */
export const Crowded: Story = { args: { as: "cohost", call: "held", notices: true } };
/** A speaker: the microphone on. */
export const Speaker: Story = { args: { as: "speaker", hands: 0 } };
/** A speaker a host muted. */
export const SpeakerMuted: Story = { args: { as: "speaker", hands: 0, call: "muted" } };
/** The browser refused the microphone. */
export const MicrophoneRefused: Story = { args: { as: "speaker", hands: 0, call: "refused" } };
/** The chosen microphone went away: the default took over. */
export const MicrophoneLost: Story = { args: { as: "speaker", hands: 0, call: "lost" } };
/** The connection lost, coming back by itself. */
export const Reconnecting: Story = { args: { as: "speaker", hands: 0, call: "reconnecting" } };
/** A listener who may not speak without asking. */
export const Listener: Story = { args: { as: "listener", hands: 1 } };
/** A listener's settings of the sound, open: no microphone. */
export const ListenerSound: Story = { args: { as: "listener", hands: 0, open: "sound" } };
/** A listener with their hand up. */
export const HandRaised: Story = { args: { as: "listener", hands: 0, own: "raised" } };
/** A listener whose raised hand was granted. */
export const MaySpeak: Story = { args: { as: "listener", hands: 0, own: "granted" } };
/** A listener whose raised hand was declined. */
export const Declined: Story = { args: { as: "listener", hands: 0, own: "declined" } };
/** The host on another screen while four wait. */
export const ElsewhereWaiting: Story = { args: { at: "elsewhere" } };
/** The host on another screen while nobody waits: the bar says that they host it. */
export const ElsewhereHosting: Story = { args: { at: "elsewhere", hands: 0 } };
/** A listener on another screen who may now speak. */
export const ElsewhereMaySpeak: Story = { args: { at: "elsewhere", as: "listener", hands: 0, own: "granted" } };
/**
 * The room going on, for a host: two raise a hand within 100 ms, the first lowers it, another raises and lowers it at
 * once, two more follow, and one more after each of the first two answers. The microphone hears a voice.
 */
export const Live: Story = { args: { live: true, hands: 0 } };
/** The room going on, for a listener: a hand they raise is granted after 2.5 s, and Speak turns the microphone on. */
export const LiveListener: Story = { args: { live: true, as: "listener", hands: 0 } };
