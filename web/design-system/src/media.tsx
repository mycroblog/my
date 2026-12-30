// SPDX-License-Identifier: AGPL-3.0-only

// The media of an entry (a post's attachments), with no border and the corners of a control. The pictures (images,
// GIFs and videos) share one box 16:9 of its width up to a height at the full width, so that the next entry shows on
// the same screen at PC: one alone, two side by side, three or four in a grid of two by two. A sound is a row of its
// own under them, a play button, its description, a bar that shows and moves its position, and its length; a file of a
// kind the client cannot show is a link to it. As a preview (in a quoted post), each picture is a small tile in a row,
// so that what is embedded never outweighs what carries it, and nothing in it plays or opens; a video's and a GIF's
// carry their marks at its size.
//
// Where the reader chose small pictures on this device (picture-size.tsx), each picture is a tile instead of the box,
// in one row from the start of the text, in the post's order: a quarter of the column less the row's three gaps and
// 4:3, the same tile whether the post has one picture or four (the most a post has, so the row never wraps), its
// picture cut to it around its middle. A tile is a button that opens the viewer at its picture, a video's too: nothing
// plays in a tile. Its marks sit along its lower edge, ALT and GIF from the start and a video's length at the end, and
// in a narrow column a tile with a kind's mark (GIF, a length) leaves ALT out; a video's play disc, a quoted post's
// tile's, stands in the middle of the room above the marks, or of the tile when it has none. Sounds and files stay
// rows.
//
// A picture is a button: an image or a GIF opens the viewer at it (`onOpen`), a video plays where it is, whole
// in the box at its own shape, with the browser's controls, and opens large from its corner. A GIF plays muted and looped where an animated image may move
// (reduced-motion.tsx: while its post is hovered, when the app moves less), and stands still on its first frame
// otherwise. Marks sit in a picture's corners on a dark backing, in white at any
// scheme: ALT where it has a description, GIF, a video's length. Each picture's alternative text is its description;
// one without one is named by its kind.
//
// A video or a GIF without a poster of its own (a remote one whose server declared none) shows its first frame instead:
// the video itself, of which only its metadata and that frame load, never playing.
//
// Sensitive media (`sensitive`) stays covered until the reader shows it, apart from a content warning, which folds
// the text: one muted line above it names what it is by kind and count ("4 sensitive images") and ends in a button,
// Show, then Hide, in the same place and words in both states; the pictures under it are their blurhash, nothing of them loaded
// until shown (the reader's privacy and bandwidth), and a press on them shows them too; sounds and files are folded out
// of the layout. A link card's sensitive image takes the same line. Small tiles keep their size and place covered,
// each its blurhash alone, and over them Show follows the line's words directly, so that it stays by the tiles, which
// end short of the column.

import {
  useEffect,
  useId,
  useRef,
  useState,
  type ComponentProps,
  type CSSProperties,
  type ReactElement,
  type ReactNode,
} from "react";
import { Button as AriaButton } from "react-aria-components";
import { tv } from "tailwind-variants/lite";
import { Blurhash } from "./blurhash";
import { Button } from "./button";
import { IconButton } from "./icon-button";
import { Icon } from "./icons";
import { Box, Column, Layers, Pin, Row, Stack } from "./layout";
import { stringsIn, useReader } from "./locale";
import { usePictureSize, type PictureSize } from "./picture-size";
import { usePreviewState } from "./preview";
import { useImagesMove } from "./reduced-motion";

export type MediaKind = "image" | "gifv" | "video" | "audio" | "unknown";

export type MediaItem = {
  /**
   * Where the picture is served: a preview's own rendition when there is one, a video's or a sound's poster; empty for
   * a video or a GIF without one, which shows its first frame.
   */
  src: string;
  /** The alternative text; empty for none. */
  alt: string;
  /** What tells the item apart from the others (its id). */
  id: string;
  /** The kind; an image by default. */
  kind?: MediaKind | undefined;
  /** The file itself: a video's or a sound's, an image's largest rendition (the viewer's), an unknown file's link. */
  href?: string | undefined;
  /** A video's or a sound's length in seconds. */
  duration?: number | undefined;
  /** The size of the file itself in px (an image's original), when it is known: the viewer's box before it loads. */
  width?: number | undefined;
  height?: number | undefined;
  /** The picture's blurhash, drawn while it is covered. */
  blurhash?: string | undefined;
};

// How a picture answers the pointer, never moving: the press tokens' shade over it, at the share a filled control mixes
// in hovered and pressed; and the ring inside it on keyboard focus.
const pictureShade = [
  "data-hovered:bg-[color-mix(in_srgb,var(--press-shade)_var(--press-hover),transparent)]",
  "data-pressed:bg-[color-mix(in_srgb,var(--press-shade)_var(--press-pressed),transparent)]",
  "data-focus-visible:shadow-focus-inset",
].join(" ");

