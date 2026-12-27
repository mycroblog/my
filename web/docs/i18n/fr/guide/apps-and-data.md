<!-- source: apps-invites-and-your-data 0e80df3af27d -->
# Applications, invitations et vos données

« Applications » et « Invitations », sous « Connexion et accès » dans les paramètres, listent les applications qui peuvent utiliser votre compte et les invitations que vous avez créées. « Compte et données », sous « Compte », contient vos données et ce que devient le compte.

<!-- source: allowing-an-app-to-use-your-account 7577fe7bbd20 -->
## Autoriser une application à utiliser votre compte

Une application d’un autre éditeur, comme un client pour votre téléphone ou un service qui publie à votre place, vous demande votre autorisation par l’intermédiaire de ce serveur. La page « Autoriser … à utiliser votre compte » indique d’où vient l’application et le site web qu’elle a déclaré ; une application autre que celle du serveur porte la mention « Ce serveur n’a pas vérifié cette application. Son nom est une déclaration de l’application elle-même. » Elle liste les autorisations que l’application demande en trois groupes, les plus lourdes d’abord : « Autorisations qui demandent votre attention » (par exemple « Peut lire vos messages directs » ou « Peut publier, modifier et supprimer des publications en votre nom »), « Autorisations qui modifient des choses » et « Autorisations en lecture seule ». « Autoriser en tant que » nomme votre compte.

« Refuser » et « Autoriser » attendent quelques secondes après l’ouverture de la page, afin que vous lisiez d’abord ce que l’application demande. Si la page avertit que l’accès est envoyé à une adresse que n’importe quelle application de votre appareil peut revendiquer, n’autorisez que si vous avez lancé cette démarche depuis cette application.

<!-- source: seeing-and-revoking-the-apps-you-allowed fe9937196272 -->
## Voir et révoquer les applications que vous avez autorisées

« Applications autorisées », sous « Applications », liste chaque application qui peut utiliser votre compte, avec son origine et la dernière fois qu’elle a utilisé votre compte. « L’application web de ce serveur » en fait partie. Ouvrez une application pour voir quand vous l’avez autorisée et les autorisations qu’elle a, dans les mêmes groupes que lorsque vous l’avez autorisée.

« Révoquer », sous « Révoquer l’accès » sur cette page, arrête l’application aussitôt : elle ne peut plus rien lire ni modifier avec votre compte. Pour l’utiliser de nouveau, autorisez-la de nouveau depuis l’application. Révoquer l’application web du serveur vous déconnecte de tous les navigateurs, celui-ci compris.

<!-- source: registering-an-app-of-your-own c639fd7ea9a4 -->
## Enregistrer une application à vous

« Vos applications » contient les applications que vous avez enregistrées pour un bot, un script ou un client à vous. Choisissez « Enregistrer une application » et remplissez :

- **Nom**, affiché sur la page où l’on autorise l’application, et un **Site web** facultatif.
- **URI de redirection**, une par ligne : les adresses vers lesquelles le serveur peut renvoyer le navigateur après que quelqu’un a autorisé l’application.
- **Portées**, séparées par des espaces, comme `read write:statuses` : le maximum que l’application peut demander. Une application ne peut pas avoir `admin`, `admin:read`, `admin:write` ni `write:supporters`.
- **Type** : « Confidentielle » pour une application qui sait garder un secret, comme un serveur ou un bot, ou « Publique » pour une qui ne le peut pas, comme une application sur un téléphone ou dans un navigateur. Vous ne pouvez pas le changer ensuite.

La page affiche alors l’« ID client » de l’application et, pour une application confidentielle, son « Secret client », qui n’est affiché que cette fois : copiez-le et gardez-le en lieu sûr. Vous pouvez enregistrer jusqu’à 25 applications. Certains serveurs désactivent l’enregistrement d’applications ; les applications déjà enregistrées continuent de fonctionner.

<!-- source: managing-an-app-you-registered 9ac37b61c8e7 -->
## Gérer une application que vous avez enregistrée

Ouvrez l’application sous « Vos applications » :

