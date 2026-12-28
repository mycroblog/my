// SPDX-License-Identifier: AGPL-3.0-only

// The tooltip that names what is shown as an icon alone: at the edges of the viewport, where it stays whole (an icon
// button in each corner, one with a long name, one that opens a menu, and a mark that is no control); and open at rest.

import type { Meta, StoryObj } from "@storybook/react-vite";
import { IconButton } from "./icon-button";
import { MenuButton, MenuGroup, MenuItem } from "./menu";
import { Preview } from "./preview";
import { NamedGlyph } from "./tooltip";

const meta = { title: "Tooltip", parameters: { layout: "fullscreen" } } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Hover an icon, or focus it with Tab: its name shows over it, or under it where there is no room above. */
export const Edges: Story = {
  render: () => (
    <div className="box-border flex h-dvh flex-col justify-between bg-surface p-shell-edge font-sans text-text">
      <div className="flex justify-between">
        <IconButton icon="back" label="Back to the timeline" />
        <IconButton icon="close" label="Close the conversation" />
      </div>
      <div className="flex items-center justify-between">
        <NamedGlyph icon="public" label="Public, on this server and others" />
        <MenuButton icon="more" label="More for this post" align="end">
          <MenuGroup>
            <MenuItem id="copy" icon="link">
              Copy link
            </MenuItem>
          </MenuGroup>
        </MenuButton>
        <IconButton icon="bookmark" label="Bookmark, and find it again among everything you have kept on this server" />
      </div>
      <div className="flex justify-between">
        <IconButton icon="reply" label="Reply to everyone" count={12} />
        <IconButton icon="favourite" label="Add to favourites" count={12_840} />
      </div>
    </div>
  ),
};

/** Open at rest: a control's, and a mark's. Tagged `themes`: the check of every story shows it in dark too. */
export const Open: Story = {
  tags: ["themes"],
  render: () => (
    <div className="flex justify-around bg-surface px-shell-edge py-[4rem] font-sans text-text">
      <Preview state="hover">
        <IconButton icon="boost" label="Boost" count={3} />
        <NamedGlyph icon="public" label="Public" />
      </Preview>
    </div>
  ),
};