const grid = tv({
  slots: {
    cell: "bg-surface-raised",
    picture: "object-cover",
    // A video that plays shows whole, never cut to the box, on the viewer's near-opaque black. The browser's own full
    // screen may keep the fit it has here.
    player: "bg-viewer-scrim object-contain",
    press: ["cursor-zoom-in rounded-control border-0 bg-transparent p-0 outline-hidden", pictureShade],
    marks: "pointer-events-none",
    mark: "rounded-control bg-media-badge px-media-mark text-caption font-label text-on-media",
    // A thin light ring keeps the disc's edge on a dark picture, where its backing alone would merge into it.
    play: "pointer-events-none size-media-play rounded-full bg-media-badge text-on-media ring-1 ring-on-media/50",
    corner: "rounded-control bg-media-badge text-on-media",
  },
});

// A quoted post's small tile: its picture under the mark of its kind, a video's play disc in its middle and a GIF's
// mark in its corner, as on a picture at the full width, at the tile's size; a sound's note on the same disc.
const tile = tv({
  slots: {
    root: "h-media-preview-height w-media-preview-width rounded-control bg-surface-raised",
    // As large as the tile, whatever the picture's own size: a blurhash's square would make the cell taller.
    picture: "h-media-preview-height w-media-preview-width object-cover",
    corner: "box-border p-media-badge",
    mark: "rounded-control bg-media-badge px-media-mark text-caption font-label text-on-media",
    play: "rounded-full bg-media-badge p-media-mark text-caption text-on-media ring-1 ring-on-media/50",
    // A sound's disc, the play disc's size: on the tile's plain surface, not on a picture, it takes the viewer's
    // near-opaque black to read as dark as a play disc on its picture, and its outlined note an action's size to fill
    // the disc as the solid triangle does.
    note: "rounded-full bg-viewer-scrim p-media-mark-glyph text-caption text-on-media ring-1 ring-on-media/50",
  },
});

// The pictures' box, a layout part of its own: one box 16:9 of its container's width up to a height, whose frame is
// the container it measures, laid out by how many pictures there are (two columns from two, two rows from three, the
// first of three taking the whole first column).
const pictures = tv({
  slots: {
    frame: "@container",
    box: [
      "grid gap-media overflow-hidden rounded-control",
      "h-[min(calc(100cqw*var(--media-ratio)),var(--media-max-height))]",
    ],
  },
  variants: {
    columns: { 1: { box: "grid-cols-[minmax(0,1fr)]" }, 2: { box: "grid-cols-[minmax(0,1fr)_minmax(0,1fr)]" } },
    rows: { 1: { box: "grid-rows-[minmax(0,1fr)]" }, 2: { box: "grid-rows-[minmax(0,1fr)_minmax(0,1fr)]" } },
    tall: { true: { box: "[&>:first-child]:row-span-2" } },
  },
});

function PictureGrid({ count, children }: { count: number; children: ReactNode }) {
  const s = pictures({ columns: count === 1 ? 1 : 2, rows: count > 2 ? 2 : 1, tall: count === 3 });
  return (
    <div className={s.frame()}>
      <div className={s.box()}>{children}</div>
    </div>
  );
}

// A small tile of a post's picture, where the reader chose small pictures: the corners of a control on the raised
// surface, its picture cut to it, its marks along its lower edge with the box's marks' look, and a video's play disc
// the one of a quoted post's tile.
const small = tv({
  slots: {
    root: "rounded-control bg-surface-raised",
    picture: "object-cover",
    marks: "pointer-events-none",
    edge: "box-border px-media-badge pb-media-badge",
  },
});

/**
 * The small tiles' row, a layout part of its own: its frame is the container it measures, and each tile is as wide as
 * a share of the frame less the row's gaps (a quarter less three), whatever their number, and as tall as its share of
 * that width (4:3), in one line from the start.
 */
function TileRow({ children }: { children: ReactNode }) {
  return (
    <div className="@container">
      <div
        className={[
          "flex gap-media [&>*]:flex-none",
          "[&>*]:w-[calc((100cqw-(var(--media-tile-across)-1)*var(--media-gap))/var(--media-tile-across))]",
          "[&>*]:aspect-[1/var(--media-tile-ratio)]",
        ].join(" ")}
      >
        {children}
      </div>
    </div>
  );
}

/** What a tile shows only where its row's column has the room: a description's mark beside a kind's. */
function RoomyOnly({ children }: { children: ReactNode }) {
  return <span className="contents @max-[28rem]:hidden">{children}</span>;
}

const line = tv({
  slots: {
    // A caption's type in the muted color, the glyph and the toggle level with the label's first line.
    root: "font-sans text-caption text-muted-text",
    glyph: "h-control-timeline",
    // Centred on the toggle's height, as a content warning's summary is (disclosure.tsx).
    text: "py-media-line",
  },
});

