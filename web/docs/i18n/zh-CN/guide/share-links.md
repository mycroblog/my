<!-- source: share-links-for-websites-and-apps 79c552428c10 -->
# 面向网站和应用的分享链接

网站上的“分享”按钮、书签小工具或应用，可以把一条帖子交给在 mycroblog 服务器上有账号的人。链接会打开服务器的分享页面 `/share`，并在撰写表单中填好帖子内容。对方仍然会先阅读，按需修改，再自己选择“发布”。

原本指向 Misskey 或 Mastodon 服务器的分享按钮，只需更换主机名即可用于 mycroblog 服务器：分享页面对相同的内容使用相同的参数名。

<!-- source: the-share-link 8666c1636f6e -->
## 分享链接

```text
https://<server>/share?title=<title>&text=<text>&url=<address>
```

查询参数都是可选的，每个值都必须经过 URL 编码。分享页面只读取这些参数名，会忽略其他任何参数名；同一个参数名出现多次时，只取最后一个值：

| 名称 | 作用 |
| --- | --- |
| `title` | 所分享内容的标题，例如网页的标题。 |
| `text` | 帖子的文字。 |
| `url` | 所分享内容的地址。 |
| `visibility` | 谁可以看到这条帖子：`public`、`local`、`unlisted`、`private` 或 `direct`。其他任何值都会被忽略，撰写表单会从此人的默认值开始。 |
| `replyId`、`replyUri` | 这条帖子所回复的帖子：`replyId` 使用它在本服务器上的 ID，`replyUri` 使用它在任意服务器上的地址或 ActivityPub ID。 |
| `quoteId`、`quoteUri` | 这条帖子所引用的帖子，写法相同。Misskey 的 `renoteId` 和 `renoteUri` 含义相同。 |

可见范围与[“谁可以看到帖子”](posting.md#who-can-see-a-post)中的相同：`public` 是“公开”，`local` 是“邻居”，`unlisted` 是“悄悄公开”，`private` 是“仅关注者”，`direct` 是“私信”。发布前，对方可以更改它。回复“仅关注者”或“私信”帖子时，起始的可见范围绝不会比那条帖子更宽。

<!-- source: how-the-post-is-written 205f7ad3a8d6 -->
## 帖子是如何写成的

帖子的文字由标题、文字和地址按此顺序组成，各占一行。每一部分前后的空格会被去掉，空的部分会被省略。当文字本身已经以标题开头时，标题会被省略。

例如，`?title=Walking%20the%20canal&text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal` 会打开写有以下内容的撰写表单：

```text
Walking the canal
Notes from a morning.
https://blog.example/canal
```

<!-- source: replies-and-quotes 3eb8b3eb22a6 -->
## 回复与引用

一条帖子要么是回复，要么是引用。链接同时指明两者时，按回复处理。当同一条帖子有多种写法时，按以下顺序取第一个：`replyId`，然后是 `replyUri`；`quoteId`，然后是 `quoteUri`、`renoteId`、`renoteUri`。

分享页面会先查找这条帖子；本服务器尚不知道它时，会从它所在的服务器获取。找不到这条帖子时（它已被删除、此人无权查看，或它所在的服务器没有响应），撰写表单会以相同的文字作为新帖子打开，并在文字上方说明这一点。

<!-- source: signed-out-and-after-posting 30c14b943b36 -->
## 未登录，以及发布之后

未登录的人会先登录，然后回到已写好帖子的撰写表单。

发布之后，分享页面会显示“已发布”，并提供“关闭窗口”和“前往主页”。保存为草稿或定时发布的帖子会显示“已保存”，选项相同。不发布就关闭撰写表单时，所写的内容会保留到窗口关闭为止，选择“返回你的帖子”可以再次打开它。浏览器只会关闭由页面打开的窗口，因此要让“关闭窗口”生效，请像下面这样在新窗口中打开分享页面。

<!-- source: examples aefb5214b86f -->
## 示例

适用于已知读者所在服务器的页面的链接：

```html
<a href="https://social.example/share?text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal"
  >Share on mycroblog</a
>
```

在小窗口中打开分享页面的按钮：

```html
<button type="button" id="share">Share on mycroblog</button>
<script>
  document.getElementById("share").addEventListener("click", () => {
    const query = new URLSearchParams({ title: document.title, url: location.href });
    window.open(`https://social.example/share?${query}`, "share", "width=600,height=640");
  });
</script>
```

分享浏览器中当前所开页面的书签小工具。保存为书签时，请把 `social.example` 换成你的服务器：

```text
javascript:(()=>{const q=new URLSearchParams({title:document.title,url:location.href});window.open(`https://social.example/share?${q}`,"share","width=600,height=640")})()
```
