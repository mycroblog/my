# Requesting custom emoji

Custom emoji are the server's own pictures, written `:shortcode:` in posts, profiles, and reactions (see
[Posting](posting.md#after-posting) for using them). On some servers you can ask for new ones, and an administrator
approves or rejects each request.

## Who can request

You can request custom emoji when your role has the permission to, which an administrator can give you or a supporter
plan can (see [Supporting your server](supporters.md#what-a-plan-gives)). "Custom emoji" then appears under "General" in
the settings. Administrators who manage the server's emoji add them directly and do not see it.

## Sending a request

In "Custom emoji", choose "Request an emoji", then fill in "New emoji":

- **Shortcode**: 2 to 30 letters (A to Z, a to z), digits and `_`, without the colons. Case matters, and it cannot be
  changed later. A shortcode is refused when an emoji of this server has it or someone already asked for it.
- **Image**: a PNG, GIF, or WebP, no more than 1,024 pixels on its longer side. The server sets how large the file may
  be. Small files reach more servers, since some do not fetch emoji over 100 KiB. An animated PNG becomes a still image.

Choose "Send request". Nobody sees the emoji until it is approved, and until then its shortcode is kept for you.

## The monthly limit

When your permission comes from a supporter plan, the plan sets how many emoji you can ask for each month. "This month"
in "Custom emoji" says how many you asked for out of your limit, how many of them wait for a decision, and the day the
count starts again. Without such a limit it says "There is no monthly limit for you."

The count holds the requests you sent this month that wait or were approved. Rejected and withdrawn requests give their
place back; deleting an emoji does not. A request counts in the month you sent it, even when it is approved in the next.
The count starts again at 00:00 UTC on the first day of each month, which the page shows as a date in your time zone.
Once you reach the limit, "Request an emoji" gives way to "You asked for every emoji you may this month. You can ask
again from …".

## Following your requests

"Your requests" lists your requests, newest first, each with the day you asked and where it stands:

- "Waiting for a decision": "Withdraw" takes it back and frees its shortcode. If an administrator decided it meanwhile,
  it is not withdrawn.
- "Approved": the emoji is now one of the server's, and everyone can use it.
- "Not approved": with "Reason: …" when the administrator wrote one. Its shortcode is free again.
- "Withdrawn": you took it back.
- "No longer valid: the emoji was deleted": a request for a new image of an emoji that was deleted meanwhile. Apps can
  ask for a new image of one of your emoji; the settings do not offer it, and it does not count toward your limit.

When an administrator approves or rejects a request, you are notified ("The administrators of … reviewed your custom
emoji request").

## Your emoji

"Your emoji" lists the emoji you made. Choose one to change how the picker offers it:

- **Category**: the group the picker shows it in, up to 64 characters, or empty for none.
- **Aliases**: other names the picker finds it by, separated by spaces, up to 10, each 2 to 30 letters, digits and `_`.
- **Offer it in the picker**: "Off" leaves it out of the picker, but writing its `:shortcode:` still shows it.

Choose "Save". The shortcode and the image do not change here.

"Delete the emoji" deletes it for good, after asking: posts and profiles that used it show its `:shortcode:` as text,
and the request it took this month does not come back.

An administrator can disable one of your emoji; it then says "Disabled", and its `:shortcode:` stays text everywhere.
Administrators can also change or delete any emoji. You can change your emoji only while you can request emoji; when
you lose that permission, for example when your plan ends, your emoji stay.
