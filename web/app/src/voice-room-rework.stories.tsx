// SPDX-License-Identifier: AGPL-3.0-only

// The voice chat room while the reader is in it, drawn anew (ADR-0169 §9): three arrangements in grays, for the
// decider's pick (`voice-room-rework`), each at every scene below. The frame, the tiles, the controls and the surfaces
// are the design system's; the people, the words and the sound are samples, and a press does here what it would do in
// a room, on the samples alone. They answer two questions differently: where the devices live, and how a raised hand
// reaches the host and the co-hosts.
//
// - band: a band over the room's controls while someone waits: the first of them, with the two answers, and a press
//   that unfolds the others in place. One control, Sound settings, opens every setting. The call's bar of another
//   screen says in words how many wait.
// - people: those who wait are a group of their own between the stage and the listeners, each with the two answers;
//   while it is scrolled out of sight, a line over the controls leads back to it. The settings open from a small opener
//   attached to the microphone; who does not speak has the sound's output alone. The call's bar counts the hands after
//   the people.
// - desk: a line that is always there over the controls holds both devices, changed with one press, and what is left
//   of the settings behind a button at its end. Those who wait are a control of the bar with their count, which opens
//   the list; the call's bar has the same control, which answers from any screen.
//
// Alike in all: Stop speaking leaves the bar for the settings, in whole words (in people, for the menu of the
// microphone); the settings of the microphone show only to who speaks, may speak or asked to; a level says that the
// microphone hears the reader; what the call goes through, and what became of a raised hand, is said over the controls.
// The server does not say who raised a hand first: the order is the one in which the reader's own page saw them rise.

import {
  Avatar,
  BackButton,
  Box,
  Button,
  Byline,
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
  HeadcountMark,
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
  Spoken,
  Stack,
  Stamp,
  TextButton,
  useLocale,
  type IconName,
} from "@my/design-system";
import { images } from "@my/design-system/samples";
import { breakpoint } from "@my/design-tokens";
import { Options } from "@my/devtools/options";
import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type CSSProperties,
  type ReactElement,
  type ReactNode,
  type RefObject,
} from "react";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";
import { useNarrowViewport } from "./shell/viewport";

type Variant = "band" | "people" | "desk";

/** A scene: who the reader is in the room, who waits, where they are, what is open, and what the call goes through. */
type Scene = {
  as: "host" | "cohost" | "speaker" | "listener";
  /** How many raised a hand before the scene. */
  hands: 0 | 1 | 4;
  at: "room" | "elsewhere";
  /** What is open as the scene starts: the settings of the sound, or the list of who waits. */
  open: "nothing" | "sound" | "hands";
  /** What the call goes through. */
  call: "well" | "muted" | "held" | "refused" | "reconnecting";
  /** What became of the hand of a listener: not raised, raised, let speak, or declined. */
  own: "down" | "raised" | "granted" | "declined";
  /** The notices over the room: more people than its maximum, and someone the reader blocks in it. */
  notices: boolean;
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
    more_sound: "More sound settings",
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
    show: "Show",
    waits: (n: number) => (n === 1 ? "1 hand raised" : `${String(n)} hands raised`),
    granted: (name: string) => `${name} can speak now, and joins the speakers on pressing Speak.`,
    declined: (name: string) => `You declined the raised hand of ${name}.`,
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
    more_sound: "そのほかの音の設定",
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
    show: "見る",
    waits: (n: number) => `${String(n)} 人が挙手しています`,
    granted: (name: string) => `${name} さんが話せるようになりました。本人が「話す」を押すと話者になります。`,
    declined: (name: string) => `${name} さんの挙手を断りました。`,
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
const raisedBy = [9, 0, 17, 7];

/** Thirty people: a host, two co-hosts and two speakers on the stage, the reader among them, and the listeners. */
function peopleOf(as: Scene["as"]): Person[] {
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
    name,
    src: pictures[i % pictures.length],
    role: "listener",
  }));
  if (as === "listener") listeners.splice(11, 0, { ...reader, role: "listener" });
  else if (as === "host") stage.unshift({ ...reader, hosting: true });
  else stage.push({ ...reader, cohosting: as === "cohost" });
  // One more listener, so that the room is of thirty.
  return [...stage, ...listeners, { id: "guest-last", name: "Wren", role: "listener" }];
}

// --- The room as the scene goes on -------------------------------------------------------------------------------

