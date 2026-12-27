// SPDX-License-Identifier: AGPL-3.0-only

// The confirmation before blocking an account (block-confirm.tsx), in the flow of the page as the modal would place
// it, in the reader's language (the toolbar's locale): an account of this server, whose events and the reader's each
// lose the other; one of another server, which answers none; and one with a handle too long for a line.

import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { BlockConfirm } from "./block-confirm";

const none = () => undefined;

function Specimen({ handle, local }: { handle: string; local: boolean }) {
  return (
    <div style={{ maxWidth: `${600 / rootPx}rem` }}>
      <BlockConfirm handle={handle} local={local} onCancel={none} onConfirm={none} layer={false} />
    </div>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Block confirmation", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

export const Local: Story = { render: () => <Specimen handle="@sam" local /> };
export const Remote: Story = { render: () => <Specimen handle="@sora@photos.example" local={false} /> };
export const LongHandle: Story = {
  render: () => <Specimen handle="@alexandria_montgomery_whitfield" local />,
};
