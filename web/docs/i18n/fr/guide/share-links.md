<!-- source: share-links-for-websites-and-apps 79c552428c10 -->
# Liens de partage pour les sites web et les applications

Un bouton « Partager » sur un site web, un bookmarklet ou une application peut transmettre une publication à une personne qui a un compte sur un serveur mycroblog. Le lien ouvre la page de partage du serveur, `/share`, qui ouvre le formulaire avec la publication déjà rédigée. La personne la relit, la modifie si elle le souhaite et choisit elle-même « Publier ».

Un bouton de partage qui cible déjà un serveur Misskey ou Mastodon fonctionne avec un serveur mycroblog en changeant l’hôte : la page de partage lit les mêmes noms pour les mêmes choses.

<!-- source: the-share-link 8666c1636f6e -->
## Le lien de partage

```text
https://<server>/share?title=<title>&text=<text>&url=<address>
```

Chaque partie de la requête est facultative, et chaque valeur doit être encodée en URL. La page de partage lit ces noms et aucun autre ; elle ignore tout autre nom et ne retient que la dernière valeur d’un nom donné deux fois :

| Nom | Ce qu’il fait |
| --- | --- |
| `title` | Le titre de ce qui est partagé, par exemple le titre d’une page. |
| `text` | Le texte de la publication. |
| `url` | L’adresse de ce qui est partagé. |
| `visibility` | Qui peut voir la publication : `public`, `local`, `unlisted`, `private` ou `direct`. Toute autre valeur est ignorée, et le formulaire démarre avec la valeur par défaut de la personne. |
| `replyId`, `replyUri` | La publication à laquelle celle-ci répond : `replyId` par son ID sur ce serveur, `replyUri` par son adresse ou son ID ActivityPub sur n’importe quel serveur. |
| `quoteId`, `quoteUri` | La publication que celle-ci cite, de la même manière. `renoteId` et `renoteUri` de Misskey ont le même sens. |

Les visibilités sont celles de [Qui peut voir une publication](posting.md#who-can-see-a-post) : `public` correspond à « Public », `local` à « Voisins », `unlisted` à « Public discret », `private` à « Abonnés uniquement » et `direct` à « Direct ». La personne peut la changer avant de publier. Une réponse à une publication « Abonnés uniquement » ou « Direct » ne démarre jamais plus large que cette publication.

<!-- source: how-the-post-is-written 205f7ad3a8d6 -->
## Comment la publication est rédigée

Le texte de la publication est composé du titre, du texte et de l’adresse, dans cet ordre, chacun sur sa propre ligne. Les espaces autour de chacun sont retirés, et un élément vide est omis. Le titre est omis lorsque le texte commence déjà par lui.

Par exemple, `?title=Walking%20the%20canal&text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal` ouvre le formulaire avec :

```text
Walking the canal
Notes from a morning.
https://blog.example/canal
```

<!-- source: replies-and-quotes 3eb8b3eb22a6 -->
## Réponses et citations

Une publication est soit une réponse, soit une citation. Lorsque le lien nomme les deux, c’est une réponse. Lorsqu’il nomme une publication de plusieurs façons, la première de la liste compte : `replyId`, puis `replyUri` ; `quoteId`, puis `quoteUri`, `renoteId`, `renoteUri`.

La page de partage recherche d’abord la publication, en la récupérant sur son serveur lorsque ce serveur ne la connaît pas encore. Lorsque la publication est introuvable (elle a été supprimée, la personne n’a pas le droit de la voir, ou son serveur ne répond pas), le formulaire s’ouvre comme une nouvelle publication avec le même texte, et le dit au-dessus du texte.

<!-- source: signed-out-and-after-posting 30c14b943b36 -->
## Déconnecté, et après la publication

Une personne qui n’est pas connectée se connecte d’abord, puis revient au formulaire avec la publication rédigée.

Après la publication, la page de partage affiche « Publié » et propose « Fermer la fenêtre » et « Aller à l’accueil ». Une publication enregistrée comme brouillon ou programmée affiche « Enregistré » avec les mêmes choix. Fermer le formulaire sans publier conserve ce qui a été écrit jusqu’à la fermeture de la fenêtre, et « Retour à votre publication » le rouvre. Un navigateur ne ferme qu’une fenêtre ouverte par une page : ouvrez donc la page de partage dans une nouvelle fenêtre, comme ci-dessous, pour que « Fermer la fenêtre » fonctionne.

<!-- source: examples aefb5214b86f -->
## Exemples

Un lien, pour une page qui connaît le serveur de son lecteur :

```html
<a href="https://social.example/share?text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal"
  >Share on mycroblog</a
>
```

Un bouton qui ouvre la page de partage dans une petite fenêtre :

```html
<button type="button" id="share">Share on mycroblog</button>
<script>
  document.getElementById("share").addEventListener("click", () => {
    const query = new URLSearchParams({ title: document.title, url: location.href });
    window.open(`https://social.example/share?${query}`, "share", "width=600,height=640");
  });
</script>
```

Un bookmarklet qui partage la page ouverte dans le navigateur, à enregistrer comme favori avec votre serveur à la place de `social.example` :

```text
javascript:(()=>{const q=new URLSearchParams({title:document.title,url:location.href});window.open(`https://social.example/share?${q}`,"share","width=600,height=640")})()
```
