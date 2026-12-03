// SPDX-License-Identifier: AGPL-3.0-only

// How long to mute an account, in the reader's language (the toolbar's locale): the submenu a profile's or a post's
// more menu opens from Mute, in the menu's place under its head with back (a sheet on a phone, a popover from
// `tablet`), the lengths under the handle of the account it mutes: until unmuted first, then 1 hour, 1 day, 7 days and
// 30 days. Choosing one closes the menu; its button opens it again.

import { MenuButton } from "@my/design-system";
import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { MuteDurationItems, useMuteForTitle } from "./mute-duration";

const rem = (px: number) => `${px / rootPx}rem`;

/** The submenu open at first, at the end of a row as a more menu is. */
function Open() {
  const [open, setOpen] = useState(true);
  const title = useMuteForTitle();
  return (
    <div style={{ display: "flex", justifyContent: "flex-end", maxWidth: rem(600), padding: rem(16) }}>
      <MenuButton icon="more" label={title} open={open} onOpenChange={setOpen} sub={{ title, onBack: () => undefined }}>
        <MuteDurationItems
          title="@lena@toot.example.eu"
          onChoose={() => {
            setOpen(false);
          }}
        />
      </MenuButton>
    </div>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Mute duration", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

export const MenuOpen: Story = { render: () => <Open /> };
