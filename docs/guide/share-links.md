# Share links for websites and apps

A "share" button on a website, a bookmarklet, or an app can hand a post to a person who has an account on a mycroblog
server. The link opens the server's share page, `/share`, which opens the composer with the post already written. The
person still reads it, changes it if they like, and presses "Post" themselves.

A share button that already targets a Misskey or Mastodon server works with a mycroblog server by changing the host: the
share page reads the same names for the same things.

## The share link

```text
https://<server>/share?title=<title>&text=<text>&url=<address>
```

Every part of the query is optional, and each value must be URL-encoded. The share page reads these names and no
others; it ignores any other name, and of a name given twice it takes the last value:

| Name | What it does |
| --- | --- |
| `title` | The title of what is shared, such as a page's title. |
| `text` | The text of the post. |
| `url` | The address of what is shared. |
| `visibility` | Who can see the post: `public`, `local`, `unlisted`, `private`, or `direct`. Any other value is ignored, and the composer starts with the person's default. |
| `replyId`, `replyUri` | The post this one replies to: `replyId` by its ID on this server, `replyUri` by its address or its ActivityPub ID on any server. |
| `quoteId`, `quoteUri` | The post this one quotes, the same way. Misskey's `renoteId` and `renoteUri` mean the same. |

The visibilities are those of [Who can see a post](posting.md#who-can-see-a-post): `public` is "Public", `local`
"Neighbors", `unlisted` "Quiet public", `private` "Followers only", and `direct` "Direct". The person can change it
before posting. A reply to a "Followers only" or "Direct" post never starts wider than that post.

## How the post is written

The text of the post is made of the title, the text, and the address, in that order, each on a line of its own. Spaces
around each are removed, and an empty one is left out. The title is left out when the text already starts with it.

For example, `?title=Walking%20the%20canal&text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal`
opens the composer with:

```text
Walking the canal
Notes from a morning.
https://blog.example/canal
```

## Replies and quotes

A post is either a reply or a quote. When the link names both, it is a reply. When it names one post in several ways,
the first of these counts: `replyId`, then `replyUri`; `quoteId`, then `quoteUri`, `renoteId`, `renoteUri`.

The share page looks the post up first, fetching it from its server when this server does not know it yet. When the
post cannot be found (it was deleted, the person may not see it, or its server does not answer), the composer opens as
a new post with the same text, and says so over the text.

## Signed out, and after posting

A person who is not signed in signs in first, and comes back to the composer with the post written.

After posting, the share page says "Posted" and offers "Close window" and "Go to Home". A post saved as a draft or
scheduled shows "Saved" with the same choices. Closing the composer without posting keeps what was written until the
window is closed, and "Back to your post" opens it again. A browser closes only a window that a page opened, so open
the share page in a new window, as below, for "Close window" to work.

## Examples

A link, for a page that knows the server of its reader:

```html
<a href="https://social.example/share?text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal"
  >Share on mycroblog</a
>
```

A button that opens the share page in a small window:

```html
<button type="button" id="share">Share on mycroblog</button>
<script>
  document.getElementById("share").addEventListener("click", () => {
    const query = new URLSearchParams({ title: document.title, url: location.href });
    window.open(`https://social.example/share?${query}`, "share", "width=600,height=640");
  });
</script>
```

A bookmarklet that shares the page open in the browser, to save as a bookmark with your server in place of
`social.example`:

```text
javascript:(()=>{const q=new URLSearchParams({title:document.title,url:location.href});window.open(`https://social.example/share?${q}`,"share","width=600,height=640")})()
```