// The covered pictures' own button: a press anywhere on them shows them, as the line does; out of the tab order and
// hidden from a screen reader, since the line is the one a keyboard reaches and a screen reader hears. It goes as it is
// pressed, so it never takes the focus, which stays where it was.
const veil = `cursor-pointer rounded-control border-0 bg-transparent p-0 outline-hidden ${pictureShade}`;

const audio = tv({
  slots: {
    root: "rounded-control bg-surface-raised py-disclosure-padding pe-embed ps-disclosure-padding",
    name: "text-body",
    meta: "text-caption text-muted-text tabular-nums",
    // Never `rounded-full`: that is 50%, a circle's, and turns a wide bar into an ellipse.
    track: "h-media-track rounded-control bg-[color-mix(in_oklab,currentColor_35%,transparent)]",
    done: "bg-text",
    // Not drawn, over the bar and the room around it: a press or a drag there lands on the control itself.
    seek: "peer cursor-pointer opacity-0 disabled:cursor-default",
    // The outline is what shows of it with forced colors.
    thumb: "rounded-full bg-text outline-1 -outline-offset-1 outline-text peer-focus-visible:shadow-focus",
  },
});

const file = tv({
  base: [
    "rounded-control bg-surface-raised px-embed py-disclosure-padding",
    "text-body text-text no-underline outline-hidden data-focus-visible:shadow-focus hover:bg-surface-raised-hover",
    "active:translate-y-press active:bg-surface-raised-pressed",
  ],
});

/** A length in seconds as the time a player shows: 0:07, 3:12, 1:02:03. */
export function playTime(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  const two = (n: number) => String(n).padStart(2, "0");
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return h > 0 ? `${h}:${two(m)}:${two(s % 60)}` : `${m}:${two(s % 60)}`;
}

const kindOf = (m: MediaItem): MediaKind => m.kind ?? "image";
const isPicture = (m: MediaItem) => ["image", "gifv", "video"].includes(kindOf(m));

type T = ReturnType<typeof stringsIn>["t"];

/**
 * The address a video's first frame is drawn from: the file at its start (a media fragment), which Safari needs to paint
 * a frame of a video that has not played; an address that already has a fragment is kept.
 */
const firstFrameOf = (href: string) => (href.includes("#") ? href : `${href}#t=0.001`);

/**
 * A picture's still, to give a `Box` as what it draws: its image (`src`), or for a video or a GIF without one, its first
 * frame (`video`, the file), drawn by the video itself, which loads only its metadata and never plays, takes no focus and
 * has no controls. The still is named by `alt` as an image is, and hidden from a screen reader when that is empty.
 */
export function stillOf({
  src,
  alt,
  video,
}: {
  src: string;
  alt: string;
  video?: string | undefined;
}): ReactElement<{ className?: string }> {
  if (src !== "" || video === undefined || video === "") return <img src={src} alt={alt} />;
  return (
    <video
      src={firstFrameOf(video)}
      preload="metadata"
      muted
      playsInline
      disablePictureInPicture
      {...(alt === "" ? { "aria-hidden": true } : { "aria-label": alt })}
    />
  );
}

/** The file whose first frame stands for a picture without a poster: a video's or a GIF's. */
const frameOf = (m: MediaItem) => (kindOf(m) === "video" || kindOf(m) === "gifv" ? m.href : undefined);

/** A video's poster, none when it has none (an empty `poster` is not one). */
const posterOf = (m: MediaItem) => (m.src === "" ? undefined : m.src);

/** Gives the focus to a video's player, a tab stop, as it takes the place of the play button, which had it. */
const takeFocus = (player: HTMLVideoElement | null) => {
  player?.focus({ preventScroll: true });
};

/** A press layer's button, hovered or pressed as a story's preview asks. */
function usePreviewed() {
  const preview = usePreviewState();
  return (props: ComponentProps<"button">, { isHovered, isPressed }: { isHovered: boolean; isPressed: boolean }) => (
    <button
      {...props}
      data-hovered={isHovered || preview === "hover" || undefined}
      data-pressed={isPressed || preview === "pressed" || undefined}
    />
  );
}

/**
 * The ref of a GIF's player, which plays when it may move from then on (`moves`, its post hovered) and stops on its
 * first frame when it may no longer; whether it starts playing is its `autoPlay`.
 */
function useMovingGif(moves: boolean) {
  const ref = useRef<HTMLVideoElement>(null);
  const was = useRef(moves);
  useEffect(() => {
    const player = ref.current;
    if (was.current === moves) return;
    was.current = moves;
    if (player === null) return;
    if (moves) {
      player.play().catch(() => undefined);
      return;
    }
    player.pause();
    player.currentTime = 0;
  }, [moves]);
  return ref;
}

