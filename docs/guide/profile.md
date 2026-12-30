# Your profile

Your profile is the page of your account that everyone sees, also people who are not signed in. "Profile and privacy" in the
settings shows it small, with what you choose about it: how it looks, who may follow you, and how your account is
found.

## Editing your profile

"Edit profile", on your own profile or under "Profile and privacy" in the settings, opens the form. "Save" saves all of it at once,
and other servers that know your account get the change. If you leave with changes you have not saved, the form asks
"Leave without saving?".

- **"Images"**: the "Header image", a wide strip three times as wide as it is high, and the "Avatar", shown in a circle.
  "Choose an image" picks one from your device, which shows at once as it will look; "Replace" and "Remove" change it.
  The image is uploaded when you save. The avatar is cropped to a square.
- **"Name and bio"**: the "Display name", up to 30 characters on one line, and the "Bio", up to 500 characters. Links,
  mentions, and hashtags in the bio become links, as in a post.
- **"Fields"**: up to four pairs of a "Label" and its "Content", such as a website or your pronouns, each up to 255
  characters. "Add a field" adds one, and the remove button beside a pair removes it. A web address in the content
  becomes a link.
- **"Author credit"**: the websites whose pages may name you as their author in link previews, here and on other servers
  that support it. Write one domain per line under "Websites", up to 100; a domain includes its subdomains, and a web
  address is shortened to its domain. The page must name you too, with
  `<meta name="fediverse:creator" content="@you@example.com">`, your own handle in place of `@you@example.com`.
  The list is public, and previews that were already made change only when the server reads the page again.

This server's custom emoji work in the display name, the bio, and the fields. If the server refuses a change, the form
says why next to what it refused, and nothing is saved.

## Verifying a link

When a field's content is one web address and the page there links back to your profile, the profile says "Links back to
this profile" under the link. It shows that whoever controls the page names your profile as theirs, not who they are.

1. Put a link to your profile on the page, with `rel="me"`: `<a rel="me" href="https://example.com/@you">My profile</a>`,
   with the address of your own profile. `<link rel="me" href="...">` in the page's head works too.
2. Enter the page's address, starting with `https://`, alone in the content of a field, and save. If it was there
   already, save your profile again.

The server reads the page soon after you save, and again about once a week. The mark goes when the page no longer links
back. Links on the profiles of other servers' accounts are not checked here.

Your own profile links to the pages in your fields with `rel="me"` too, so other servers, such as Mastodon, can verify a
link to your profile on theirs.

## What your profile shows

The top of a profile shows the header image, the avatar, the display name, and the handle; the lock that means
"Follow requests need approval"; "Bot" for an account marked as a bot; the badges the account shows; the bio and the
fields; when the account joined ("Joined ..."); and how many accounts it follows and how many follow it ("Following",
"Followers"), each opening its list. Under them come the voice chat room where the account speaks, if one is open, the
next three events it organizes ("Upcoming events"), and its "Featured hashtags".

Its posts are under five tabs: "Posts", "Posts and replies", "Media", "Links", and "Articles". "Links" lists the posts
that link to a web page. The first two start with the posts pinned to the profile, marked "Pinned".

"More", at the end of the profile's head, starts with "Share", which hands the profile to another app through your
device's share sheet, or copies its link where the device has none.

## Pinning posts

To pin one of your posts to your profile, choose "Pin to profile" under "More" on it; "Unpin from profile" there takes
the pin back. You can pin up to five posts: to pin another, unpin one first. "Direct" posts cannot be pinned.

## Featuring hashtags

"Featured hashtags", under "Profile and privacy" in the settings, puts up to ten hashtags on your profile, each with how many of
your posts carry it: see [Featured hashtags](following.md#featured-hashtags).

## Marking the account as a bot

Turn on "Mark this account as a bot", under "Your profile" in the "Profile and privacy" settings, for an account that a program
posts from. "Bot" then shows beside its name.

## Showing your badges

The moderators of a server can give an account badges. "Badges", under "Profile and privacy" in the settings, lists yours, when you
have any, with a switch each ("Show ..."): a badge shows beside your handle on your profile while it is on.

## Approving who follows you

Turn on "Require approval to follow you", under "Following and followers", and people ask to follow you instead of
following you at once: you approve or decline each request (see [Following](following.md#following)). Turning it off
does not approve the requests that are already waiting.

"Who can see your following and followers lists", in the same section, is explained in
[Following](following.md#following).

## Choosing how your account is found

The section "How your account is found" holds four switches:

- **"Appear in suggestions and in search by name"**: when on, the server may suggest your account to others, and search
  finds it by its name. When off, it is left out of suggestions, and only the people who follow you find it by name
  ([Searching for people](search.md#searching-for-people)).
- **"Include your profile and public posts in search"**: when on, search engines may list your profile and your public
  posts, and this server's search of posts, where it has one, may show your posts. Some servers tell search engines not
  to list any account; your choice still decides this server's search of posts, and it is sent to other servers, which
  may use it for their own search.
- **"Refuse AI training and use"**: when on, your pages on this server tell AI crawlers not to train on them or use
  them. Other servers and your media files do not carry this. A server that already refuses AI training for every
  account says so, and the switch then adds use by AI search and assistants; a server that refuses both for every
  account shows the switch on, and it cannot be changed.
- **"Offer an Atom feed of your public posts"**: see
  [Following in a feed reader](following.md#following-in-a-feed-reader).

Each switch is saved as soon as you change it, as are the featured hashtags and the badges.
