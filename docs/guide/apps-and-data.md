# Apps, invites, and your data

"Apps" and "Invites", under "Sign-in and access" in the settings, list the apps that can use your account and the
invites you created. "Account and data", under "Account", holds your data and what becomes of the account.

## Allowing an app to use your account

An app of another maker, such as a client for your phone or a service that posts for you, asks your permission
through this server. The page "Allow … to use your account" says where the app comes from and the website it
declared; an app other than the server's own carries "This server has not verified this app. Its name is the app's own
claim." It lists the permissions the app asks for in three groups, the heaviest first: "Permissions that need your
attention" (for example "Can read your direct messages" or "Can post, edit and delete posts as you"), "Permissions
that change things", and "Permissions that only read". "Allowing as" names your account.

"Deny" and "Allow" wait a few seconds after the page opens, so that you read what the app asks for first. If the page
warns that access goes to an address any app on your device can claim, allow only if you started this from that app.

## Seeing and revoking the apps you allowed

"Authorized apps", under "Apps", lists every app that can use your account, with where it comes from and when it last
used your account. "This server's own web app" is one of them. Open an app to see when you allowed it and the
permissions it has, in the same groups as when you allowed it.

"Revoke", under "Revoke access" on that page, stops the app at once: it can no longer read or change anything with your
account. To use it again, allow it again from the app. Revoking the server's own web app signs you out of every browser,
this one included.

## Registering an app of your own

"Your apps" holds the apps you registered for a bot, a script, or a client of your own. Choose "Register an app" and
fill in:

- **Name**, shown on the page where people allow the app, and an optional **Website**.
- **Redirect URIs**, one per line: the addresses the server may send the browser back to after someone allows the app.
- **Scopes**, separated by spaces, such as `read write:statuses`: the most the app may ask for. An app cannot have
  `admin`, `admin:read`, `admin:write`, or `write:supporters`.
- **Type**: "Confidential" for an app that can keep a secret, like a server or a bot, or "Public" for one that cannot,
  like an app on a phone or in a browser. You cannot change it later.

The page then shows the app's "Client ID" and, for a confidential app, its "Client secret", which is shown only this
once: copy it and keep it somewhere safe. You can register up to 25 apps. Some servers turn off app registration; the
apps already registered keep working.

## Managing an app you registered

Open the app under "Your apps":

- **Credentials**: its "Client ID", and for a confidential app "Make a new secret": the old secret stops working at
  once, and the app needs the new one to renew its tokens. The tokens it holds keep working.
- **Issue token**: an access token and a refresh token of the app for your own account, without the page that allows
  an app, for a bot or a script. You choose the token's scopes within the app's; the page says how long the access
  token works, and the refresh token gets a new pair once. A permission scope such as `admin:manage_invites` can be in
  a token issued here or given by a trust policy only, and only for a permission your account has.
- **OIDC trust policies**: which jobs on GitHub Actions, GitLab CI, or another platform get a token of the app for your
  own account, so that they keep no secret. "Add a trust policy" says which jobs, and the scopes they get. Whoever can run
  such a job can act as you with those scopes until you delete the trust policy, which ends its tokens at once. Its page
  shows the latest attempts, and why one was refused.
  [How a job gets its token](../developers/authentication.md#automations-without-a-stored-secret).
- **App settings**: "Save changes" applies from the next time someone allows the app; tokens already issued keep
  their scopes.
- **Delete app**: every token of the app stops working at once, also for the other people who allowed it.

When the server's administrators disable an app, its page says so: its tokens stop working for good, and until they
enable it again nobody can allow it and it gets no new tokens. You can still change its settings or delete it, and
make a new secret for a confidential app.

## Inviting people

"Invites" creates links that let people create an account on this server. Who may create them is up to the server:
everyone, or only some accounts. Nobody can while the server takes no new accounts, nor can an account whose
registration is not approved yet or that a moderator's action keeps from it. A server run by one person has no
invites. When you may not, the menu does not list "Invites", and its page says why.

Choose "Create invite" and choose:

- **People who can sign up** with it, up to the number the server allows.
- **Works for**: how long it works, up to the longest the server allows.

The form starts at one person and seven days, or less where the server allows less. You can have only as many usable
invites at a time as the server allows; "Invites" says how many more you can create.

The new invite's page shows its "Invite link": choose "Copy link" and send it to the person you invite. They can also
enter its code on the sign-up page.

## What the invited person sees

The link opens the sign-up page with the invite code filled in (
[Creating an account](signing-in.md#creating-an-account)). On a server that reviews new accounts, an account created with an invite
can be used at once. An invite works only while you may create invites: when you can no longer, it says "Not usable
while you cannot create invites", and it works again, until it expires, once you can.

## Revoking an invite

"Your invites" lists your invites, the newest first, each with its code, its state ("Usable until …", "Revoked",
"Expired …", or "Used up"), and how many times it was used. Open one and choose "Revoke invite", then "Revoke": its
link and its code stop working at once, for good. People who signed up with it keep their accounts.

## Your account and data

"Account and data" holds:

- "Account status": the moderators' actions on your account (
  [When a moderator acts on your account](reporting.md#when-a-moderator-acts-on-your-account)).
- Under "Data and posts", "Export": an archive of your account, and CSV files of what you follow, block, mute, and
  bookmark; and "Import" of those files (
  [Taking your follows with you](moving-your-account.md#taking-your-follows-with-you)).
- "Delete old posts automatically" ([Deleting old posts automatically](posting.md#deleting-old-posts-automatically)).
- "Aliases", moving to another account, and deactivating or deleting this account (
  [Moving your account](moving-your-account.md)).