/** One picture of the grid: what it draws, what pressing it does, and its marks. */
function Cell({
  item,
  covered,
  t,
  onOpen,
}: {
  item: MediaItem;
  covered: boolean;
  t: T;
  onOpen: (() => void) | undefined;
}) {
  const kind = kindOf(item);
  const s = grid();
  const previewed = usePreviewed();
  const [playing, setPlaying] = useState(false);
  const gifMoves = useImagesMove();
  const gifPlayer = useMovingGif(gifMoves);
  const named =
    item.alt === "" ? t("media.open", { kind }) : t("media.open_described", { kind, description: item.alt });
  // Covered, nothing of the picture loads (neither the image nor a video's poster): its blurhash stands in for it.
  if (covered)
    return (
      <Box anchor clip shrink="block" className={s.cell()}>
        <Box
          as={<Blurhash hash={item.blurhash} />}
          display="block"
          full="both"
          shrink="block"
          className={s.picture()}
        />
      </Box>
    );
  const whole = kind === "video" && onOpen !== undefined && (
    <Pin as="span" end="media-badge" top="media-badge" className={s.corner()}>
      <MediaIconButton icon="whole" label={t("media.whole")} onPress={onOpen} />
    </Pin>
  );
  // Playing, a video keeps its description as its name, and still opens whole from its corner.
  if (kind === "video" && playing)
    return (
      <Box anchor clip shrink="block" className={s.cell()}>
        <Box
          as={
            <video
              ref={takeFocus}
              tabIndex={0}
              src={item.href}
              poster={posterOf(item)}
              aria-label={item.alt === "" ? undefined : item.alt}
              controls
              autoPlay
              playsInline
            />
          }
          display="block"
          full="both"
          shrink="block"
          className={s.player()}
        />
        {whole}
      </Box>
    );
  const picture =
    kind === "gifv" ? (
      <Box
        as={
          <video
            ref={gifPlayer}
            src={item.href}
            poster={posterOf(item)}
            aria-label={item.alt === "" ? undefined : item.alt}
            muted
            loop
            playsInline
            autoPlay={gifMoves}
          />
        }
        display="block"
        full="both"
        shrink="block"
        className={s.picture()}
      />
    ) : (
      // A video's first frame is not heard: the play button over it is named by its description.
      <Box
        as={stillOf({ src: item.src, alt: kind === "video" && item.src === "" ? "" : item.alt, video: frameOf(item) })}
        display="block"
        full="both"
        shrink="block"
        className={s.picture()}
      />
    );
  return (
    <Box anchor clip shrink="block" className={s.cell()}>
      {picture}
      {kind === "video" ? (
        <Pin
          as={
            <AriaButton
              aria-label={item.alt === "" ? t("media.play") : t("media.play_described", { description: item.alt })}
              onPress={() => {
                setPlaying(true);
              }}
              render={previewed}
            />
          }
          cover
          className={s.press()}
        />
      ) : (
        onOpen !== undefined && (
          <Pin as={<AriaButton aria-label={named} onPress={onOpen} render={previewed} />} cover className={s.press()} />
        )
      )}
      {kind === "video" && (
        <Row as={<Pin as="span" center aria-hidden="true" />} align="center" justify="center" className={s.play()}>
          <Icon name="play" place="action" />
        </Row>
      )}
      <Row
        as={<Pin as="span" insetInline="media-badge" bottom="media-badge" aria-hidden="true" />}
        align="end"
        gap="media"
        className={s.marks()}
      >
        {item.alt !== "" && <span className={s.mark()}>{t("media.alt")}</span>}
        {kind === "gifv" && <span className={s.mark()}>{t("media.gif")}</span>}
        {kind === "video" && item.duration !== undefined && (
          <Box as="span" push="end" className={`${s.mark()} tabular-nums`}>
            {playTime(item.duration)}
          </Box>
        )}
      </Row>
      {whole}
    </Box>
  );
}

/** An icon button over a picture: white on the badge's backing, whatever the scheme. */
function MediaIconButton({ icon, label, onPress }: { icon: "whole" | "hidden"; label: string; onPress: () => void }) {
  return (
    <Row as="span" className="[color-scheme:dark] [&>button]:text-on-media">
      <IconButton icon={icon} label={label} onPress={onPress} />
    </Row>
  );
}

/**
 * A quoted post's tile: a picture's still (its blurhash when sensitive), a sound's or a file's glyph, and over a video
 * or a GIF the mark of its kind, which is not heard: the still or the glyph is named by the kind and the description
 * instead (an image's by its description alone). It has no press of its own and is not positioned, its mark laid over
 * it in one cell, so that a link reaching over what holds it (a quoted post's time) takes the press on it.
 */
