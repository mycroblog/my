<!-- source: your-profile 3fda282279c9 -->
# Votre profil

Votre profil est la page de votre compte que tout le monde voit, y compris les personnes qui ne sont pas connectées. « Profil et confidentialité » dans les paramètres le montre en petit, avec ce que vous choisissez à son sujet : son apparence, qui peut vous suivre, et comment votre compte est trouvé.

<!-- source: editing-your-profile fc69eea3c2be -->
## Modifier votre profil

« Modifier le profil », sur votre propre profil ou sous « Profil et confidentialité » dans les paramètres, ouvre le formulaire. « Enregistrer » enregistre le tout d’un coup, et les autres serveurs qui connaissent votre compte reçoivent le changement. Si vous partez avec des modifications non enregistrées, le formulaire demande « Quitter sans enregistrer ? ».

- **« Images »** : l’« Image d’en-tête », une bande large trois fois plus large que haute, et l’« Avatar », affiché dans un cercle. « Choisir une image » en prend une sur votre appareil, qui s’affiche aussitôt telle qu’elle apparaîtra ; « Remplacer » et « Retirer » la changent. L’image est téléversée lorsque vous enregistrez. L’avatar est recadré en carré.
- **« Nom et bio »** : le « Nom affiché », jusqu’à 30 caractères sur une ligne, et la « Bio », jusqu’à 500 caractères. Les liens, les mentions et les hashtags de la bio deviennent des liens, comme dans une publication.
- **« Champs »** : jusqu’à quatre paires d’un « Libellé » et de son « Contenu », comme un site web ou vos pronoms, chacun jusqu’à 255 caractères. « Ajouter un champ » en ajoute un, et le bouton de suppression à côté d’une paire la retire. Une adresse web dans le contenu devient un lien.
- **« Mention de l’auteur »** : les sites web dont les pages peuvent vous nommer comme leur auteur dans les aperçus de liens, ici et sur les autres serveurs qui le prennent en charge. Écrivez un domaine par ligne sous « Sites web », jusqu’à 100 ; un domaine inclut ses sous-domaines, et une adresse web est raccourcie à son domaine. La page doit aussi vous nommer, avec `<meta name="fediverse:creator" content="@you@example.com">`, votre propre identifiant à la place de `@you@example.com`. La liste est publique, et les aperçus déjà créés ne changent que lorsque le serveur relit la page.

Les émojis personnalisés de ce serveur fonctionnent dans le nom d’affichage, la bio et les champs. Si le serveur refuse un changement, le formulaire en donne la raison à côté de ce qu’il a refusé, et rien n’est enregistré.

<!-- source: verifying-a-link 439bdc80a8df -->
## Vérifier un lien

Quand le contenu d’un champ est une seule adresse web et que la page renvoie vers votre profil, « Renvoie vers ce profil » s’affiche sous le lien. Cela montre que la personne qui contrôle la page désigne votre profil comme le sien, pas qui elle est.

1. Placez sur la page un lien vers votre profil avec `rel="me"` : `<a rel="me" href="https://example.com/@you">Mon profil</a>`, avec l’adresse de votre propre profil. `<link rel="me" href="...">` dans le head de la page convient aussi.
2. Saisissez l’adresse de la page, commençant par `https://`, seule dans le contenu d’un champ, puis enregistrez. Si elle y était déjà, enregistrez de nouveau votre profil.

Le serveur lit la page peu après l’enregistrement, puis environ une fois par semaine. La marque disparaît quand la page ne renvoie plus vers le profil. Les liens des profils de comptes d’autres serveurs ne sont pas vérifiés ici.

Votre propre profil renvoie lui aussi vers les pages de vos champs avec `rel="me"` : d’autres serveurs, comme Mastodon, peuvent ainsi vérifier un lien vers votre profil placé chez eux.

<!-- source: what-your-profile-shows cb24353a03e8 -->
## Ce que montre votre profil

Le haut d’un profil montre l’image d’en-tête, l’avatar, le nom d’affichage et l’identifiant ; le cadenas qui signifie « Les demandes d’abonnement doivent être approuvées » ; « Bot » pour un compte marqué comme un bot ; les badges que le compte affiche ; la bio et les champs ; la date d’arrivée du compte (« Inscrit le … ») ; et le nombre de comptes qu’il suit et le nombre de comptes qui le suivent (« Abonnements », « Abonnés »), chacun ouvrant sa liste. En dessous viennent le salon de discussion vocale où le compte s’exprime, s’il y en a un d’ouvert, les trois prochains événements qu’il organise (« Événements à venir ») et ses « Hashtags mis en avant ».

