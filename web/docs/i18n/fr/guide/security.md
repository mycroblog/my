<!-- source: keeping-your-account-secure a4d565fdc86a -->
# Protéger votre compte

« Sécurité », sous « Connexion et accès » dans les paramètres, regroupe les moyens avec lesquels vous vous connectez et les navigateurs où vous êtes connecté : « Connexion » (votre mot de passe et l’authentification à deux facteurs), « Clés d’accès », « Comptes liés » et « Navigateurs connectés ». La façon de se connecter elle-même est décrite dans [S’inscrire et se connecter](signing-in.md#signing-in).

<!-- source: confirming-its-you 64b6e9a16e79 -->
## Confirmer que c’est vous

Modifier, définir ou retirer votre mot de passe, ajouter une clé d’accès et lier un compte vous demandent d’abord de « Confirmer que c’est bien vous ». Saisissez votre « Mot de passe actuel » et choisissez « Confirmer », choisissez « Utiliser une clé d’accès », ou choisissez « Continuer avec » l’un des services que vous avez liés : vous vous y connectez de nouveau, revenez à la même page et refaites ce que vous aviez commencé, cette fois sans qu’on vous le redemande. « Utiliser plutôt votre mot de passe », « Utiliser plutôt une clé d’accès » et « Continuer plutôt avec … » permettent de passer d’un moyen à l’autre, parmi ceux que votre compte possède.

<!-- source: changing-your-password 54e3fd93c121 -->
## Changer votre mot de passe

Choisissez « Mot de passe » sous « Connexion ». Saisissez le « Nouveau mot de passe », de 8 à 128 caractères, et choisissez « Modifier le mot de passe ». Cela vous déconnecte de vos autres navigateurs et applications ; vos clés d’accès et l’authentification à deux facteurs restent telles quelles. Un serveur qui envoie des e-mails vous prévient lorsque votre mot de passe est changé ou supprimé.

Si vous avez oublié votre mot de passe, « Mot de passe oublié ? » sur la page de connexion envoie un lien qui en définit un nouveau ([S’inscrire et se connecter](signing-in.md#signing-in)).

<!-- source: setting-a-password-or-removing-it e4d56de58e2a -->
## Définir un mot de passe, ou le supprimer

Un compte sans mot de passe, par exemple un compte créé avec un fournisseur de connexion, affiche « Non défini » sous « Mot de passe ». Ouvrez-le et choisissez « Définir un mot de passe » : cela fonctionne comme pour en changer un.

« Retirer le mot de passe » vous permet de vous connecter uniquement avec vos clés d’accès et vos comptes liés. Cette option est proposée tant que vous avez une clé d’accès ou un compte lié pour vous connecter ; sinon la ligne indique que votre mot de passe est votre seul moyen de connexion. Vous confirmez que c’est vous avec une clé d’accès ou un compte lié, pas avec le mot de passe, et le supprimer vous déconnecte de vos autres navigateurs et applications. Pour avoir de nouveau un mot de passe, choisissez « Définir un mot de passe », ou « Mot de passe oublié ? » sur la page de connexion.

Certains serveurs ne vous laissent vous connecter qu’avec un fournisseur de connexion. Là, vous ne pouvez ni définir un mot de passe ni ajouter une clé d’accès (« Sur ce serveur, vous vous connectez uniquement avec un autre service »), mais vous pouvez toujours supprimer ceux que vous avez.

<!-- source: adding-a-passkey 561b23787bb2 -->
## Ajouter une clé d’accès

Une clé d’accès vous connecte avec le verrouillage d’écran de votre appareil (une empreinte digitale, votre visage ou un code PIN) à la place d’un mot de passe. Choisissez « Ajouter une clé d’accès » sous « Clés d’accès », donnez-lui un « Nom » qui la distingue de vos autres clés d’accès, par exemple l’appareil sur lequel elle se trouve (jusqu’à 64 caractères), et choisissez « Ajouter une clé d’accès ». Une fois que vous avez confirmé que c’est vous, votre navigateur vous demande de créer la clé d’accès. Vous pouvez avoir jusqu’à 20 clés d’accès.

Chaque clé d’accès est listée par son nom, avec le jour où elle a été ajoutée. Choisissez ensuite « Se connecter avec une clé d’accès » sur la page de connexion. Si l’authentification à deux facteurs est activée, vous saisissez quand même un code après la clé d’accès.

<!-- source: removing-a-passkey a20cc8499f98 -->
## Supprimer une clé d’accès

Choisissez « Supprimer » à côté de la clé d’accès et confirmez. Vous ne pouvez plus vous connecter avec elle ; la clé d’accès reste sur votre appareil jusqu’à ce que vous l’y supprimiez. Le serveur refuse de supprimer votre dernière clé d’accès lorsque vous n’avez ni mot de passe ni compte lié pour vous connecter.

<!-- source: turning-on-two-factor-authentication edc1da7f9147 -->
## Activer l’authentification à deux facteurs

Lorsque l’authentification à deux facteurs est activée, quelle que soit la façon dont vous vous connectez, vous saisissez ensuite un code à six chiffres provenant d’une application d’authentification sur votre téléphone ou votre ordinateur. Tant qu’elle est désactivée, le haut de « Sécurité » indique « L’authentification à deux facteurs est désactivée » : choisissez « Activer ».

1. Scannez le code QR avec votre application d’authentification, ou saisissez-y à la main la « Clé de configuration » (« Copier » copie la clé).
2. Saisissez le « Code d’authentification » que l’application affiche maintenant, et choisissez « Activer ».
3. Vos 10 « Codes de récupération » s’affichent, cette seule fois. Chacun vous connecte une fois lorsque vous ne pouvez pas utiliser votre application d’authentification. Choisissez « Copier », gardez-les en lieu sûr, puis choisissez « Terminer ».

« Authentification à deux facteurs » apparaît alors sous « Connexion », avec le jour où vous l’avez activée.

<!-- source: signing-in-with-a-code 017f8d663296 -->
## Se connecter avec un code

Après votre mot de passe, votre clé d’accès ou votre compte lié, la page de connexion demande le « Code d’authentification ». Saisissez le code que votre application d’authentification affiche à cet instant, ou l’un de vos codes de récupération, et choisissez « Vérifier ». Un code ne fonctionne qu’une fois. Si vous mettez plus de cinq minutes, la connexion recommence (« Se connecter de nouveau »).

<!-- source: making-new-recovery-codes 0ee2db151cb2 -->
## Générer de nouveaux codes de récupération

La ligne « Authentification à deux facteurs » indique combien de codes de récupération il reste dès qu’il n’en reste plus que trois ou moins. Ouvrez-la et choisissez « Générer de nouveaux codes », puis saisissez un code de votre application d’authentification ou un code de récupération que vous n’avez pas utilisé. Vous obtenez 10 nouveaux codes, et les anciens cessent de fonctionner.

<!-- source: when-you-have-neither-your-app-nor-your-recovery-codes e96c6e99b35a -->
## Lorsque vous n’avez ni votre application ni vos codes de récupération

Vous ne pouvez pas vous connecter par vous-même. Demandez aux administrateurs du serveur : lorsqu’ils sont sûrs que le compte est le vôtre, ils peuvent en retirer l’authentification à deux facteurs, et vous vous connectez sans code. Activez-la de nouveau ensuite.

<!-- source: turning-off-two-factor-authentication 410c19fd8190 -->
## Désactiver l’authentification à deux facteurs

Ouvrez « Authentification à deux facteurs » sous « Connexion », choisissez « Désactiver » sous « Désactiver l’authentification à deux facteurs », et saisissez un code de votre application d’authentification ou un code de récupération que vous n’avez pas utilisé.

<!-- source: linking-an-account-of-a-login-provider f7196c25e26b -->
## Lier un compte d’un fournisseur de connexion

Lorsque le serveur propose des fournisseurs de connexion, « Comptes liés » les liste. Choisissez « Lier » à côté de l’un d’eux, confirmez que c’est vous, et connectez-vous à ce service : vous revenez à « Sécurité », qui indique « Votre compte … est lié ». Vous vous connectez ensuite avec « Se connecter avec … » sur la page de connexion, et vous pouvez confirmer que c’est vous avec ce service. Vous liez un seul compte de chaque service, et un compte du service qui est lié à quelqu’un d’autre sur ce serveur ne peut pas être lié de nouveau.

Un compte lié dont le serveur ne propose plus le service indique « Ce service ne peut pas être utilisé pour se connecter actuellement ».

<!-- source: unlinking-an-account 2234958b4dc4 -->
## Dissocier un compte

Choisissez « Dissocier » et confirmez. Vous ne pouvez plus vous connecter avec lui, et vous pouvez le lier de nouveau plus tard. Vous gardez toujours un moyen de vous connecter : le serveur refuse de dissocier votre dernier compte lié lorsque vous n’avez ni mot de passe ni clé d’accès. Sur un serveur où vous vous connectez uniquement avec des fournisseurs de connexion, vous ne pouvez pas dissocier votre dernier compte d’un fournisseur qu’il propose.

<!-- source: signing-out-other-browsers 348a89c658dc -->
## Déconnecter les autres navigateurs

« Navigateurs connectés » liste chaque navigateur connecté à votre compte : son navigateur et son système, « Ce navigateur » pour celui que vous utilisez, quand et depuis quelle adresse il s’est connecté, et quand il a servi pour la dernière fois. « Se déconnecter » à côté d’un navigateur l’oblige à se connecter de nouveau pour utiliser votre compte ; « Déconnecter tous les autres » le fait pour tous les navigateurs sauf celui-ci. Votre mot de passe, l’authentification à deux facteurs et les applications restent tels quels.

Si vous ne reconnaissez pas une connexion, déconnectez ce navigateur, changez votre mot de passe et vérifiez quelles applications peuvent utiliser votre compte (« Vérifier vos applications », voir [Applications, invitations et vos données](apps-and-data.md#seeing-and-revoking-the-apps-you-allowed)).