function PreviewTile({ item, sensitive, t }: { item: MediaItem; sensitive: boolean; t: T }) {
  const kind = kindOf(item);
  const s = tile();
  const named = kind === "video" || kind === "gifv" || kind === "audio";
  const alt = !named
    ? item.alt
    : item.alt === ""
      ? t("media.preview", { kind })
      : t("media.preview_described", { kind, description: item.alt });
  const still = sensitive ? (
    <Box as={<Blurhash hash={item.blurhash} />} display="block" className={s.picture()} />
  ) : (
    <Box as={stillOf({ src: item.src, alt, video: frameOf(item) })} display="block" className={s.picture()} />
  );
  return (
    <Layers as="span" clip rigid className={s.root()}>
      {isPicture(item) ? (
        still
      ) : (
        <Row
          as={kind === "audio" ? <span role="img" aria-label={alt} /> : "span"}
          full="both"
          align="center"
          justify="center"
          className={kind === "audio" ? undefined : "text-muted-text"}
        >
          {kind === "audio" ? (
            <Row as="span" align="center" justify="center" className={s.note()}>
              <Icon name="audio" place="action" />
            </Row>
          ) : (
            <Icon name="file" place="action" />
          )}
        </Row>
      )}
      {kind === "video" && (
        <Row as="span" full="both" align="center" justify="center" aria-hidden="true">
          <Row as="span" align="center" justify="center" className={s.play()}>
            <Icon name="play" place="caption" />
          </Row>
        </Row>
      )}
      {kind === "gifv" && (
        <Row as="span" full="both" align="end" aria-hidden="true" className={s.corner()}>
          <span className={s.mark()}>{t("media.gif")}</span>
        </Row>
      )}
    </Layers>
  );
}

/** The pictures' box at the full width, laid out by how many there are. */
function Pictures({
  items,
  covered,
  t,
  onOpen,
}: {
  items: readonly MediaItem[];
  covered: boolean;
  t: T;
  onOpen: ((index: number) => void) | undefined;
}) {
  const n = items.length;
  return (
    <PictureGrid count={n}>
      {items.map((m, i) => (
        <Cell
          key={m.id}
          item={m}
          covered={covered}
          t={t}
          onOpen={
            onOpen === undefined
              ? undefined
              : () => {
                  onOpen(i);
                }
          }
        />
      ))}
    </PictureGrid>
  );
}

/** What shows covered pictures from a press on them: the name of that press, and what it does. */
type Showing = { label: string; show: () => void };

/**
 * One picture as a small tile: its still, the press that opens the viewer at it (a video's too, which does not play
 * here), a video's play disc and its marks. Covered, its blurhash alone, and a press on it shows the pictures.
 */
function Tile({
  item,
  showing,
  t,
  onOpen,
}: {
  item: MediaItem;
  /** Given while the tile is covered. */
  showing: Showing | undefined;
  t: T;
  onOpen: (() => void) | undefined;
}) {
  const kind = kindOf(item);
  const s = small();
  const box = grid();
  const previewed = usePreviewed();
  if (showing !== undefined)
    return (
      <Box anchor clip className={s.root()}>
        <Box as={<Blurhash hash={item.blurhash} />} display="block" full="both" className={s.picture()} />
        <div className="contents" aria-hidden="true">
          <Pin
            as={
              <AriaButton
                aria-label={showing.label}
                excludeFromTabOrder
                preventFocusOnPress
                onPress={showing.show}
                render={previewed}
              />
            }
            cover
            className={veil}
          />
        </div>
      </Box>
    );
  const described = item.alt !== "";
  const length = kind === "video" ? item.duration : undefined;
  // A kind's mark: in a narrow column the tile has no room for a description's beside it.
  const kindMarked = kind === "gifv" || length !== undefined;
  const named =
    kind === "video"
      ? described
        ? t("media.whole_described", { description: item.alt })
        : t("media.whole")
      : described
        ? t("media.open_described", { kind, description: item.alt })
        : t("media.open", { kind });
  const alt = <span className={box.mark()}>{t("media.alt")}</span>;
  return (
    <Box anchor clip className={s.root()}>
      {/* A first frame is not heard: the press over it is named by the description. */}
      <Box
        as={stillOf({ src: item.src, alt: item.src === "" ? "" : item.alt, video: frameOf(item) })}
        display="block"
        full="both"
        className={s.picture()}
      />
      {onOpen !== undefined && (
        <Pin as={<AriaButton aria-label={named} onPress={onOpen} render={previewed} />} cover className={box.press()} />
      )}
      {(kind === "video" || described || kindMarked) && (
        <Column as={<Pin as="span" cover aria-hidden="true" />} className={s.marks()}>
          <Row as="span" grow align="center" justify="center">
            {kind === "video" && (
              <Row as="span" rigid align="center" justify="center" className={tile().play()}>
                <Icon name="play" place="caption" />
              </Row>
            )}
          </Row>
          {(described || kindMarked) && (
            <Row as="span" rigid align="end" gap="media" className={s.edge()}>
              {described && (kindMarked ? <RoomyOnly>{alt}</RoomyOnly> : alt)}
              {kind === "gifv" && <span className={box.mark()}>{t("media.gif")}</span>}
              {length !== undefined && (
                <Box as="span" push="end" className={`${box.mark()} tabular-nums`}>
                  {playTime(length)}
                </Box>
              )}
            </Row>
          )}
        </Column>
      )}
    </Box>
  );
}