Ses publications sont sous cinq onglets : « Publications », « Publications et réponses », « Médias », « Liens » et « Articles ». « Liens » liste les publications qui renvoient vers une page web. Les deux premiers commencent par les publications épinglées au profil, marquées « Épinglée ».

« Plus », à la fin de l’en-tête du profil, commence par « Partager », qui transmet le profil à une autre application par la feuille de partage de votre appareil, ou en copie le lien lorsque l’appareil n’en a pas.

<!-- source: pinning-posts 2930b805ced4 -->
## Épingler des publications

Pour épingler une de vos publications à votre profil, choisissez « Épingler au profil » dans « Plus » de cette publication ; « Désépingler du profil » au même endroit retire l’épingle. Vous pouvez épingler jusqu’à cinq publications : pour en épingler une autre, désépinglez-en d’abord une. Les publications « Direct » ne peuvent pas être épinglées.

<!-- source: featuring-hashtags 1b48d37a2ca8 -->
## Mettre des hashtags en avant

« Hashtags mis en avant », sous « Profil et confidentialité » dans les paramètres, place jusqu’à dix hashtags sur votre profil, chacun avec le nombre de vos publications qui le portent : voir [Hashtags mis en avant](following.md#featured-hashtags).

<!-- source: marking-the-account-as-a-bot 8165160ac01f -->
## Marquer le compte comme un bot

Activez « Marquer ce compte comme un bot », sous « Votre profil » dans les paramètres « Profil et confidentialité », pour un compte depuis lequel un programme publie. « Bot » s’affiche alors à côté de son nom.

<!-- source: showing-your-badges 730aa3da93a3 -->
## Afficher vos badges

Les modérateurs d’un serveur peuvent donner des badges à un compte. « Badges », sous « Profil et confidentialité » dans les paramètres, liste les vôtres, si vous en avez, avec un interrupteur chacun (« Afficher … ») : un badge s’affiche à côté de votre identifiant sur votre profil tant qu’il est activé.

<!-- source: approving-who-follows-you bb06b340dc1e -->
## Approuver qui vous suit

Activez « Exiger une approbation pour vous suivre », sous « Abonnements et abonnés », et les personnes demandent à vous suivre au lieu de vous suivre aussitôt : vous approuvez ou refusez chaque demande (voir [Suivre](following.md#following)). La désactiver n’approuve pas les demandes qui attendent déjà.

« Qui peut voir vos listes d’abonnements et d’abonnés », dans la même section, est expliqué dans [Suivre](following.md#following).

<!-- source: choosing-how-your-account-is-found 34f670577bf0 -->
## Choisir comment votre compte est trouvé

La section « Comment votre compte est trouvé » contient quatre interrupteurs :

- **« Apparaître dans les suggestions et dans la recherche par nom »** : lorsqu’il est activé, le serveur peut suggérer votre compte à d’autres personnes, et la recherche le trouve par son nom. Lorsqu’il est désactivé, il est écarté des suggestions, et seules les personnes qui vous suivent le trouvent par son nom ([Rechercher des personnes](search.md#searching-for-people)).
- **« Inclure votre profil et vos publications publiques dans la recherche »** : lorsqu’il est activé, les moteurs de recherche peuvent lister votre profil et vos publications publiques, et la recherche de publications de ce serveur, là où il en a une, peut afficher vos publications. Certains serveurs demandent aux moteurs de recherche de ne lister aucun compte ; votre choix décide quand même de la recherche de publications de ce serveur, et il est envoyé aux autres serveurs, qui peuvent s’en servir pour leur propre recherche.
- **« Refuser l’entraînement et l’utilisation par l’IA »** : lorsqu’il est activé, vos pages sur ce serveur demandent aux robots d’IA de ne pas s’entraîner dessus ni de les utiliser. Les autres serveurs et vos fichiers médias ne le portent pas. Un serveur qui refuse déjà l’entraînement de l’IA pour tous les comptes l’indique, et l’interrupteur ajoute alors l’utilisation par la recherche IA et les assistants ; un serveur qui refuse les deux pour tous les comptes affiche l’interrupteur activé, et il ne peut pas être changé.
- **« Proposer un flux Atom de vos publications publiques »** : voir [Suivre dans un lecteur de flux](following.md#following-in-a-feed-reader).

Chaque interrupteur est enregistré dès que vous le changez, tout comme les hashtags mis en avant et les badges.
