<!-- source: requesting-custom-emoji cb3a840f6120 -->
# Demander des émojis personnalisés

Les émojis personnalisés sont les images propres au serveur, écrites `:shortcode:` dans les publications, les profils et les réactions (voir [Publier](posting.md#after-posting) pour les utiliser). Sur certains serveurs, vous pouvez en demander de nouveaux, et un administrateur approuve ou rejette chaque demande.

<!-- source: who-can-request 4c5af71948f2 -->
## Qui peut demander

Vous pouvez demander des émojis personnalisés lorsque votre rôle en a la permission, qu’un administrateur peut vous donner ou qu’une formule de soutien peut donner (voir [Soutenir votre serveur](supporters.md#what-a-plan-gives)). « Émojis personnalisés » apparaît alors sous « Général » dans les paramètres. Les administrateurs qui gèrent les émojis du serveur les ajoutent directement et ne le voient pas.

<!-- source: sending-a-request 6f009f8aef1e -->
## Envoyer une demande

Dans « Émojis personnalisés », choisissez « Demander un émoji », puis remplissez « Nouvel émoji » :

- **Raccourci** : de 2 à 30 lettres (A à Z, a à z), chiffres et `_`, sans les deux-points. La casse compte, et il ne peut pas être modifié par la suite. Un raccourci est refusé lorsqu’un émoji de ce serveur l’a ou que quelqu’un l’a déjà demandé.
- **Image** : un PNG, GIF ou WebP, d’au plus 1 024 pixels sur son plus grand côté. Le serveur fixe la taille maximale du fichier. Les petits fichiers atteignent plus de serveurs, car certains ne récupèrent pas les émojis de plus de 100 Kio. Un PNG animé devient une image fixe.

Choisissez « Envoyer la demande ». Personne ne voit l’émoji tant qu’il n’est pas approuvé, et d’ici là son raccourci vous est réservé.

<!-- source: the-monthly-limit 58f1c911b3a5 -->
## La limite mensuelle

Lorsque votre permission vient d’une formule de soutien, la formule fixe combien d’émojis vous pouvez demander chaque mois. « Ce mois-ci » dans « Émojis personnalisés » indique combien vous en avez demandé sur votre limite, combien d’entre eux attendent une décision, et le jour où le compte repart de zéro. Sans une telle limite, il indique « Vous n’avez pas de limite mensuelle. »

Le compte inclut les demandes que vous avez envoyées ce mois-ci qui attendent ou ont été approuvées. Les demandes rejetées et retirées rendent leur place ; supprimer un émoji ne la rend pas. Une demande compte dans le mois où vous l’avez envoyée, même si elle est approuvée le mois suivant. Le compte repart de zéro à 00:00 UTC le premier jour de chaque mois, que la page affiche comme une date dans votre fuseau horaire. Une fois la limite atteinte, « Demander un émoji » cède la place à « Vous avez demandé tous les émojis possibles ce mois-ci. Vous pourrez en demander de nouveau à partir du … ».

<!-- source: following-your-requests 0649b5fd5ba3 -->
## Suivre vos demandes

« Vos demandes » liste vos demandes, la plus récente d’abord, chacune avec le jour où vous l’avez faite et où elle en est :

- « En attente d’une décision » : « Retirer » la reprend et libère son raccourci. Si un administrateur l’a tranchée entre-temps, elle n’est pas retirée.
- « Approuvée » : l’émoji fait désormais partie de ceux du serveur, et tout le monde peut l’utiliser.
- « Non approuvée » : avec « Motif : … » lorsque l’administrateur en a écrit un. Son raccourci est de nouveau libre.
- « Retirée » : vous l’avez reprise.
- « Plus valide : l’émoji a été supprimé » : une demande d’une nouvelle image pour un émoji supprimé entre-temps. Les applications peuvent demander une nouvelle image pour l’un de vos émojis ; les paramètres ne le proposent pas, et cela ne compte pas dans votre limite.

Lorsqu’un administrateur approuve ou rejette une demande, vous êtes notifié (« Les administrateurs de … ont examiné votre demande d’émoji personnalisé »).

<!-- source: your-emoji 8c5f532842b6 -->
## Vos émojis

« Vos émojis » liste les émojis que vous avez créés. Choisissez-en un pour changer la façon dont le sélecteur le propose :

- **Catégorie** : le groupe dans lequel le sélecteur l’affiche, jusqu’à 64 caractères, ou vide pour aucun.
- **Alias** : les autres noms par lesquels le sélecteur le trouve, séparés par des espaces, jusqu’à 10, chacun de 2 à 30 lettres, chiffres et `_`.
- **Le proposer dans le sélecteur** : « Désactivé » l’exclut du sélecteur, mais écrire son `:shortcode:` l’affiche toujours.

Choisissez « Enregistrer ». Le raccourci et l’image ne changent pas ici.

« Supprimer l’émoji » le supprime définitivement, après confirmation : les publications et les profils qui l’utilisaient affichent son `:shortcode:` sous forme de texte, et la demande qu’il a prise ce mois-ci n’est pas rendue.

Un administrateur peut désactiver l’un de vos émojis ; il indique alors « Désactivé », et son `:shortcode:` reste du texte partout. Les administrateurs peuvent aussi modifier ou supprimer n’importe quel émoji. Vous ne pouvez modifier vos émojis que tant que vous pouvez demander des émojis ; lorsque vous perdez cette permission, par exemple lorsque votre formule se termine, vos émojis restent.