/** The pictures as small tiles in one row, in the post's order. */
function Tiles({
  items,
  showing,
  t,
  onOpen,
}: {
  items: readonly MediaItem[];
  showing: Showing | undefined;
  t: T;
  onOpen: ((index: number) => void) | undefined;
}) {
  return (
    <TileRow>
      {items.map((m, i) => (
        <Tile
          key={m.id}
          item={m}
          showing={showing}
          t={t}
          onOpen={
            onOpen === undefined
              ? undefined
              : () => {
                  onOpen(i);
                }
          }
        />
      ))}
    </TileRow>
  );
}

const SEEK_PLACE = {
  // Past each end by half the thumb a browser gives the input, so that a press puts the drawn thumb under the pointer;
  // a finger's target tall on a touch screen.
  input: [
    "absolute -inset-x-media-seek-reach top-1/2 m-0 h-control-timeline w-auto -translate-y-1/2",
    "pointer-coarse:h-icon-button-touch",
  ].join(" "),
  // Its middle at the end of the played part, on the side the reading direction gives.
  thumb: [
    "pointer-events-none absolute inset-y-0 my-auto -ms-media-thumb-half size-media-thumb",
    "start-[calc(var(--media-played)*100%)]",
  ].join(" "),
} as const;

/** The input that moves a sound's position, over its bar. */
function SeekInput({ className, ...rest }: ComponentProps<"input"> & { className: string }) {
  return <input {...rest} type="range" className={`${className} ${SEEK_PLACE.input}`} />;
}

/** The thumb of a sound's bar, at `share` of it (0 to 1). */
function SeekThumb({ className, share }: { className: string; share: number }) {
  return (
    <span
      className={`${className} ${SEEK_PLACE.thumb}`}
      style={{ "--media-played": share } as CSSProperties}
      aria-hidden="true"
    />
  );
}

/**
 * A sound: a play button, its description (or its kind) over its position and its length. The position is a slider,
 * before the sound plays too; where it cannot move (a length nobody knows yet, a source the browser cannot seek), the
 * bar shows it alone, without a thumb.
 */
export function AudioRow({ item, locale }: { item: MediaItem; locale?: string | undefined }) {
  const { lang, direction } = useReader(locale);
  const { t } = stringsIn(lang);
  const s = audio();
  const ref = useRef<HTMLAudioElement>(null);
  const [playing, setPlaying] = useState(false);
  const [at, setAt] = useState(0);
  // What the file itself says once it loads, over what the server recorded.
  const [loaded, setLoaded] = useState<number>();
  const [fixed, setFixed] = useState(false);
  const length = loaded ?? item.duration ?? 0;
  const share = length > 0 ? Math.min(1, at / length) : 0;
  const seeks = length > 0 && !fixed;
  const measure = (el: HTMLAudioElement) => {
    // Until its metadata is here (HAVE_NOTHING, 0), a source says nothing of where it can be sought.
    if (el.readyState === 0) return;
    if (Number.isFinite(el.duration) && el.duration > 0) setLoaded(el.duration);
    // A source served without ranges can be sought to its start alone.
    const { seekable } = el;
    setFixed(seekable.length === 0 || seekable.end(seekable.length - 1) <= 0);
  };
  return (
    <Row align="center" gap="entry-caption" className={s.root()} dir={direction}>
      {/* One button whose name says what it does now: Play, or Pause while it plays; no toggle state besides. */}
      <IconButton
        icon={playing ? "pause" : "play"}
        label={t(playing ? "media.audio_pause" : "media.audio_play")}
        onPress={() => {
          const el = ref.current;
          if (el === null) return;
          if (el.paused) void el.play();
          else el.pause();
        }}
      />
      <Stack grow gap="hair">
        <Box as="span" lines={1} className={s.name()}>
          {item.alt === "" ? t("media.audio") : item.alt}
        </Box>
        <Row as="span" align="center" gap="entry-caption" className={s.meta()}>
          <Icon name="audio" place="caption" />
          <Row as="span" anchor grow align="center">
            <Box as="span" display="block" full clip className={s.track()} aria-hidden="true">
              <Box as="span" display="block" full="block" share={share} className={s.done()} />
            </Box>
            <SeekInput
              className={s.seek()}
              aria-label={t("media.audio_position")}
              aria-valuetext={t("media.audio_time", { at: playTime(at), length: playTime(length) })}
              min={0}
              max={length > 0 ? length : 1}
              step="any"
              value={Math.min(at, length)}
              disabled={!seeks}
              onChange={(e) => {
                const to = e.currentTarget.valueAsNumber;
                // Before the sound loads, the browser keeps it as where playing starts.
                if (ref.current !== null) ref.current.currentTime = to;
                setAt(to);
              }}
            />
            {seeks && <SeekThumb className={s.thumb()} share={share} />}
          </Row>
          <span aria-hidden="true">
            {playTime(at)} / {playTime(length)}
          </span>
        </Row>
      </Stack>
      <audio
        ref={ref}
        src={item.href}
        preload="none"
        onPlay={() => {
          setPlaying(true);
        }}
        onPause={() => {
          setPlaying(false);
        }}
        onLoadedMetadata={(e) => {
          measure(e.currentTarget);
        }}
        onDurationChange={(e) => {
          measure(e.currentTarget);
        }}
        onProgress={(e) => {
          measure(e.currentTarget);
        }}
        onTimeUpdate={(e) => {
          setAt(e.currentTarget.currentTime);
        }}
      />
    </Row>
  );
}

