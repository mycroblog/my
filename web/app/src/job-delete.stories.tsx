// SPDX-License-Identifier: AGPL-3.0-only

// The questions before failed jobs are deleted (ADR-0004 §8) of @my/app-features, open in the flow of the page: of one
// job, of every failed job, of the failed jobs of one type, and while they are deleted. What a press does is the route
// tests'.

import { ClearJobsConfirm, DeleteJobConfirm } from "@my/app-features";
import type { Meta, StoryObj } from "@storybook/react-vite";

const none = () => undefined;

const meta = {
  title: "Operations/Delete failed jobs",
  parameters: { layout: "centered" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** One failed job. */
export const One: Story = {
  render: () => (
    <DeleteJobConfirm type="notification.email" busy={false} layer={false} onCancel={none} onConfirm={none} />
  ),
};
/** The failed jobs of every type. */
export const All: Story = {
  render: () => (
    <ClearJobsConfirm type={undefined} deleted={undefined} layer={false} onCancel={none} onConfirm={none} />
  ),
};
/** The failed jobs of one type, a long name. */
export const OfType: Story = {
  render: () => (
    <ClearJobsConfirm
      type="notification.post_subscribers"
      deleted={undefined}
      layer={false}
      onCancel={none}
      onConfirm={none}
    />
  ),
};
/** While they are deleted: how many are gone, and nothing to press. */
export const Deleting: Story = {
  render: () => <ClearJobsConfirm type={undefined} deleted={2000} layer={false} onCancel={none} onConfirm={none} />,
};
