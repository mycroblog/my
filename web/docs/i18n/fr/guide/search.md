<!-- source: search d51a9db24d6f -->
# Rechercher

Choisissez « Rechercher » dans la navigation. La recherche trouve des personnes, des hashtags et, sur les serveurs qui ont une recherche de publications, des publications. Les résultats apparaissent au fil de la saisie, sous « Personnes », « Hashtags » et « Publications », pour chaque type qui a trouvé quelque chose. La recherche est réservée aux personnes connectées : les visiteurs sont invités à se connecter.

Avant que vous ne saisissiez quoi que ce soit, elle affiche les personnes que le serveur suggère (voir [Trouver des personnes](following.md#finding-people)).

<!-- source: searching-for-people cc288bdbb1f2 -->
## Rechercher des personnes

Saisissez le début d’un nom d’utilisateur ou d’un identifiant, ou d’un mot d’un nom. La recherche trouve les comptes de ce serveur et les comptes d’autres serveurs que ce serveur connaît déjà. Pour les comptes de ce serveur, n’importe quelle partie du nom d’utilisateur ou du nom correspond. Jusqu’à 20 comptes sont listés, la meilleure correspondance d’abord, chacun avec son bouton « Suivre ».

Les comptes que vous bloquez ou mettez en sourdine, les comptes qui vous bloquent, et les comptes suspendus ou désactivés ne sont pas trouvés. Une personne de ce serveur qui a désactivé « Apparaître dans les suggestions et dans la recherche par nom » n’est trouvée que par son nom d’utilisateur complet, sauf par les personnes qui la suivent (voir [Choisir comment votre compte est trouvé](profile.md#choosing-how-your-account-is-found)).

<!-- source: looking-up-an-account-of-another-server 086731e8092d -->
## Chercher un compte d’un autre serveur

Pour trouver un compte que ce serveur ne connaît pas encore, saisissez son identifiant, `@username@server`, ou collez l’adresse de son profil. La recherche indique « Recherche de … sur son serveur… » et, lorsque le compte s’y trouve, le liste en premier ; sinon elle indique « Aucun compte trouvé à l’adresse …. Vérifiez l’identifiant. ». Certains serveurs ne recherchent pas les comptes d’autres serveurs ; ils ne trouvent que les comptes qu’ils connaissent déjà.

La recherche n’ouvre pas une publication à partir de son adresse.

<!-- source: searching-hashtags d7f5c4198432 -->
## Rechercher des hashtags

Saisissez le début d’un hashtag, avec ou sans `#`. La recherche liste jusqu’à 20 hashtags, chacun avec le nombre de publications qui le portent ; un hashtag ouvre sa page. Un hashtag n’est trouvé que tant qu’une publication « Public », « Voisins » ou « Public discret » le porte.

<!-- source: searching-posts 23b5b23f1cb3 -->
## Rechercher des publications

Les opérateurs d’un serveur choisissent s’il propose une recherche de publications. Lorsqu’il en a une, le champ l’indique (« Des personnes par nom ou identifiant, des hashtags et des publications par leurs mots »), et « Publications » liste les publications qui contiennent tous les mots que vous saisissez, les plus récentes d’abord. La recherche porte sur le texte, l’avertissement de contenu et les descriptions des pièces jointes de la version actuelle d’une publication. La façon dont les mots correspondent, en japonais par exemple, dépend du serveur. Lorsque vous saisissez un identifiant ou une adresse, seuls les comptes sont recherchés.

La recherche ne trouve que :

- Les publications « Public » et « Voisins », celles des deux que le serveur choisit de rechercher ; jamais les publications « Public discret », « Abonnés uniquement » ou « Direct », pas même les vôtres (voir [Qui peut voir une publication](posting.md#who-can-see-a-post)).
- Les publications des auteurs qui ont activé « Inclure votre profil et vos publications publiques dans la recherche » ([Choisir comment votre compte est trouvé](profile.md#choosing-how-your-account-is-found)), ou le même choix sur leur propre serveur. Que ce soit activé au départ pour un nouveau compte est le choix du serveur ; sur certains serveurs, la recherche trouve donc peu de publications tant que les gens ne l’ont pas activé.
- Les publications que ce serveur possède : la recherche ne va pas chercher de publications sur d’autres serveurs.

Les publications des comptes et des serveurs que vous bloquez ou mettez en sourdine, des comptes qui vous bloquent, et des comptes que les modérateurs ont limités ou suspendus sont écartées.