/** The name of the file at `url`: its path's last segment, decoded; empty when it has none. */
function fileName(url: URL): string {
  const last = url.pathname.split("/").findLast((segment) => segment !== "") ?? "";
  try {
    return decodeURIComponent(last);
  } catch {
    return last;
  }
}

/** A file of a kind the client cannot show: a link to it, by its description or else its file's name, with its host. */
export function FileLink({ item, locale }: { item: MediaItem; locale?: string | undefined }) {
  const { lang, direction } = useReader(locale);
  const { t } = stringsIn(lang);
  let host = "";
  let name = "";
  try {
    const url = new URL(item.href ?? item.src);
    host = url.host;
    name = fileName(url);
  } catch {
    host = "";
  }
  const title = [item.alt, name].find((text) => text !== "") ?? t("media.file");
  return (
    <Row
      as={<a dir={direction} href={item.href ?? item.src} target="_blank" rel="noopener noreferrer" />}
      align="center"
      gap="entry-caption"
      className={file()}
    >
      <Row as="span" rigid className="text-muted-text">
        <Icon name="file" place="action" />
      </Row>
      <Stack as="span" grow>
        <Box as="span" lines={1}>
          {title}
        </Box>
        {host !== "" && (
          <Box as="bdi" dir="ltr" lines={1} className="text-caption text-muted-text">
            {host}
          </Box>
        )}
      </Stack>
      <Row as="span" rigid className="text-muted-text">
        <Icon name="open" place="caption" />
      </Row>
      <span className="sr-only"> {t("media.new_tab")}</span>
    </Row>
  );
}

/**
 * What sensitive media is, by its kind and count: "4 sensitive images", "Sensitive video", "3 sensitive attachments"
 * for several kinds. A link card's image is one image.
 */
export function sensitiveLabel(items: readonly Pick<MediaItem, "kind">[], t: T): string {
  const kinds = new Set(items.map((m) => m.kind ?? "image"));
  const count = items.length;
  if (kinds.size !== 1) return t("media.sensitive_mixed", { count });
  const [kind = "image"] = kinds;
  const ids = {
    image: "media.sensitive_image",
    gifv: "media.sensitive_gif",
    video: "media.sensitive_video",
    audio: "media.sensitive_audio",
    unknown: "media.sensitive_file",
  } as const;
  return t(ids[kind], { count });
}

export type SensitiveLineProps = {
  /** What is covered (`sensitiveLabel`). */
  label: string;
  shown: boolean;
  onToggle: () => void;
  /** The id of what it covers, which it controls. */
  controls?: string | undefined;
  /**
   * Show follows the words directly, in place of standing at the line's end: over what ends short of the line's width
   * (a post's small tiles).
   */
  close?: boolean | undefined;
  /** The reader's locale, for Show and Hide; the I18nProvider's by default. */
  locale?: string | undefined;
};

/**
 * The line above sensitive media: the cover's glyph, what it covers, then Show, or Hide once shown, in the same place
 * and words in both states: the quiet button a content warning's Show is (disclosure.tsx), described by what it covers.
 * Show stands at the line's end, or, `close`, directly after the words.
 */
