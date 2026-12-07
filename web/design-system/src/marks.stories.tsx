// SPDX-License-Identifier: AGPL-3.0-only

// Combining marks in what people write, in a timeline: a post whose body and display name stack dozens of marks on
// each letter, between posts it must not paint over, and a post in scripts whose marks stack by right (Vietnamese,
// Thai, Devanagari, Tibetan, Arabic with its harakat) in its body and its name, which must show uncut.

import type { Decorator, Meta, StoryObj } from "@storybook/react-vite";
import { Avatar } from "./avatar";
import { ContentBody } from "./content";
import { ActionRow, Byline, Entry, Stamp } from "./entry";
import { Feed, FeedItem } from "./feed";
import { IconButton } from "./icon-button";
import { ago } from "./samples";

/** A mark that stacks above its letter (U+0346, bridge above) and one that stacks below it (U+0316, grave below). */
const above = "\u0346";
const below = "\u0316";

/** Each letter of `text` followed by `count` combining marks above it and as many below. */
function stacked(text: string, count: number): string {
  return Array.from(text, (letter) =>
    letter === " " ? letter : letter + above.repeat(count) + below.repeat(count),
  ).join("");
}

const nothing = () => undefined;

/** The side margin of the app's column, which an entry's surface reaches into. */
const column: Decorator = (Story) => (
  <div style={{ padding: "1rem" }}>
    <Story />
  </div>
);

const meta = { title: "Stacked marks", parameters: { layout: "fullscreen" }, decorators: [column] } satisfies Meta;
export default meta;

type Post = { id: string; name: string; handle: string; lang?: string; body: string[] };

const posts: Post[] = [
  {
    id: "marks-before",
    name: "Sam",
    handle: "@sam@my.example",
    lang: "en",
    body: ["The bakery on the corner opens at seven again, the rye is back."],
  },
  {
    id: "marks-heavy",
    name: stacked("Zed", 60),
    handle: "@zed@my.example",
    lang: "en",
    body: [stacked("It comes", 60), `${stacked("from below", 40)} and the rest of the line is ordinary text.`],
  },
  {
    id: "marks-scripts",
    name: "Nguyễn Thị Ẩn Ỗ ปู่ชื่น क्षत्रि بِسْمِ",
    handle: "@an@my.example",
    body: [
      "Tiếng Việt: Ở đây những người ẩn dật thưởng thức trà.",
      "ไทย: ปู่ชื่นชมน้ำค้างที่ใบไม้ ผู้ใหญ่ฟั่นเชือก",
      "हिन्दी: क्षत्रिय स्त्री ने द्वार पर ह्रस्व स्वर लिखा।",
      "བོད་ཡིག: བསྒྲུབས་པ་ བརྙན་ ཀྵྐྑྒྷ་ སྐྱེས་",
      "العربية: بِسْمِ ٱللَّٰهِ ٱلرَّحْمَٰنِ ٱلرَّحِيمِ",
    ],
  },
  {
    id: "marks-after",
    name: "Mika",
    handle: "@mika@my.example",
    lang: "en",
    body: ["Same here, the fog lifted by noon and the ridge was clear."],
  },
];

/**
 * A timeline of four posts: the second stacks sixty marks on each letter of its display name and its first line, and
 * forty on its second, between two plain posts; the third is in scripts whose marks stack by right.
 */
export const Timeline: StoryObj = {
  render: () => (
    <Feed label="Home" count={posts.length} more={false} busy={false}>
      {posts.map((post, i) => (
        <FeedItem key={post.id} id={post.id} position={i + 1}>
          <Entry labelledBy={`${post.id}-name`} lang={post.lang}>
            <Byline
              avatar={<Avatar name={post.handle} size="post" decorative />}
              name={post.name}
              nameId={`${post.id}-name`}
              handle={post.handle}
              href={`/${post.handle}`}
              end={<Stamp glyph={{ icon: "public", label: "Public" }} date={ago(3_600_000 * (i + 1))} />}
            />
            <ContentBody lang={post.lang}>
              {post.body.map((line) => (
                <p key={line} dir="auto">
                  {line}
                </p>
              ))}
            </ContentBody>
            <ActionRow end={<IconButton icon="more" label="More" onPress={nothing} />}>
              <IconButton icon="reply" label="Reply" count={2} onPress={nothing} />
              <IconButton icon="boost" label="Boost" onPress={nothing} />
              <IconButton icon="favourite" label="Favourite" count={5} onPress={nothing} />
            </ActionRow>
          </Entry>
        </FeedItem>
      ))}
    </Feed>
  ),
};
