<!-- source: requesting-custom-emoji cb3a840f6120 -->
# Pedindo emojis personalizados

Os emojis personalizados são as imagens próprias do servidor, escritas como `:shortcode:` em publicações, perfis e reações (veja
[Publicar](posting.md#after-posting) para usá-los). Em alguns servidores você pode pedir novos, e um administrador
aprova ou rejeita cada pedido.

<!-- source: who-can-request 4c5af71948f2 -->
## Quem pode pedir

Você pode pedir emojis personalizados quando o seu papel tem a permissão para isso, que um administrador pode dar a você ou um plano
de apoio pode dar (veja [Apoiando seu servidor](supporters.md#what-a-plan-gives)). “Emojis personalizados” então aparece em “Geral” nas
configurações. Os administradores que gerenciam os emojis do servidor os adicionam diretamente e não veem isso.

<!-- source: sending-a-request 6f009f8aef1e -->
## Enviando um pedido

Em “Emojis personalizados”, escolha “Pedir um emoji” e preencha “Novo emoji”:

- **Código curto**: de 2 a 30 letras (A a Z, a a z), dígitos e `_`, sem os dois-pontos. Maiúsculas e minúsculas importam, e não é possível
  mudar depois. Um código curto é recusado quando um emoji deste servidor o tem ou alguém já o pediu.
- **Imagem**: um PNG, GIF ou WebP, com no máximo 1.024 pixels no lado maior. O servidor define o tamanho máximo do arquivo.
  Arquivos pequenos chegam a mais servidores, já que alguns não buscam emojis com mais de 100 KiB. Um PNG animado vira uma imagem estática.

Escolha “Enviar pedido”. Ninguém vê o emoji até ele ser aprovado, e até lá o código curto fica reservado para você.

<!-- source: the-monthly-limit 58f1c911b3a5 -->
## O limite mensal

Quando a sua permissão vem de um plano de apoio, o plano define quantos emojis você pode pedir por mês. “Este mês”
em “Emojis personalizados” diz quantos você pediu do seu limite, quantos deles aguardam uma decisão e o dia em que a
contagem recomeça. Sem esse limite, ele diz “Não há limite mensal para você.”

A contagem inclui os pedidos que você enviou neste mês que aguardam decisão ou foram aprovados. Os pedidos rejeitados e retirados devolvem o
lugar deles; excluir um emoji não devolve. Um pedido conta no mês em que você o enviou, mesmo que seja aprovado no seguinte.
A contagem recomeça às 00:00 UTC do primeiro dia de cada mês, que a página mostra como uma data no seu fuso horário.
Quando você atinge o limite, “Pedir um emoji” dá lugar a “Você pediu todos os emojis que pode neste mês. Você poderá pedir
de novo a partir de …”.

<!-- source: following-your-requests 0649b5fd5ba3 -->
## Acompanhando seus pedidos

“Seus pedidos” lista seus pedidos, do mais novo ao mais antigo, cada um com o dia em que você pediu e em que pé ele está:

- “Aguardando decisão”: “Retirar” o tira de volta e libera o código curto dele. Se um administrador o decidiu nesse meio-tempo,
  ele não é retirado.
- “Aprovado”: o emoji agora é um dos do servidor, e todos podem usá-lo.
- “Não aprovado”: com “Motivo: …” quando o administrador escreveu um. O código curto dele fica livre de novo.
- “Retirado”: você o tirou de volta.
- “Não vale mais: o emoji foi excluído”: um pedido de uma nova imagem de um emoji que foi excluído nesse meio-tempo. Os apps podem
  pedir uma nova imagem de um dos seus emojis; as configurações não oferecem isso, e isso não conta para o seu limite.

Quando um administrador aprova ou rejeita um pedido, você é notificado (“Os administradores de … analisaram seu pedido de emoji
personalizado”).

<!-- source: your-emoji 8c5f532842b6 -->
## Seus emojis

“Seus emojis” lista os emojis que você criou. Escolha um para mudar como o seletor o oferece:

- **Categoria**: o grupo em que o seletor o mostra, até 64 caracteres, ou vazio para nenhum.
- **Apelidos**: outros nomes pelos quais o seletor o encontra, separados por espaços, até 10, cada um com 2 a 30 letras, dígitos e `_`.
- **Oferecer no seletor**: “Desativado” o deixa fora do seletor, mas escrever o `:shortcode:` dele ainda o mostra.

Escolha “Salvar”. O código curto e a imagem não mudam aqui.

“Excluir o emoji” o exclui de vez, depois de perguntar: as publicações e os perfis que o usavam mostram o `:shortcode:` dele como texto,
e o pedido que ele consumiu neste mês não volta.

Um administrador pode desativar um dos seus emojis; ele então diz “Desativado”, e o `:shortcode:` dele continua como texto em todo lugar.
Os administradores também podem alterar ou excluir qualquer emoji. Você só pode alterar seus emojis enquanto pode pedir emojis; quando
você perde essa permissão, por exemplo quando seu plano termina, seus emojis permanecem.
