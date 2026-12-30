<!-- source: signing-up-and-signing-in 9e2d1303756d -->
# S’inscrire et se connecter

Comment créer un compte sur un serveur mycroblog, un serveur qui fait tourner `my`, et s’y connecter. Chaque serveur est géré par ses propres opérateurs ; ce qu’un serveur
propose (qui peut s’inscrire, quelles chronologies les visiteurs peuvent lire, si le chat vocal est activé) dépend donc d’eux. La page
« À propos » du serveur et les documents qu’elle référence lors de l’inscription vous indiquent ses règles ; ce guide décrit uniquement le comportement de `my`.

Sur un téléphone ou une tablette, commencez par [obtenir l’application mobile](app-and-display.md#getting-the-mobile-app).

<!-- source: creating-an-account 6f66cdf29cd2 -->
## Créer un compte

Choisissez « S’inscrire » dans la navigation (ou « Créer un compte » sur la page de connexion). Le formulaire demande :

- **Nom d’utilisateur** : des lettres (a-z), des chiffres et des tirets bas. Votre identifiant est `@username@this-server`, et vous ne pouvez pas modifier le nom d’utilisateur par la suite.
- **Adresse e-mail** : vous vous connectez avec elle.
- **Mot de passe** : le formulaire indique la longueur autorisée sous le champ.
- **Code d’invitation**, lorsque le serveur en demande un ou en accepte un.
- **Pourquoi souhaitez-vous nous rejoindre ? (facultatif)**, lorsque le serveur examine les nouveaux comptes.
- Une case pour confirmer que vous avez lu les conditions et les politiques du serveur, lorsque le serveur en publie.

Ce que vous voyez dépend de la façon dont le serveur accepte les nouveaux comptes :

| Le serveur | Ce que vous faites |
| --- | --- |
| Est ouvert | Vous vous inscrivez. Un code d’invitation est facultatif. |
| Examine les nouveaux comptes | Vous vous inscrivez et dites pourquoi vous souhaitez rejoindre le serveur. Un modérateur approuve le compte avant que vous puissiez l’utiliser. Un code d’invitation vous permet d’utiliser le compte aussitôt. |
| N’accepte que les invitations | Vous saisissez le code d’invitation qu’on vous a donné, ou vous ouvrez le lien d’invitation, qui le renseigne. |
| Est fermé | La page indique que le serveur n’accepte pas de nouveaux comptes. |
| Inscrit uniquement par des fournisseurs de connexion | Vous vous inscrivez avec un fournisseur que le serveur propose (par exemple « Se connecter avec GitHub ») au lieu d’un mot de passe. |

Si le serveur envoie des e-mails, il envoie un lien pour confirmer votre adresse e-mail. Ouvrez-le et choisissez « Confirmer l’adresse e-mail ».
Tant que le compte n’est pas approuvé et que l’adresse n’est pas confirmée, vous pouvez vous connecter, mais vous ne voyez que ce que vous attendez
(« Votre compte n’est pas encore prêt »).

Après l’inscription, une étape d’accueil demande un nom d’affichage et un avatar, tous deux facultatifs (« Passer pour le moment ») ; tant que vous ne suivez personne, votre
chronologie d’accueil affiche ensuite des personnes suggérées par le serveur, s’il en suggère.

<!-- source: signing-in ff14acb9b08d -->
## Se connecter

Choisissez « Se connecter » dans la navigation. Le client web vous envoie vers la page de connexion du serveur et vous ramène une fois connecté. Sur cette page, vous pouvez :

- Saisir votre adresse e-mail et votre mot de passe.
- Choisir « Se connecter avec une clé d’accès », une fois que vous avez [ajouté une clé d’accès](security.md#adding-a-passkey).
- Choisir un bouton sous « Ou connectez-vous avec », lorsque le serveur propose des fournisseurs de connexion et que vous avez [lié un compte](security.md#linking-an-account-of-a-login-provider) de ce fournisseur.
- Choisir « Mot de passe oublié ? » pour recevoir un lien qui définit un nouveau mot de passe. Définir un nouveau mot de passe vous déconnecte partout. Un serveur qui n’envoie pas d’e-mails ne peut pas envoyer le lien : demandez à ses administrateurs.

Le code QR au bas de la page est destiné à l’application mobile : scannez-le avec l’application, et elle ouvre la connexion à ce serveur sans que vous ayez à saisir son adresse. Le code ne contient que le nom du serveur.
Si vous n’avez pas l’application, « Pas encore l’application ? Voir son site », sous le code, mène à la page qui la présente.

Si vous avez activé l’authentification à deux facteurs, la page demande ensuite un code ([Se connecter avec un code](security.md#signing-in-with-a-code)). Après trop de tentatives échouées, la page vous fait attendre quelques minutes et indique combien de temps.

<!-- source: an-account-that-cannot-be-used-yet 8e6bc1791f14 -->
### Un compte qui ne peut pas encore être utilisé

Après la connexion, vous pouvez voir une page à la place de l’application :

- Votre inscription attend l’approbation d’un modérateur, ou n’a pas été approuvée.
- Vous devez confirmer votre adresse e-mail. « Renvoyer le lien » envoie un nouveau lien.
- Votre compte est restreint par un modérateur. La page liste les mesures en vigueur et vous permet de contester une fois (« Contester cette mesure »). Les mêmes mesures sont listées sous « État du compte » dans les paramètres.
- Vous avez désactivé le compte. « Réactiver votre compte » le rétablit jusqu’à la date de sa suppression ; « Supprimer le compte » le supprime immédiatement.

<!-- source: signing-out d7507a874e5d -->
## Se déconnecter

Choisissez « Se déconnecter… », la dernière ligne des paramètres, et confirmez avec « Se déconnecter ». Cela déconnecte ce navigateur ; vos autres navigateurs et applications restent connectés. Pour déconnecter vos autres navigateurs, voir [Déconnecter les autres navigateurs](security.md#signing-out-other-browsers).

<!-- source: settings 8da7febba30d -->
## Paramètres

« Paramètres » dans la navigation ouvre les paramètres, en quatre groupes. Certaines entrées ne s’affichent que là où elles s’appliquent.

- « Général » : « Profil et confidentialité » ([Votre profil](profile.md)) ; « Affichage et publication » ([L’application et son apparence](app-and-display.md)) ; « Raccourcis clavier », qui active ou désactive les raccourcis formés de touches de caractères sur cet appareil et vous laisse choisir la touche de chacun ; « Notifications » ([Notifications](notifications.md)) ; « Chats vocaux que vous avez hébergés » ([Chat vocal](voice-chat.md#hosting)) ; « Rappels d’événements » ([Événements](events.md#organizing-an-event)) ; « Émojis personnalisés » ([Demander des émojis personnalisés](custom-emoji.md)) ; et « Formules de soutien et pourboires » ([Soutenir votre serveur](supporters.md)).
- « Personnes et filtres » : « Blocages, sourdines et hashtags », qui liste les comptes que vous bloquez et mettez en sourdine, les serveurs que vous mettez en sourdine et les hashtags que vous suivez, chacun avec le bouton qui annule l’action ([Bloquer et mettre en sourdine](safety.md)) ; et « Filtres de mots-clés » ([Filtres de mots-clés](keyword-filters.md)).
- « Connexion et accès » : « Sécurité » ([Protéger votre compte](security.md)) ; « Applications » et « Invitations » ([Applications, invitations et vos données](apps-and-data.md)).
- « Compte » : « Compte et données », qui contient « État du compte » ([Quand un modérateur agit sur votre compte](reporting.md#when-a-moderator-acts-on-your-account)), vos données et vos publications, ainsi que le déménagement, la désactivation ou la suppression du compte ([Déménager votre compte](moving-your-account.md)).
