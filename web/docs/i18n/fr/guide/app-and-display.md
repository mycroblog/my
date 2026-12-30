<!-- source: the-app-and-how-it-looks 8d2edbed6e27 -->
# L’application et son apparence

Sur un téléphone ou une tablette, utilisez l’application mobile. Le client web d’un serveur mycroblog fonctionne dans tout navigateur récent, sur un ordinateur ou un téléphone, et peut lui aussi être installé comme une application. « Affichage et publication », dans ses paramètres, choisit sa langue, son fuseau horaire, son apparence, l’ordre de sa navigation, et ce par quoi commence une nouvelle publication.

<!-- source: getting-the-mobile-app bdc758e04d83 -->
## Obtenir l’application mobile

L’application mycroblog pour iPhone, iPad et Android est la meilleure façon d’utiliser mycroblog sur un téléphone ou une tablette. Elle est sur l’App Store et sur Google Play : [le site de l’application](https://mobile.mycroblog.dev/) renvoie aux deux et indique les versions du système qu’il lui faut.

- Elle réunit vos comptes sur plusieurs serveurs, et vous choisissez celui avec lequel publier.
- Un chat vocal continue pendant que vous utilisez d’autres applications.
- Les notifications push arrivent sans ajouter de site à l’écran d’accueil.

Connectez-vous avec l’adresse de votre serveur, ou scannez le code QR de sa page de connexion (voir [Se connecter](signing-in.md#signing-in)). Les formules de soutien et les pourboires ne sont pas dans l’application : ouvrez votre serveur dans un navigateur pour y accéder.

<!-- source: installing-the-web-app f50edb44762b -->
## Installer l’application web

Là où vous n’utilisez pas l’application mobile, par exemple sur un ordinateur, installez le client web comme application. Il s’installe depuis le navigateur, à partir de l’adresse du serveur, et la suite de cette page le concerne.

- **Sur un iPhone ou un iPad** : ouvrez le serveur dans Safari, choisissez Partager, puis Sur l’écran d’accueil.
- **Sur un téléphone Android** : ouvrez le serveur dans Chrome et choisissez Ajouter à l’écran d’accueil, ou Installer l’application, dans son menu.
- **Sur un ordinateur** : dans un navigateur qui installe des applications web, comme Chrome ou Edge, choisissez le bouton d’installation dans la barre d’adresse ou Installer dans le menu.

L’application prend le nom et l’icône du serveur, et s’ouvre sur le premier lieu de votre navigation (votre chronologie d’accueil, sauf si le serveur l’ordonne autrement).

<!-- source: what-changes-once-it-is-installed f0846519da85 -->
## Ce qui change une fois l’application installée

L’application installée s’ouvre dans une fenêtre à elle, sans la barre d’adresse ni les onglets du navigateur. Là où le système affiche des badges, son icône indique combien de vos notifications ne sont pas lues. Sur un iPhone ou un iPad, les notifications push ne fonctionnent que dans l’application installée (voir [Choisir comment elles vous parviennent](notifications.md#choosing-how-they-reach-you)).

Le reste fonctionne de la même façon dans le navigateur et dans l’application installée :

- **Hors ligne** : une fois que vous êtes connecté, l’application conserve ses propres fichiers sur l’appareil, elle démarre donc même lorsque le serveur est injoignable, ou ne répond pas dans les 3 secondes. Sans réseau, elle indique « Vous êtes hors ligne. Ce que vous voyez peut être obsolète jusqu’à la reconnexion. », et lorsque le serveur ne répond pas, « Le serveur ne répond pas. Ce que vous voyez peut être obsolète jusqu’à son retour. » Les images que vous avez vues sont conservées un temps aussi. Se déconnecter supprime ce que l’application a conservé.
- **Mises à jour** : lorsque le serveur a une version plus récente de l’application, un message indique « Une version plus récente de l’application est prête. » ; « Mettre à jour » la charge. Lorsque votre version ne fonctionne plus avec le serveur, le message indique « Cette version de l’application ne fonctionne plus avec le serveur. Mettez-la à jour pour continuer. » et reste jusqu’à ce que vous la mettiez à jour.

<!-- source: choosing-the-language-and-the-time-zone ca9d6188dec1 -->
## Choisir la langue et le fuseau horaire

Sous « Langue et région » :

- **« Langue d’affichage »** : « Identique au navigateur », ou l’une des langues de l’application. Elle change toute l’application d’un coup, et sert aussi pour les e-mails et les notifications push qui vous sont envoyés.
- **« Fuseau horaire »** : « Identique au navigateur », ou un fuseau horaire. L’application y affiche les heures, et vous y programmez vos publications.

Ces deux réglages sont conservés avec votre compte, de sorte que chaque appareil sur lequel vous vous connectez les utilise ; « Identique au navigateur » suit le navigateur de chaque appareil.

<!-- source: choosing-how-it-looks ba4b367387a9 -->
## Choisir son apparence

Sous « Affichage » :

- **« Clair ou sombre »** : « Identique à l’appareil », « Clair » ou « Sombre ». Il n’est conservé que sur cet appareil, pas avec votre compte, de sorte que chaque appareil peut avoir le sien.
- **« Réduire les animations »** : « Identique à l’appareil », « Réduire » ou « Ne pas réduire ». Réduites, les écrans changent sans mouvement, et les GIF et les émojis personnalisés animés restent immobiles, sauf lorsque le pointeur survole leur publication ; l’avatar, l’image d’en-tête et les émojis d’un profil bougent toujours. Comme « Clair ou sombre », il n’est conservé que sur cet appareil.
- **« Images et vidéos dans les publications »** : « Grand », ou « Petit », qui affiche chacune sous forme d’une petite vignette qui s’ouvre lorsque vous appuyez dessus. Comme « Clair ou sombre », il n’est conservé que sur cet appareil.
- **« Aperçus de liens dans les publications »** : « Grand » ou « Petit », la taille de la carte qui affiche un lien dans une publication.
- **« Garder le formulaire de publication sur les chronologies »** : sur une tablette ou un ordinateur, le formulaire de publication reste en haut d’Accueil, des listes et des autres chronologies, même lorsque vous lisez plus bas. Sur mobile, rien ne change. Désactivé jusqu’à ce que vous l’activiez, il n’est conservé que sur cet appareil.

<!-- source: ordering-the-navigation 1fc5d0b56799 -->
## Ordonner la navigation

Sous « Navigation », « Ordre de la navigation » liste les pages de la navigation et la ligne « À partir d’ici, dans le menu ». Déplacez une page en faisant glisser sa poignée ou avec « Monter » et « Descendre ». Les pages au-dessus de la ligne sont toujours visibles, dans la barre latérale ou sous forme d’onglets sur un téléphone (un téléphone en a cinq ; « Dans le menu sur mobile » marque les autres) ; les pages en dessous sont dans le menu. La navigation suit aussitôt.

L’ordre est conservé sur cet appareil pour votre compte. Tant que vous ne le changez pas, et sur les autres appareils, la navigation suit l’ordre par défaut du serveur. « Rétablir celui du serveur » y revient.

<!-- source: choosing-what-a-new-post-starts-with c225657ca399 -->
## Choisir ce par quoi commence une nouvelle publication

Sous « Nouvelles publications », une nouvelle publication commence avec :

- **« Qui peut la voir »** : « Public », « Voisins », « Public discret » ou « Abonnés uniquement » (voir [Qui peut voir une publication](posting.md#who-can-see-a-post)).
- **« Langue de la publication »** : « Identique à la langue d’affichage », ou une autre langue.
- **« Exiger des descriptions de médias »** : lorsqu’il est activé, les médias ont besoin d’une description avant que vous puissiez les publier. Sur un serveur qui exige une description pour tous les médias, il est toujours activé.

Sous « Qui peut répondre, booster et citer », « Qui peut répondre », « Qui peut booster » et « Qui peut citer » proposent les mêmes choix que pour une publication isolée (voir [Qui peut répondre, booster et citer](posting.md#who-can-reply-boost-and-quote)). Vous pouvez changer tous ces choix dans chaque publication.

Sous « Chronologies », « Langues à afficher » et « Afficher les nouvelles publications dès leur arrivée » changent ce qu’affichent vos chronologies (voir [Chronologies](following.md#timelines)).

Chaque choix est enregistré dès que vous le faites : la ligne sous son nom indique « Enregistré », ou « L’enregistrement a échoué. » avec « Réessayer ».
