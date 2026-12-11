# Roteiro de validação manual (pt-BR)

Para o primeiro teste em uma plataforma, use o
[roteiro simplificado](platform-test.pt-BR.md). Este documento é mais completo.

O que só uma pessoa pode conferir. Detalhes em inglês:
[plataformas](platform-validation.md), [Windows](lifecycle-checklist.md),
[matriz de compatibilidade](compatibility.md).

**Chaves de transmissão: digite somente no aplicativo**, em *Plataformas >
Adicionar plataforma*. Não cole chaves em conversas, issues ou capturas de tela.

## 1. Preparar (uma vez)

1. Instale a versão a testar (não use compilação de desenvolvimento) e anote o
   número em *Sobre*.
2. No OBS, crie uma **coleção de cenas e um perfil novos** chamados `LDC teste`,
   para não alterar os seus.
3. Adicione uma fonte *Navegador*: marque *Arquivo local*, escolha
   `docs/test-scene.html`, 1920x1080, 60 FPS, e marque *Controlar áudio via OBS*.
4. Saída: H.264, AAC, 1920x1080, 60 FPS, CBR 6000 kbps, keyframe 2 s.
5. *Transmissão*: serviço *Personalizado*, servidor `rtmp://127.0.0.1:1935/live`.
6. Deixe o *Atraso da transmissão* do OBS **desligado**.
7. Tenha um segundo aparelho (celular) para assistir.

## 2. Uma plataforma por vez

| Plataforma | Como testar sem público |
|---|---|
| Twitch | digite a chave seguida de `?bandwidthtest=true`; acompanhe em inspector.twitch.tv. Ninguém assiste, então não dá para ver o player: para validar a reprodução é preciso uma live de verdade |
| YouTube | crie a transmissão como **Privada** ou **Não listada** |
| Facebook | use a pré-visualização do Live Producer; publique com público *Somente eu*, se a opção existir. Comece em 1080p30 |
| Kick | não há modo de teste documentado: considere a live **pública** |

Passos (anote o resultado de cada um):

1. *Testar rede*.
2. Inicie a transmissão no OBS e confira a plataforma.
3. Assista 5 minutos sem delay.
4. Delay de 15 s, depois 30, 60 e 120 s.
5. Reduza para 30 s e depois *Voltar ao vivo*.
6. *Ativar proteção anti stream sniping* (120 s): tela de transição e depois o
   conteúdo atrasado.
7. *Voltar ao vivo*.
8. Pare no OBS, ajuste 30 s e inicie de novo: primeiro a tela de transição.
9. *Desativar* a plataforma, espere 20 s, *Ativar*.
10. Pare no OBS e reveja a gravação na plataforma.

Em cada passo, registre:

- A live continuou ou reiniciou?
- Diferença entre o relógio da cena e o do player (inclui a latência da
  plataforma; não será exatamente o delay configurado).
- O bipe e o quadrado branco acontecem juntos?
- Travamentos, imagem corrompida ou avisos no painel de saúde da plataforma.
- Reconexões na tela *Plataformas*.

**Aprovado** só se a reprodução na plataforma foi assistida e a sessão não caiu
nas mudanças de delay. Conectar não basta.

## 3. Várias plataformas

Só depois de aprovadas separadamente: 2, depois 3, depois 4 destinos. Repita os
passos 2 a 7 e desative um destino no meio, conferindo os outros. Para 6000 kbps,
tenha de upload pelo menos 19, 28 e 37 Mbps (cálculo, não medido). Anote CPU e
memória na tela *Desempenho*.

## 4. Windows, atalhos e controles

Não envolve transmissão pública.

| Teste | Resultado esperado |
|---|---|
| Notificações (com *Não perturbe* desligado): delay, proteção, destino derrubado, OBS parado | uma notificação para cada; desmarcar o grupo silencia |
| *Iniciar com o Windows* e fazer logoff/logon de verdade | só o ícone na bandeja, nenhuma janela, um único processo |
| Abrir o aplicativo de novo com ele na bandeja | abre a janela, sem segundo motor |
| Fechar a janela durante a transmissão | a transmissão continua |
| *Sair* durante a transmissão e **cancelar** | nada muda |
| Atalhos no modo de teste, jogo em tela cheia exclusiva | a tela *Atalhos* registra o aperto |
| O mesmo em janela sem bordas | idem |
| Botão no Stream Deck | o delay muda sem reconectar |
| Ação no Streamer.bot | idem |

## 5. Outros codificadores (quando houver o hardware)

NVIDIA NVENC e Intel Quick Sync não foram testados. Em um computador com essa
placa, com o OBS portátil descrito em `scripts/obs-validation.ps1`, rode o
script com `-Encoders nvenc` ou `-Encoders qsv` e guarde a saída.
