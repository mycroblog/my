# Keeping your account secure

"Security", under "Sign-in and access" in the settings, holds the ways you sign in and the browsers you are signed in
with: "Sign-in" (your password and two-factor authentication), "Passkeys", "Linked accounts", and "Signed-in browsers".
How to sign in itself is in [Signing up and signing in](signing-in.md#signing-in).

## Confirming it's you

Changing, setting, or removing your password, adding a passkey, and linking an account first ask you to "Confirm it's
you". Enter your "Current password" and choose "Confirm", choose "Use a passkey", or choose "Continue with" one of the
services you linked: you sign in there again, come back to the same page, and do again what you started, this time
without being asked. "Use your password instead", "Use a passkey instead", and "Continue with … instead" switch
between the ways your account has.

## Changing your password

Choose "Password" under "Sign-in". Enter the "New password", from 8 to 128 characters, and choose "Change password".
It signs you out of your other browsers and apps; your passkeys and two-factor authentication stay as they are. A
server that sends email tells you when your password is changed or removed.

If you forgot your password, "Forgot your password?" on the sign-in page sends a link that sets a new one (
[Signing in](signing-in.md#signing-in)).

## Setting a password, or removing it

An account that has no password, for example one created with a login provider, shows "Not set" under "Password".
Open it and choose "Set a password": it works as changing one does.

"Remove password" lets you sign in only with your passkeys and linked accounts. It is offered while you have a passkey
or a linked account to sign in with; otherwise the row says that your password is your only way to sign in. You
confirm it's you with a passkey or a linked account, not with the password, and removing it signs you out of your
other browsers and apps. To have a password again, choose "Set a password", or "Forgot your password?" on the
sign-in page.

Some servers let you sign in only with a login provider. There, you cannot set a password or add a passkey ("On this
server, you sign in only with another service"), but you can still remove the ones you have.

## Adding a passkey

A passkey signs you in with your device's screen lock (a fingerprint, your face, or a PIN) in place of a password.
Choose "Add a passkey" under "Passkeys", give it a "Name" that tells it from your other passkeys, such as the device it
is on (up to 64 characters), and choose "Add a passkey". After you confirm it's you, your browser asks you to create
the passkey. You can have up to 20 passkeys.

Each passkey is listed by its name, with the day it was added. Then choose "Sign in with a passkey" on the sign-in
page. If two-factor authentication is on, you still enter a code after the passkey.

## Removing a passkey

Choose "Remove" beside the passkey and confirm. You can no longer sign in with it; the passkey stays on your device
until you delete it there. The server refuses to remove your last passkey when you have no password and no linked
account to sign in with.

## Turning on two-factor authentication

With two-factor authentication on, whichever way you sign in, you then enter a six-digit code from an authenticator
app on your phone or computer. While it is off, the top of "Security" says "Two-factor authentication is off": choose
"Turn on".

1. Scan the QR code with your authenticator app, or enter the "Setup key" in it by hand ("Copy" copies the key).
2. Enter the "Authentication code" the app now shows, and choose "Turn on".
3. Your 10 "Recovery codes" are shown, this once. Each one signs you in once when you cannot use your authenticator
   app. Choose "Copy", keep them somewhere safe, then choose "Finish".

"Two-factor authentication" then appears under "Sign-in", with the day you turned it on.

## Signing in with a code

After your password, passkey, or linked account, the sign-in page asks for the "Authentication code". Enter the code
your authenticator app shows now, or one of your recovery codes, and choose "Verify". A code works once. If you take
more than five minutes, the sign-in starts over ("Sign in again").

## Making new recovery codes

The row "Two-factor authentication" says how many recovery codes are left once three or fewer are. Open it and choose
"Make new codes", then enter a code from your authenticator app or a recovery code you have not used. You get 10 new
codes, and the old ones stop working.

## When you have neither your app nor your recovery codes

You cannot sign in by yourself. Ask the server's administrators: once they are sure the account is yours, they can
remove two-factor authentication from it, and you sign in without a code. Turn it on again afterwards.

## Turning off two-factor authentication

Open "Two-factor authentication" under "Sign-in", choose "Turn off" under "Turn off two-factor authentication", and
enter a code from your authenticator app or a recovery code you have not used.

## Linking an account of a login provider

When the server offers login providers, "Linked accounts" lists them. Choose "Link" beside one, confirm it's you, and
sign in at that service: you come back to "Security", which says "Your … account is linked". You then sign in with
"Sign in with …" on the sign-in page, and can confirm it's you with that service. You link one account of each
service, and an account of the service that is linked to someone else on this server cannot be linked again.

A linked account whose service the server no longer offers says "This service cannot be used to sign in now".

## Unlinking an account

Choose "Unlink" and confirm. You can no longer sign in with it, and you can link it again later. You always keep one
way to sign in: the server refuses to unlink your last linked account when you have no password and no passkey. On a
server where you sign in only with login providers, you cannot unlink your last account of a provider it offers.

## Signing out other browsers

"Signed-in browsers" lists every browser signed in to your account: its browser and system, "This browser" for the
one you use, when and from which address it signed in, and when it was last used. "Sign out" beside a browser makes it
sign in again to use your account; "Sign out all others" does so for every browser but this one. Your password,
two-factor authentication, and apps stay as they are.

If you do not recognize a sign-in, sign that browser out, change your password, and check which apps can use your
account ("Check your apps", see
[Apps, invites, and your data](apps-and-data.md#seeing-and-revoking-the-apps-you-allowed)).