export function SensitiveLine({ label, shown, onToggle, controls, close = false, locale }: SensitiveLineProps) {
  const { lang, direction } = useReader(locale);
  const { t } = stringsIn(lang);
  const labelId = useId();
  const s = line();
  return (
    <Row full align="start" gap="entry-caption" className={s.root()} dir={direction}>
      <Row as="span" rigid align="center" className={s.glyph()}>
        <Icon name="hidden" place="caption" />
      </Row>
      <Box as="span" grow={!close} id={labelId} className={s.text()}>
        {label}
      </Box>
      <Button
        kind="quiet"
        size="timeline"
        aria-expanded={shown}
        aria-describedby={labelId}
        {...(controls === undefined ? {} : { "aria-controls": controls })}
        onPress={onToggle}
      >
        <span lang={lang}>{t(shown ? "media.hide" : "media.show")}</span>
      </Button>
    </Row>
  );
}

export type MediaGridProps = {
  items: readonly MediaItem[];
  /** At the full width (a post's), or as small previews (a quoted post's). */
  size?: "full" | "preview";
  /**
   * How large the pictures at the full width are drawn: `large`, in one box as wide as the post, or `small`, a tile
   * each in a row; the reader's choice on this device when not said (picture-size.tsx).
   */
  pictureSize?: PictureSize | undefined;
  /** Covered until the reader shows it. */
  sensitive?: boolean | undefined;
  /** Sensitive media is shown at first; covered by default. */
  defaultShown?: boolean | undefined;
  /** Whether sensitive media is shown, when its holder keeps that (with `onShownChange`); its own to keep without. */
  shown?: boolean | undefined;
  /** What the reader asks for: to show the sensitive media, or to cover it. */
  onShownChange?: ((shown: boolean) => void) | undefined;
  /** Opens the viewer at the picture of this index among the pictures (images, GIFs and videos). */
  onOpen?: ((index: number) => void) | undefined;
  /** The reader's locale, for the marks and the cover; the I18nProvider's by default. */
  locale?: string | undefined;
};

export function MediaGrid({
  items,
  size = "full",
  pictureSize,
  sensitive = false,
  defaultShown = false,
  shown: held,
  onShownChange,
  onOpen,
  locale,
}: MediaGridProps) {
  const { lang, direction } = useReader(locale);
  const { t } = stringsIn(lang);
  const [own, setOwn] = useState(defaultShown);
  const shown = held ?? own;
  const setShown = (next: boolean) => {
    setOwn(next);
    onShownChange?.(next);
  };
  const covers = useId();
  const previewed = usePreviewed();
  const chosen = usePictureSize();
  if (items.length === 0) return null;
  const pictures = items.filter(isPicture);
  // The pictures as small tiles, where the reader chose them small.
  const tiled = (pictureSize ?? chosen) === "small" && pictures.length > 0;
  const sounds = items.filter((m) => kindOf(m) === "audio");
  const files = items.filter((m) => kindOf(m) === "unknown");
  const covered = sensitive && !shown;
  if (size === "preview") {
    // A preview never shows sensitive media: its blurhash stands in for it, and nothing of it loads.
    return (
      <Row wrap gap="media">
        {items.map((m) => (
          <PreviewTile key={m.id} item={m} sensitive={sensitive} t={t} />
        ))}
      </Row>
    );
  }
  const pictureBox = (hidden: boolean) =>
    pictures.length > 0 && <Pictures items={pictures} covered={hidden} t={t} onOpen={onOpen} />;
  const tiles = (showing: Showing | undefined) => <Tiles items={pictures} showing={showing} t={t} onOpen={onOpen} />;
  const rest = (
    <>
      {sounds.map((m) => (
        <AudioRow key={m.id} item={m} locale={locale} />
      ))}
      {files.map((m) => (
        <FileLink key={m.id} item={m} locale={locale} />
      ))}
    </>
  );
  if (!sensitive)
    return (
      <Stack gap="media" dir={direction}>
        {tiled ? tiles(undefined) : pictureBox(false)}
        {rest}
      </Stack>
    );
  // Sensitive: the line above, the pictures blurred and the sounds and files folded until shown.
  const label = sensitiveLabel(items, t);
  const showing: Showing = {
    label: `${label} · ${t("media.show")}`,
    show: () => {
      setShown(true);
    },
  };
  return (
    <Stack gap="media" dir={direction}>
      <SensitiveLine
        label={label}
        shown={shown}
        controls={covers}
        close={tiled}
        locale={locale}
        onToggle={() => {
          setShown(!shown);
        }}
      />
      <Stack id={covers} gap="media">
        {tiled && tiles(covered ? showing : undefined)}
        {!tiled && pictures.length > 0 && (
          <Box anchor>
            {pictureBox(covered)}
            {covered && (
              <div className="contents" aria-hidden="true">
                <Pin
                  as={
                    <AriaButton
                      aria-label={showing.label}
                      excludeFromTabOrder
                      preventFocusOnPress
                      onPress={showing.show}
                      render={previewed}
                    />
                  }
                  cover
                  className={veil}
                />
              </div>
            )}
          </Box>
        )}
        {!covered && rest}
      </Stack>
    </Stack>
  );
}
