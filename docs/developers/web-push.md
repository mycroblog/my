# Web Push

An app can have the server push the user's notifications to a device with standard Web Push
([RFC 8030](https://www.rfc-editor.org/rfc/rfc8030)), while no stream is open. The instance sends Web Push when
`features` of `GET /api/v1/instance` lists `web_push`; subscribe with its `push_server_key` (the VAPID public key,
[RFC 8292](https://www.rfc-editor.org/rfc/rfc8292)) and register the subscription with
`PUT /api/v1/push/subscription` (scope `push`), naming the notification types in `alerts`. Each grant has one
subscription, which ends when the grant ends or the push service reports it gone.

## Choosing the types

While `features` lists `web_push_every_type`, one request works whatever types the server knows:

- `alerts` can name types that the server does not know. It leaves them out, and `alerts` of the answer lists the types
  that are pushed.
- `alerts_except` subscribes to every type but the ones it names, and `alerts` of the request then does not matter. A type
  that a later version of the server adds is pushed without subscribing again, unless `alerts_except` names it: the server
  keeps the names it does not know. An empty list leaves out nothing. Expect messages of a `type` that your app does not
  know, and show their `title`.

Types that your app does not get, because it is a third-party client or its token lacks a scope, are never pushed, however
you subscribe. A server without `web_push_every_type` answers `422` to a type it does not know and ignores `alerts_except`.

## The message

The server sends one message for each new notification of a type the subscription takes. Its body is encrypted with
the `aes128gcm` content coding ([RFC 8291](https://www.rfc-editor.org/rfc/rfc8291)) in a single record, and the
plaintext is a JSON object of at most 3993 bytes:

```json
{"notification_id": "0193b0c2-…", "type": "mention", "title": "Alice mentioned you", "lang": "en", "path": "/notifications/0193b0c2-…", "unread_count": 3}
```

| Field | Meaning |
| --- | --- |
| `notification_id` | The ID of the notification. Fetch it with `GET /api/v1/notifications/{id}` for what it is about. A message sent again carries the same ID, so use it to replace a notification already shown. |
| `type` | The notification's type, as `Notification.type` gives it. |
| `title` | The notification worded for the user, in the user's language, ready to show. |
| `lang` | The language tag of `title`. |
| `path` | The page of the web client that opens the notification. Other clients should not rely on it; use `notification_id`. |
| `unread_count` | How many notifications are unread now, this one included, as `GET /api/v1/notifications/marker` counts them for your app. Older servers send none. |

Fields can be added; ignore the ones you do not know.

## When notifications are read elsewhere

A subscription registered with `"notifications_read": true` is also told when the user reads notifications on another
device, so that an app without a stream can take them off the screen and correct its badge. The server can do it
while `features` lists `web_push_notifications_read`. It is off unless you ask, and registering the subscription again
without the member turns it off. Browsers expect every push to show a notification, and this one shows none: ask for it in
an app whose push service or relay allows that.

```json
{"type": "notifications_read", "last_read_id": "0193b0c2-…", "unread_count": 2, "ids": ["0193b0c5-…"]}
```

| Field | Meaning |
| --- | --- |
| `type` | `notifications_read`, which is never a notification's type. The message has no `notification_id`. |
| `last_read_id` | The read marker: this notification and all older ones are read. Omitted when the user has moved no marker. |
| `unread_count` | How many notifications are unread now, as in the message of a new notification. |
| `ids` | The notifications newer than the marker that were read on their own, newest first, at most 90. Omitted when there are none. |

Each message is the whole state when it was sent, not one change, so only the last one matters. The reads of about 5
seconds share a message, which arrives a few seconds after them. The grant that did the reading is not told, nor does a
request that changes nothing send a message. Delivery is not certain: compare with `GET /api/v1/notifications` when your app opens.

## Headers

| Header | Value |
| --- | --- |
| `Content-Encoding` | `aes128gcm` |
| `TTL` | `172800`: the push service keeps the message for 48 hours for an offline device. |
| `Urgency` | `normal`; `low` for `notifications_read`, so that a relay that cannot read the body knows that the message shows nothing. |
| `Topic` | The notification's ID without its hyphens (32 hexadecimal digits), so that a message sent again replaces an undelivered one; `notifications_read` for those messages, so that a device that was off gets only the last. |

The [stability](stability.md#web-push-messages) page says which parts of the message stay.
