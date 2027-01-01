# Following people and reading timelines

## Finding people

"Search" finds people by name or handle, on this server and on others ([Search](search.md)).

The server also suggests people of this server to follow, under "Suggested for you": on your home timeline while you
follow no one, and on "Search" before you type. "Find more people" lists them all. The suggestions are the accounts the
server's operators chose, then accounts that posted recently, leaving out those you follow and those that turned off
"Appear in suggestions and in search by name". A server of one person suggests no one.

On a profile of an account on another server, the page shows only the posts this server has received and links to the
original profile ("See on ...").

## Following

A profile has the button "Follow". Depending on the account it says something else:

| Button | Meaning |
| --- | --- |
| Follow | You follow at once. |
| Request to follow | The account approves its followers ("Follow requests need approval"). The button then reads "Requested", and "Withdraw request" takes it back. |
| Follow back | The account follows you. |
| Following | You follow it. Choosing it asks "Unfollow ...?". |

When you follow an account on another server, the profile says "Waiting for ... to accept your follow request" until that
server answers. Some servers do not follow accounts of other servers; the profile then says so.

On another server's page, the buttons that follow an account or reply to a post can bring you to this server: enter your
handle (`@username@server`) where that page asks for it. This server then opens "Open from another server", after you
sign in, with the address of the account or the post. "Show the account" opens its profile here, where "Follow"
follows it; "Reply to the post" opens the post here with a reply to it started. Nothing is looked up until you press the
button.

After you follow an account, the bell "Notify me of new posts" notifies you of each of its new posts.

When you approve your followers, people who want to follow you send a request. The row "N follow requests" above your
notifications opens them, and you "Approve" or "Decline" each one. Your followers and the accounts you follow are on the
profile page, which shows how many there are.

"Who can see your following and followers lists" under "Profile and privacy" in the settings decides who can open those two
lists: "Anyone" (the default), "Followers" (people on this server whose follow you accepted), or "Only you". You
always see both lists, and everyone still sees how many there are. Other servers get only the numbers unless you
choose "Anyone". A list you cannot open says so in place of the accounts.

## Timelines

| Timeline | What it shows |
| --- | --- |
| Home | Your posts, and the posts and boosts of the people you follow. It also shows posts for neighbors by the people you follow, and the public posts and posts for neighbors of the hashtags you follow, from people you do not follow. New posts show at the top as they arrive. While you read further down, the "new posts" button over the timeline counts the ones that came in above you. If you turn off "Show new posts as they arrive" (under "Timelines" in the "Display and posting" settings), new posts wait until you press that button. |
| Local | The public posts, and the posts for neighbors, of the accounts of this server. |
| Federated | The public posts of the accounts of this server and of the accounts of other servers that this server knows. Posts for neighbors and "Quiet public" posts are not on it. |

The Local and Federated timelines are for everyone who uses the server, whether you follow them or not. A server's
operators can turn either one off, or show it only to people who are signed in; the page then says so.
"Languages to show", under "Timelines" in the "Display and posting" settings, limits every timeline to the languages
you choose; posts with no language set still show.

Replies show only where you can follow the conversation. Home and your lists show a reply when it answers you, someone
you follow, or its author's own post; the Local and Federated timelines show a reply only when it continues its
author's own thread. Open a post to see all its replies; hashtag pages and profiles show replies too.

A hashtag page (for example `#cats`) shows the public posts and the posts for neighbors with that tag. "Share", under
"More" in its head, hands the page to another app, as on a post or a profile.

## Following hashtags

A hashtag page has the button "Follow" when you are signed in. After you follow a hashtag, your home timeline also shows
the public posts and the posts for neighbors with it from people you do not follow, the next time you open it.
Such a post says "Followed hashtag #cats" above it, and the hashtag leads to its page, where "Following" unfollows it.
Replies come too; boosts do not, and neither do posts of people you block or mute, or of accounts and servers that
the server keeps off its public timelines. Home shows only the posts this server already has: following a hashtag does
not fetch posts from other servers.

You can follow up to 100 hashtags. "Followed hashtags", under "Blocks, mutes, and hashtags" in the settings, lists them,
the latest first, and lets you "Unfollow" them.

## Featured hashtags

A profile can feature up to ten hashtags, in the order its owner chose, each with how many of the owner's "Public" and
"Quiet public" posts carry it and when the last one did. Choose yours in "Featured hashtags" under "Profile and privacy" in the
settings: type a hashtag and press Enter to add it after the others, and press the × on one to remove it; each change is
saved at once. A hashtag you have not used yet can be featured too. Other servers that show your profile get the same list.
On a profile of another server, the counts are of the posts this server has received, so they may be lower than on
that server.

A featured hashtag opens that person's posts with the hashtag, newest first, that you may see on their profile
("Posts of Alice with #cats"); boosts are not listed. "All posts with #cats" opens the page of the hashtag with
everyone's posts.

## Private notes

On another person's profile, "Add a note only you can see" keeps a note on that account, up to 2,000 characters: how
you met, what they like. The account is not told, and the note does not leave this server. Press the note to edit it;
saving it empty removes it. The archive of "Export", under "Account and data" in the settings, holds your notes, and a note goes
when you or the other account is deleted.

## Following in a feed reader

People without an account on the fediverse can follow a profile or a hashtag in a feed reader: add the address of the
profile followed by `.atom` (for example `https://example.com/@alice.atom`), or of the hashtag page
(`https://example.com/tags/cats.atom`). Most feed readers also find the feed from the page's own address. A feed holds
the 20 newest public posts of this server's accounts, without replies or boosts; a hashtag's feed holds those with the
tag. A post with a content warning shows only the warning, and its text and media stay on the post's page. An article
shows its title and summary, with a link to the article. To follow only the articles of a profile, add `/articles.atom`
to the profile's address instead (`https://example.com/@alice/articles.atom`); it follows the same rules.

Whether your own posts are in feeds is "Offer an Atom feed of your public posts" under "Profile and privacy" in the settings. Until
you change it, it follows "Include your profile and public posts in search": your posts are in feeds while that is
on. Once you change it, changing the search setting leaves it as it is. When it is off, your profile has no feed
and your posts are in no hashtag's feed. A feed reader may take a minute or two to see a change. Accounts that a
moderator has limited or suspended, and accounts that moved, have no feed.

## Lists

"Lists" puts people you follow in a list, so that you read their posts apart from your home timeline. Only you see your
lists, and nobody is told that you put them in one. You can add only the people you follow and
yourself; your own posts show in the lists you add yourself to.

## Hiding what you do not want to read

To read an account's own posts without what it boosts, open "More" on the profile of an account you follow and choose
"Hide boosts". Its boosts leave your home timeline and your lists; you still follow it, and the bell still notifies you
of its new posts. The profile says that the boosts are hidden, and "Show boosts", there or under "More", brings them back.

Mute accounts, mute whole servers, or block accounts: see [Blocking and muting](safety.md).
