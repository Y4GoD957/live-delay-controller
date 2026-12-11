# Primeiro teste numa plataforma real

Nenhuma plataforma foi testada com este aplicativo ainda. Este roteiro testa
**uma por vez**, sem público sempre que a plataforma permite. Uma plataforma só
conta como validada depois que você **assistir à reprodução** nela.

**A chave de transmissão vai somente no aplicativo**, em *Plataformas >
Adicionar plataforma*. Não a cole em conversas, issues ou capturas de tela, e não
deixe o painel da plataforma aparecer na live.

Escrito para a versão **0.1.0-alpha.3**.

## Baixar e instalar

1. Baixe o
   [instalador do alpha.3](https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.3/LiveDelayController-0.1.0-alpha.3-setup.exe).
   Não precisa de conta.
2. Já usa uma versão anterior? Na bandeja do sistema (perto do relógio), botão
   direito no ícone > **Sair**. Configurações e chaves são mantidas.
3. Dê dois cliques no instalador. Em *O Windows protegeu o computador*: *Mais
   informações* > *Executar assim mesmo* (o programa não é assinado).
4. *Avançar* > *Instalar* > *Concluir*. Abra pelo menu Iniciar e confira a versão
   na página *Sobre*.
5. Na primeira vez, siga o assistente: idioma e tema, OBS, plataformas (pode
   deixar para depois), delay, atalhos, teste e resumo. Com ele aberto, nada é
   enviado às plataformas.

## Antes de começar (uma vez)

1. Deixe o Live Delay Controller aberto.
2. No OBS, crie um perfil novo (*Perfil > Novo*) e uma coleção de cenas nova
   (*Coleção de cenas > Novo*), para não alterar os seus.
3. Monte uma cena **sem nada pessoal**: abra o app *Relógio* do Windows, inicie o
   *Cronômetro* e adicione no OBS uma fonte *Captura de janela* dele. Acrescente
   a webcam e o microfone se tiver, para conferir o sincronismo batendo palmas.
4. *Configurações > Transmissão*: serviço **Personalizado**, servidor
   `rtmp://127.0.0.1:1935/live`, chave `obs`.
5. *Saída*: H.264, CBR **6000 kbps** (ou menos), keyframe **2 s**, áudio AAC
   160 kbps. *Vídeo*: 1080p ou 720p, 30 ou 60 FPS. *Áudio*: 48 kHz estéreo.
6. *Avançado > Atraso da transmissão*: **desligado**.
7. Separe um celular ou outro computador para assistir.
8. Upload: para uma plataforma a 6000 kbps, tenha pelo menos 10 Mbps.

## Escolha a plataforma

Comece pelo **YouTube**: dá para assistir sem que ninguém mais veja.

### YouTube Live

1. No YouTube Studio, *Criar > Transmitir ao vivo*. O canal precisa estar
   verificado e sem restrição de transmissão; se for a primeira vez, siga o que o
   YouTube pedir antes.
2. Defina a visibilidade como **Não listada** ou **Privada**.
3. Copie o **URL do servidor** e a **chave** da Sala de controle ao vivo.
4. No aplicativo: *Plataformas > Adicionar plataforma > YouTube*, cole os dois e
   salve. A chave fica escondida e é guardada no Gerenciador de Credenciais do
   Windows.
5. Para assistir, abra o link da transmissão no outro aparelho.
6. Saúde: indicador da própria Sala de controle ao vivo.

### Twitch

1. Copie a chave em *Painel do criador > Configurações > Transmissão*.
2. No aplicativo: *Adicionar plataforma > Twitch*. Para testar **sem público**,
   cole a chave seguida de `?bandwidthtest=true`.
3. Saúde: [inspector.twitch.tv](https://inspector.twitch.tv).
4. Nesse modo ninguém consegue assistir, então ele **não valida a reprodução**.
   Para validar, faça depois uma live de verdade, curta, com a chave sem o
   complemento: ela será **pública**.

### Kick

1. Copie *Stream URL* e *Stream Key* em *Creator Dashboard > Channel*.
2. Não há modo de teste documentado: considere a live **pública**.

### Facebook Live

1. No *Live Producer*, escolha software de transmissão e copie o URL (RTMPS) e a
   chave.
2. Use a pré-visualização, sem publicar; se publicar, escolha o público *Somente
   eu*, se a opção existir.
3. Comece em **1080p30 ou 720p30**.

## Roteiro

Anote o resultado de cada linha.

| # | O que fazer | O que deve acontecer | Resultado |
|---|---|---|---|
| 1 | *Plataformas > Testar rede* | servidor respondeu | |
| 2 | *Iniciar transmissão* no OBS | a plataforma recebe; destino *conectada* | |
| 3 | Assista 5 minutos sem delay | estável, som junto com a imagem | |
| 4 | Delay de 30 s | a imagem repete um trecho e segue; a live **não reinicia** | |
| 5 | 60 s, depois 120 s | o mesmo, esperando acumular | |
| 6 | Reduza para 30 s | a imagem pula um trecho e segue | |
| 7 | **Voltar ao vivo** | cronômetro quase em tempo real | |
| 8 | **Proteger com 120 s** | tela de transição, depois o jogo atrasado | |
| 9 | **Voltar ao vivo** e confirme | imagem normal, mesma live | |
| 10 | *Parar transmissão* no OBS | o que estava guardado é enviado e a live encerra | |
| 11 | Reveja a gravação na plataforma | sem travamentos nem imagem corrompida | |

Em cada troca de delay, observe:

- A live continuou ou reiniciou?
- Em *Plataformas*, o número de **reconexões** continua zero?
- Quanto o cronômetro do player está atrás do real (inclui a latência da própria
  plataforma: não será exatamente o delay escolhido).
- Palmas e som chegam juntos?
- O painel de saúde da plataforma mostrou avisos?

## Encerrar com segurança

1. *Parar transmissão* no OBS e espere o aplicativo deixar de mostrar
   **Recebendo do OBS**.
2. Na plataforma, confirme que a live terminou (no YouTube, *Encerrar
   transmissão* na Sala de controle, se ainda estiver aberta). Se não quiser
   guardar a gravação, apague-a.
3. Se a chave apareceu em alguma tela ou mensagem, gere uma nova na plataforma.
4. No aplicativo, *Sair* na bandeja, ou deixe o destino desativado para o
   próximo teste.

## Resultado

**Aprovada** somente se você assistiu à reprodução e a sessão não caiu em
nenhuma mudança de delay. Conectar não basta.

Anote a data, a versão do aplicativo (*Sobre*) e do OBS, a plataforma, a
resolução e o bitrate. Se algo falhar, abra *Registros > Exportar*, leia o
arquivo antes de compartilhar e relate sem incluir a chave.

Se precisar parar na hora: **Parar transmissão** no OBS, ou *Sair* no menu da
bandeja.