- **Identifiants** : son « ID client » et, pour une application confidentielle, « Créer un nouveau secret » : l’ancien secret cesse de fonctionner aussitôt, et l’application a besoin du nouveau pour renouveler ses jetons. Les jetons qu’elle détient continuent de fonctionner.
- **Émettre un jeton** : un jeton d’accès et un jeton d’actualisation de l’application pour votre propre compte, sans passer par la page qui autorise une application, pour un bot ou un script. Vous choisissez les portées du jeton parmi celles de l’application ; la page indique combien de temps le jeton d’accès fonctionne, et le jeton d’actualisation donne une nouvelle paire une seule fois. Une portée d’autorisation comme `admin:manage_invites` ne peut figurer que dans un jeton émis ici ou accordé par une stratégie d’approbation, et seulement pour une autorisation que votre compte possède.
- **Stratégies d’approbation OIDC** : quels jobs de GitHub Actions, de GitLab CI ou d’une autre plateforme obtiennent un jeton de l’application pour votre propre compte, sans avoir à conserver de secret. « Ajouter une stratégie d’approbation » indique quels jobs, et les portées qu’ils reçoivent. Quiconque peut exécuter un tel job peut agir en votre nom avec ces portées jusqu’à ce que vous supprimiez la stratégie, ce qui met aussitôt fin à ses jetons. Sa page affiche les dernières tentatives, et pourquoi l’une d’elles a été refusée. [Comment un job obtient son jeton](../developers/authentication.md#automations-without-a-stored-secret).
- **Paramètres de l’application** : « Enregistrer les modifications » s’applique à partir de la prochaine fois que quelqu’un autorise l’application ; les jetons déjà émis gardent leurs portées.
- **Supprimer l’application** : tous les jetons de l’application cessent de fonctionner aussitôt, y compris pour les autres personnes qui l’ont autorisée.

Lorsque les administrateurs du serveur désactivent une application, sa page l’indique : ses jetons cessent de fonctionner définitivement, et tant qu’ils ne la réactivent pas, personne ne peut l’autoriser et elle n’obtient aucun nouveau jeton. Vous pouvez encore modifier ses paramètres ou la supprimer, et générer un nouveau secret pour une application confidentielle.

<!-- source: inviting-people 39cdaf1d5502 -->
## Inviter des personnes

« Invitations » crée des liens qui permettent de créer un compte sur ce serveur. Qui peut en créer dépend du serveur : tout le monde, ou seulement certains comptes. Personne ne le peut tant que le serveur n’accepte pas de nouveaux comptes, ni un compte dont l’inscription n’est pas encore approuvée ou dont une mesure d’un modérateur l’empêche. Un serveur géré par une seule personne n’a pas d’invitations. Lorsque vous ne pouvez pas, le menu n’affiche pas « Invitations », et sa page dit pourquoi.

Choisissez « Créer une invitation » et choisissez :

- **Personnes qui peuvent s’inscrire** avec elle, jusqu’au nombre que le serveur autorise.
- **Valable pendant** : combien de temps elle fonctionne, jusqu’à la durée maximale que le serveur autorise.

Le formulaire commence à une personne et sept jours, ou moins là où le serveur autorise moins. Vous ne pouvez avoir à la fois que le nombre d’invitations utilisables que le serveur autorise ; « Invitations » indique combien d’autres vous pouvez créer.

La page de la nouvelle invitation affiche son « Lien d’invitation » : choisissez « Copier le lien » et envoyez-le à la personne que vous invitez. Elle peut aussi saisir son code sur la page d’inscription.

<!-- source: what-the-invited-person-sees bca8f41bae94 -->
## Ce que voit la personne invitée

Le lien ouvre la page d’inscription avec le code d’invitation déjà rempli ([Créer un compte](signing-in.md#creating-an-account)). Sur un serveur qui examine les nouveaux comptes, un compte créé avec une invitation peut être utilisé aussitôt. Une invitation ne fonctionne que tant que vous pouvez créer des invitations : lorsque vous ne le pouvez plus, elle indique « Inutilisable tant que vous ne pouvez pas créer d’invitations », et elle refonctionne, jusqu’à son expiration, dès que vous le pouvez de nouveau.

<!-- source: revoking-an-invite 8d8d1f2c5e19 -->
## Révoquer une invitation

« Vos invitations » liste vos invitations, la plus récente d’abord, chacune avec son code, son état (« Utilisable jusqu’au … », « Révoquée », « Expirée … » ou « Épuisée ») et le nombre de fois où elle a servi. Ouvrez-en une et choisissez « Révoquer l’invitation », puis « Révoquer » : son lien et son code cessent de fonctionner aussitôt, définitivement. Les personnes qui se sont inscrites avec elle gardent leur compte.

<!-- source: your-account-and-data 4d977df647d2 -->
## Votre compte et vos données

« Compte et données » contient :

- « État du compte » : les mesures des modérateurs sur votre compte ([Quand un modérateur agit sur votre compte](reporting.md#when-a-moderator-acts-on-your-account)).
- Sous « Données et publications », « Exporter » : une archive de votre compte, et des fichiers CSV de ce que vous suivez, bloquez, mettez en sourdine et ajoutez aux marque-pages ; et « Importer » de ces fichiers ([Emporter vos abonnements avec vous](moving-your-account.md#taking-your-follows-with-you)).
- « Supprimer automatiquement les anciennes publications » ([Supprimer automatiquement les anciennes publications](posting.md#deleting-old-posts-automatically)).
- « Alias », le déménagement vers un autre compte, et la désactivation ou la suppression de ce compte ([Déménager votre compte](moving-your-account.md)).