type Room = {
  w: Words;
  scene: Scene;
  phone: boolean;
  people: Person[];
  /** Who waits, in the order their hands rose. */
  waiting: Person[];
  runs: boolean;
  speaks: boolean;
  own: Scene["own"];
  muted: boolean;
  /** What was said last over the controls: what the host's answer did. */
  said: string | null;
  answer: (p: Person, granted: boolean) => void;
  toggleMute: () => void;
  toggleHand: () => void;
  speak: () => void;
  listen: () => void;
};

function useRoom(scene: Scene): Room {
  const { locale } = useLocale();
  const w = words[locale.startsWith("ja") ? "ja" : "en"];
  const phone = useNarrowViewport();
  const [people] = useState(() => peopleOf(scene.as));
  const [waits, setWaits] = useState(() => raisedBy.slice(0, scene.hands).map((i) => `guest-${String(i)}`));
  const [role, setRole] = useState<"speaker" | "listener">(scene.as === "listener" ? "listener" : "speaker");
  const [own, setOwn] = useState(scene.own);
  const [muted, setMuted] = useState(scene.call === "muted" || scene.call === "refused");
  const [said, setSaid] = useState<string | null>(null);
  return {
    w,
    scene,
    phone,
    people: people.map((p) => (p.self === true ? { ...p, role, micOff: muted, talking: false } : p)),
    waiting: waits.flatMap((id) => people.filter((p) => p.id === id)),
    runs: scene.as === "host" || scene.as === "cohost",
    speaks: role === "speaker",
    own,
    muted,
    said,
    answer: (p, granted) => {
      setWaits((all) => all.filter((id) => id !== p.id));
      setSaid(granted ? w.granted(p.name) : w.declined(p.name));
    },
    toggleMute: () => {
      setMuted((m) => !m);
    },
    toggleHand: () => {
      setOwn((o) => (o === "raised" ? "down" : "raised"));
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

// --- The settings of the sound ------------------------------------------------------------------------------------

const track: CSSProperties = {
  display: "block",
  blockSize: "0.25rem",
  borderRadius: "var(--radius-control)",
  background: "color-mix(in oklab, currentColor 25%, transparent)",
  overflow: "hidden",
};

/** How loud the microphone hears the reader: a bar, empty while it is off. */
function Level({ on, width }: { on: boolean; width: string }) {
  return (
    <span aria-hidden="true" style={{ ...track, inlineSize: width }}>
      <span style={{ display: "block", blockSize: "100%", inlineSize: on ? "62%" : "0", background: "currentColor" }} />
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

const panel: CSSProperties = {
  boxSizing: "border-box",
  inlineSize: "22rem",
  maxInlineSize: "100%",
  maxBlockSize: "min(36rem, 80dvh)",
  overflowY: "auto",
};

/**
 * The settings of the sound: the two devices together, then the microphone's adjustments, the sound of a raised hand
 * for who runs the room, and Stop speaking, last and apart; without the devices where they are shown already.
 */
function SoundPanel({ r, devices = true, onDone }: { r: Room; devices?: boolean; onDone: () => void }) {
  const { w } = r;
  const [handSound, setHandSound] = useState(true);
  const mic = usesMic(r);
  const listens = r.speaks && !r.muted;
  return (
    <div style={r.phone ? {} : { ...panel, padding: "var(--dialog-row-gap, 0.75rem)" }}>
      <Stack gap="screen-focus-gap">
        {devices && mic && (
          <Named name={w.input}>
            <Box>
              <Device name={w.input} options={w.devices} />
            </Box>
            {r.speaks && (
              <Row align="center" gap="entry-caption">
                <Level on={listens} width="6rem" />
                <Box as="span" text="caption" tone="muted">
                  {listens ? w.hears : w.offNow}
                </Box>
              </Row>
            )}
          </Named>
        )}
        {devices && (
          <Named name={w.output}>
            <Box>
              <Device name={w.output} options={w.outputs} />
            </Box>
          </Named>
        )}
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

/** What opens the settings: a sheet on a phone, a popover from `tablet`. */
function Sound({ r, trigger, label, devices }: { r: Room; trigger: ReactElement; label: string; devices?: boolean }) {
  const [open, setOpen] = useState(r.scene.open === "sound");
  return (
    <FormPopup open={open} onOpenChange={setOpen} trigger={trigger} label={label}>
      <SoundPanel
        r={r}
        {...(devices === undefined ? {} : { devices })}
        onDone={() => {
          setOpen(false);
        }}
      />
    </FormPopup>
  );
}

// --- Who waits ---------------------------------------------------------------------------------------------------

/** One who waits, with the two answers at the end: Decline, then the answer that lets them speak. */
function Waiting({ r, p }: { r: Room; p: Person }) {
  return (
    <Row align="center" gap="entry-caption">
      <Avatar name={p.name} src={p.src} size="row" decorative />
      <Box grow lines={1} dir="auto" text="body" weight="label">
        {p.name}
      </Box>
      <Row rigid align="center" gap="entry-caption">
        <Button
          size="timeline"
          kind="quiet"
          touch
          aria-label={`${r.w.decline}: ${p.name}`}
          onPress={() => {
            r.answer(p, false);
          }}
        >
          {r.w.decline}
        </Button>
        <Button
          size="timeline"
          touch
          aria-label={`${r.w.grant}: ${p.name}`}
          onPress={() => {
            r.answer(p, true);
          }}
        >
          {r.w.grant}
        </Button>
      </Row>
    </Row>
  );
}

const queue: CSSProperties = {
  display: "grid",
  gap: "0.75rem",
  margin: 0,
  padding: 0,
  listStyle: "none",
};

function Queue({ r, people, style }: { r: Room; people: readonly Person[]; style?: CSSProperties }) {
  return (
    <ul style={{ ...queue, ...style }} aria-label={r.w.waiting}>
      {people.map((p) => (
        <li key={p.id}>
          <Waiting r={r} p={p} />
        </li>
      ))}
    </ul>
  );
}

/** band: the first who waits, and the others unfolded over them, so that the controls under them do not move. */
function Band({ r }: { r: Room }) {
  const [open, setOpen] = useState(r.scene.open === "hands");
  const { w, waiting } = r;
  if (!r.runs || waiting.length === 0) return null;
  const shown = open ? waiting : waiting.slice(0, 1);
  return (
    <Stack gap="entry-line" surface="raised" radius="control" pad="embed" {...raisedSurface}>
      <Row align="center" gap="entry-caption">
        <Icon name="hand" place="caption" />
        <Box as="span" grow text="caption">
          {w.waits(waiting.length)}
        </Box>
        {waiting.length > 1 && (
          <Box as="span" rigid text="caption">
            <TextButton
              onPress={() => {
                setOpen(!open);
              }}
            >
              {open ? w.fold : w.others(waiting.length - 1)}
            </TextButton>
          </Box>
        )}
      </Row>
      <Queue r={r} people={shown} style={open ? { maxBlockSize: "40dvh", overflowY: "auto" } : {}} />
    </Stack>
  );
}

/** Whether most of what `place` holds is out of sight: past the viewport's top, or under the controls and the tab bar. */
function useOutOfSight(place: RefObject<HTMLElement | null>, there: boolean): boolean {
  const [out, setOut] = useState(false);
  useEffect(() => {
    const el = place.current;
    if (el === null || !there) {
      setOut(false);
      return undefined;
    }
    const watch = new IntersectionObserver(
      ([entry]) => {
        setOut((entry?.intersectionRatio ?? 1) < 0.3);
      },
      { threshold: 0.3, rootMargin: "0px 0px -160px 0px" },
    );
    watch.observe(el);
    return () => {
      watch.disconnect();
    };
  }, [place, there]);
  return out;
}

/** desk: the control of who waits, which opens the list; `trigger` is the bar's own. */
function Hands({ r, trigger }: { r: Room; trigger: ReactElement }) {
  const [open, setOpen] = useState(r.scene.open === "hands");
  if (!r.runs || r.waiting.length === 0) return null;
  return (
    <FormPopup open={open} onOpenChange={setOpen} trigger={trigger} label={r.w.waiting}>
      <div style={r.phone ? {} : { ...panel, padding: "0.75rem" }}>
        <Queue r={r} people={r.waiting} />
      </div>
    </FormPopup>
  );
}

// --- The room's controls -----------------------------------------------------------------------------------------

/** What the call goes through, and what became of a hand, over the controls. */
function status(r: Room): { words: string; action?: string }[] {
  const { w, scene } = r;
  const lines: { words: string; action?: string }[] = [];
  if (scene.call === "reconnecting") lines.push({ words: w.reconnecting });
  if (scene.call === "held") lines.push({ words: w.held, action: w.hear });
  if (scene.call === "muted" && r.muted) lines.push({ words: w.muted });
  if (scene.call === "refused" && r.muted) lines.push({ words: w.refused });
  if (!r.speaks && r.own === "granted") lines.push({ words: w.youMay });
  if (!r.speaks && r.own === "declined") lines.push({ words: w.youMayNot });
  if (r.said !== null) lines.push({ words: r.said });
  return lines;
}

function Status({ r }: { r: Room }) {
  return (
    <div role="status" style={{ display: "grid", gap: "0.25rem" }}>
      {status(r).map((line) => (
        <Row key={line.words} wrap align="baseline" gapX="entry-caption">
          <Box as="p" text="body" dir="auto">
            {line.words}
          </Box>
          {line.action !== undefined && (
            <Box as="span" text="body">
              <TextButton onPress={() => undefined}>{line.action}</TextButton>
            </Box>
          )}
        </Row>
      ))}
    </div>
  );
}

/** A control with the microphone's level inside its tile, at the bottom. */
function Leveled({ on, children }: { on: boolean; children: ReactNode }) {
  if (!on) return children;
  return (
    <span style={{ position: "relative", display: "inline-grid" }}>
      {children}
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
        <Level on width="1.5rem" />
      </span>
    </span>
  );
}

/** The reader's first control: the microphone, Speak once they may, or their hand. */
function First({ r, level }: { r: Room; level: boolean }) {
  const { w } = r;
  if (r.speaks)
    return (
      <Leveled on={level && !r.muted}>
        <RoomControl icon="microphone" label={r.muted ? w.unmute : w.mute} on={r.muted} onPress={r.toggleMute} />
      </Leveled>
    );
  if (r.own === "granted") return <RoomControl icon="microphone" label={w.speak} onPress={r.speak} />;
  return (
    <RoomControl
      icon="hand"
      label={r.own === "raised" ? w.lower : w.raise}
      on={r.own === "raised"}
      onPress={r.toggleHand}
    />
  );
}

const splitTile: CSSProperties = {
  display: "inline-flex",
  alignItems: "center",
  blockSize: "var(--voice-control)",
  borderRadius: "var(--radius-overlay)",
  background: "var(--color-surface-raised)",
};

/** people: the microphone with the opener of its settings attached at its end, one tile of two presses. */
function SplitMic({ r }: { r: Room }) {
  const { w, muted } = r;
  return (
    <span style={{ display: "inline-grid", justifyItems: "center", gap: "0.125rem", flex: "none" }}>
      <span style={splitTile}>
        <button
          type="button"
          aria-label={muted ? w.unmute : w.mute}
          onClick={r.toggleMute}
          style={{
            display: "grid",
            placeContent: "center",
            justifyItems: "center",
            gap: "0.125rem",
            inlineSize: "var(--voice-control)",
            blockSize: "100%",
            padding: 0,
            border: 0,
            borderRadius: "var(--radius-overlay)",
            background: muted ? "var(--color-text)" : "transparent",
            color: muted ? "var(--color-surface)" : "var(--color-text)",
            cursor: "pointer",
          }}
        >
          <Icon name="microphone" place="navigation" on={muted} />
          {!muted && <Level on width="1.5rem" />}
        </button>
        <Sound r={r} label={w.sound} trigger={<IconButton icon="expand" label={w.sound} />} />
      </span>
      <Box as="span" text="caption" weight="label" aria-hidden="true">
        {muted ? w.unmute : w.mute}
      </Box>
    </span>
  );
}

/** desk: the two devices on one line, and the rest of the settings behind the button at its end. */
function DeviceLine({ r }: { r: Room }) {
  const { w } = r;
  const device = (icon: IconName, name: string, options: readonly string[]) => (
    <Row grow align="center" gap="entry-caption">
      <Icon name={icon} place="action" />
      <Box grow>
        <Device name={name} options={options} />
      </Box>
    </Row>
  );
  return (
    <Row align="center" gap="entry-caption">
      {usesMic(r) && device("microphone", w.input, w.devices)}
      {device("hear", w.output, w.outputs)}
      {(usesMic(r) || r.runs) && (
        <Row rigid>
          <Sound
            r={r}
            devices={false}
            label={w.more_sound}
            trigger={<IconButton icon="display" label={w.more_sound} />}
          />
        </Row>
      )}
    </Row>
  );
}

function Foot({ variant, r, group }: { variant: Variant; r: Room; group: RefObject<HTMLElement | null> }) {
  const { w } = r;
  const waits = r.runs && r.waiting.length > 0;
  const away = useOutOfSight(group, variant === "people" && waits);
  return (
    <FrameFoot>
      <Stack gap="screen-field-gap">
        <Status r={r} />
        {variant === "band" && <Band r={r} />}
        {variant === "people" && waits && away && (
          <Row align="center" gap="entry-caption">
            <Icon name="hand" place="caption" />
            <Box as="span" text="caption">
              {w.waits(r.waiting.length)}
            </Box>
            <Box as="span" text="caption">
              <TextButton
                onPress={() => {
                  group.current?.scrollIntoView({ block: "center" });
                }}
              >
                {w.show}
              </TextButton>
            </Box>
          </Row>
        )}
        {variant === "desk" && <DeviceLine r={r} />}
        <RoomControls label={w.controls} end={<RoomControl icon="leave" label={w.leave} onPress={() => undefined} />}>
          {variant === "people" && r.speaks ? <SplitMic r={r} /> : <First r={r} level={variant === "band"} />}
          <RoomControl icon="react" label={w.react} onPress={() => undefined} />
          {variant === "band" && (
            <Sound r={r} label={w.sound} trigger={<RoomControl icon="display" label={w.soundShort} />} />
          )}
          {variant === "people" && !r.speaks && (
            <Sound
              r={r}
              label={w.sound}
              trigger={
                <RoomControl icon={usesMic(r) ? "display" : "hear"} label={usesMic(r) ? w.soundShort : w.output} />
              }
            />
          )}
          {variant === "desk" && (
            <Hands r={r} trigger={<RoomControl icon="hand" label={`${w.hands} ${String(r.waiting.length)}`} />} />
          )}
        </RoomControls>
      </Stack>
    </FrameFoot>
  );
}

// --- The room ----------------------------------------------------------------------------------------------------

function Tile({ r, p }: { r: Room; p: Person }) {
  const { w } = r;
  const [open, setOpen] = useState(false);
  const shown = {
    name: p.name,
    src: p.src,
    size: p.role === "speaker" ? ("stage" as const) : ("listener" as const),
    self: p.self === true ? w.you : undefined,
    role: p.hosting === true ? w.host : p.cohosting === true ? w.cohost : undefined,
    speaking: p.talking === true ? w.speaking : undefined,
    muted: p.role === "speaker" && p.micOff === true ? w.micOff : undefined,
    hand:
      r.waiting.some((q) => q.id === p.id) || (p.self === true && !r.speaks && r.own === "raised") ? w.hand : undefined,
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
        <MenuItem id="role" icon={p.role === "speaker" ? "members" : "microphone"}>
          {p.role === "speaker" ? w.listener : w.grant}
        </MenuItem>
        {p.role === "speaker" && (
          <MenuItem id="mute" icon="roomUnavailable">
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

function InRoom({ variant, r }: { variant: Variant; r: Room }) {
  const { w, scene } = r;
  const group = useRef<HTMLElement>(null);
  const apart = variant === "people" && r.runs && r.waiting.length > 0;
  const stage = r.people.filter((p) => p.role === "speaker");
  const listeners = r.people.filter((p) => p.role === "listener" && !(apart && r.waiting.includes(p)));
  return (
    <ScreenStack>
      <ScreenHead back={<BackButton onPress={() => undefined}>{w.back}</BackButton>}>
        <Row align="start" gap="entry-caption">
          <Box grow>
            <RoomTitle icon="☕" name={w.room} count={{ shown: "30", label: w.count(30) }} />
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
        <Box as="p" text="body">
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
      {apart && (
        <section ref={group}>
          <Named name={`${w.waiting} ${String(r.waiting.length)}`}>
            <Queue r={r} people={r.waiting} />
          </Named>
        </section>
      )}
      <Named name={w.listeners}>
        <ParticipantGrid label={w.listeners} size="listener">
          {listeners.map((p) => (
            <Tile key={p.id} r={r} p={p} />
          ))}
        </ParticipantGrid>
      </Named>
      <Foot variant={variant} r={r} group={group} />
    </ScreenStack>
  );
}

// --- The call's bar on another screen ----------------------------------------------------------------------------

const desktopQuery = `(width >= ${String(breakpoint.desktop)}rem)`;
const subscribeDesktop = (listener: () => void) => {
  const list = window.matchMedia(desktopQuery);
  list.addEventListener("change", listener);
  return () => {
    list.removeEventListener("change", listener);
  };
};
const useDesktop = () =>
  useSyncExternalStore(
    subscribeDesktop,
    () => window.matchMedia(desktopQuery).matches,
    () => false,
  );

const barLink: CSSProperties = {
  display: "flex",
  flex: "1 1 0",
  minInlineSize: 0,
  alignItems: "center",
  gap: "0.5rem",
  color: "inherit",
  textDecoration: "none",
};

const barStyles: Record<"dock" | "rail" | "card", CSSProperties> = {
  dock: {
    display: "flex",
    alignItems: "center",
    gap: "0.5rem",
    minBlockSize: "var(--shell-call-bar)",
    paddingInline: "var(--shell-edge) var(--shell-inset)",
    background: "var(--color-surface-raised)",
  },
  rail: {
    display: "grid",
    justifyItems: "center",
    gap: "var(--shell-inset)",
    marginBlockStart: "auto",
    paddingBlock: "var(--shell-inset)",
    borderRadius: "var(--radius-overlay)",
    background: "var(--color-surface-raised)",
  },
  card: {
    display: "grid",
    gap: "0.75rem",
    marginBlockStart: "auto",
    padding: "0.75rem",
    borderRadius: "var(--radius-overlay)",
    background: "var(--color-surface-raised)",
  },
};

/** The figure of who waits beside the hand's glyph, heard as its sentence. */
function HandCount({ r }: { r: Room }) {
  return <HeadcountMark glyph="hand" count={{ shown: String(r.waiting.length), label: r.w.waits(r.waiting.length) }} />;
}

/**
 * The call's bar as the frame puts it: over the tab bar, in the rail, or at the sidebar's end as a card. `band` says in
 * words who waits, in place of the host; `people` counts them after the people; `desk` has a control that opens them.
 */
function Bar({ variant, r, place }: { variant: Variant; r: Room; place: "dock" | "rail" | "card" }) {
  const { w } = r;
  const waits = r.runs && r.waiting.length > 0;
  const may = !r.speaks && r.own === "granted";
  const detail = may ? w.youMayShort : r.scene.as === "host" ? w.hostedByYou : w.hosted;
  const link = (
    <a href="#room" style={place === "rail" ? { color: "inherit" } : barLink}>
      <Icon name="live" place="action" />
      {place === "rail" ? (
        <Spoken>{w.room}</Spoken>
      ) : (
        <span style={{ display: "grid", minInlineSize: 0 }}>
          <Row as="span" align="baseline" gap="entry-caption">
            <Box as="span" lines={1} weight="label" dir="auto">
              {w.room}
            </Box>
            <Row as="span" rigid gap="entry-caption">
              <Box as="span" text="caption" tone="muted">
                <HeadcountMark count={{ shown: "30", label: w.count(30) }} />
              </Box>
              {variant === "people" && waits && (
                <Box as="span" text="caption">
                  <HandCount r={r} />
                </Box>
              )}
            </Row>
          </Row>
          {variant === "band" && waits ? (
            <Row as="span" align="center" gap="hair">
              <Icon name="hand" place="caption" />
              <Box as="span" text="caption" lines={1}>
                {w.waits(r.waiting.length)}
              </Box>
            </Row>
          ) : (
            <Box as="span" text="caption" tone={may ? "text" : "muted"} lines={1}>
              {detail}
            </Box>
          )}
        </span>
      )}
    </a>
  );
  const hands = waits && variant === "desk" && (
    <Hands
      r={r}
      trigger={
        <Button size="timeline" kind={place === "card" ? "secondary" : "quiet"} touch>
          <HandCount r={r} />
        </Button>
      }
    />
  );
  return (
    <div
      role="group"
      aria-label={w.room}
      style={barStyles[place]}
      {...raisedSurface}
      {...(place === "dock" ? { "data-frame-call": "" } : {})}
    >
      {link}
      {/* The rail has no words: each option shows the hand and the count there, and only desk's is a press that opens. */}
      {place === "rail" && waits && variant !== "desk" && (
        <Box as="span" text="caption">
          <HandCount r={r} />
        </Box>
      )}
      {place === "card" && hands}
      {place === "card" ? (
        <Row even gap="entry-caption">
          {r.speaks && (
            <Button size="timeline" onPress={r.toggleMute}>
              {r.muted ? w.unmute : w.mute}
            </Button>
          )}
          <Button size="timeline">{w.leave}</Button>
        </Row>
      ) : (
        <Row {...(place === "rail" ? { wrap: true } : {})} rigid={place === "dock"} align="center" justify="center">
          {hands}
          {r.speaks && <IconButton icon="microphone" label={r.muted ? w.unmute : w.mute} onPress={r.toggleMute} />}
          <IconButton icon="leave" label={w.leave} />
        </Row>
      )}
    </div>
  );
}

// --- The frame ---------------------------------------------------------------------------------------------------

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

function Screen({ variant, r }: { variant: Variant; r: Room }) {
  const { w, scene } = r;
  const desktop = useDesktop();
  const away = scene.at === "elsewhere";
  return (
    <Frame>
      <FrameSide label={w.navigation}>
        <FrameMark href="#" label="my.example" light={wordmarkLight} dark={wordmarkDark} />
        <PlaceItems w={w} at={scene.at} />
        {away && !r.phone && <Bar variant={variant} r={r} place={desktop ? "card" : "rail"} />}
      </FrameSide>
      <FrameMain>
        <FrameHeading>{away ? w.places.home : w.room}</FrameHeading>
        {away ? <Elsewhere w={w} /> : <InRoom variant={variant} r={r} />}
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
        {...(away && r.phone ? { call: <Bar variant={variant} r={r} place="dock" /> } : {})}
      />
    </Frame>
  );
}

/** Grays only while the arrangement is settled: the whole page, and what opens over it. */
function useGrays() {
  useEffect(() => {
    const root = document.documentElement;
    const before = root.style.filter;
    root.style.filter = "grayscale(1)";
    return () => {
      root.style.filter = before;
    };
  }, []);
}

function Rework(scene: Scene) {
  useGrays();
  const r = useRoom(scene);
  return (
    <MenuSheet sheet={r.phone}>
      <Options
        id="voice-room-rework"
        variants={{
          band: <Screen key="band" variant="band" r={r} />,
          people: <Screen key="people" variant="people" r={r} />,
          desk: <Screen key="desk" variant="desk" r={r} />,
        }}
      />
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
    notices: false,
  },
  argTypes: {
    as: choice(["host", "cohost", "speaker", "listener"]),
    hands: choice([0, 1, 4]),
    at: choice(["room", "elsewhere"]),
    open: choice(["nothing", "sound", "hands"]),
    call: choice(["well", "muted", "held", "refused", "reconnecting"]),
    own: choice(["down", "raised", "granted", "declined"]),
  },
  render: (scene) => <Rework key={JSON.stringify(scene)} {...scene} />,
} satisfies Meta<Scene>;
export default meta;

type Story = StoryObj<typeof meta>;

/** The host of a room of thirty while four wait; the controls of the story change who the reader is and what goes on. */
export const FourHands: Story = {};
/** The host while one waits. */
export const OneHand: Story = { args: { hands: 1 } };
/** The host while nobody waits. */
export const NoHands: Story = { args: { hands: 0 } };
/** All who wait, unfolded or in their list. */
export const HandsOpen: Story = { args: { open: "hands" } };
/** The host on another screen while four wait. */
export const ElsewhereWaiting: Story = { args: { at: "elsewhere" } };
/** The host's settings of the sound, open. */
export const SoundOpen: Story = { args: { open: "sound", hands: 1 } };
/** A speaker: the microphone on. */
export const Speaker: Story = { args: { as: "speaker", hands: 0 } };
/** A speaker a host muted. */
export const SpeakerMuted: Story = { args: { as: "speaker", hands: 0, call: "muted" } };
/** A co-host with everything at once: four wait, the sound held back, and both notices. */
export const Crowded: Story = { args: { as: "cohost", call: "held", notices: true } };
/** A listener who may not speak without asking. */
export const Listener: Story = { args: { as: "listener", hands: 1 } };
/** A listener's settings of the sound, open. */
export const ListenerSound: Story = { args: { as: "listener", hands: 0, open: "sound" } };
/** A listener whose raised hand was granted. */
export const MaySpeak: Story = { args: { as: "listener", hands: 0, own: "granted" } };
/** A listener whose raised hand was declined. */
export const Declined: Story = { args: { as: "listener", hands: 0, own: "declined" } };
