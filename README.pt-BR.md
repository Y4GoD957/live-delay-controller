<p align="center">
  <img src="internal/web/static/icon.svg" width="88" alt="Logo do Live Delay Controller">
</p>

<h1 align="center">Live Delay Controller</h1>

<p align="center">
  Ligue, desligue, aumente ou reduza o delay da sua live <b>enquanto transmite</b>,
  sem reiniciar o OBS e sem reconectar as plataformas.<br>
  <a href="README.md">Read in English</a>
</p>

<h3 align="center">
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.6/LiveDelayController-0.1.0-alpha.6-setup.exe">⬇&nbsp;&nbsp;Baixar para Windows (instalador)</a>
</h3>

<p align="center">
  Versão <b>0.1.0-alpha.6</b> · 6 MB · grátis · não precisa de conta<br>
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.6/LiveDelayController-0.1.0-alpha.6-portable.zip">Versão portátil (ZIP)</a> ·
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.6/SHA256SUMS.txt">SHA-256</a> ·
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/tag/v0.1.0-alpha.6">Notas da versão</a>
</p>

> [!IMPORTANT]
> **Usa uma versão anterior? Atualize.** O 0.1.0-alpha.6 traz presets, perfis de
> atalhos, temas, integrações com superfícies de controle e vídeo vertical, com
> todas as correções do alpha.5. Do alpha.4 ou alpha.5, use *Sobre >
> Atualizações* no canal experimental; senão, escolha *Sair* na bandeja e execute
> o instalador novo. Configurações e chaves são mantidas. Atalhos que removem a
> proteção agora exigem marcar *pode desativar a proteção*.

> [!WARNING]
> **Versão experimental.** YouTube, Twitch, Kick e Facebook **não foram
> testados**. Não use pela primeira vez numa transmissão importante.

![Visão geral com a proteção ativa](docs/images/after/overview-protected.png)

## O que é

Um programa de Windows, independente, para quem transmite com o OBS Studio.
Grátis para baixar e usar, sem assinatura, sem conta e sem serviço na nuvem: o
vídeo é processado no seu computador. Fica na bandeja do sistema, é controlado
inteiramente pela janela e não depende do GitHub para funcionar.

Ele foi feito para manter as conexões com as plataformas abertas enquanto o delay
muda. Isso foi verificado com servidores de teste locais, **ainda não com
plataformas reais**.

O OBS envia o vídeo para este programa, no seu próprio computador, e o programa o
repassa às plataformas, segurando-o pelo tempo que você pedir. Nada é
recodificado.

- Delay pronto ou personalizado, trocado durante a live
- Proteção contra stream sniping: nada mais novo que o delay é enviado, com uma
  tela de transição enquanto ele acumula
- Vários destinos ao mesmo tempo (RTMP e RTMPS), cada um reconectando sozinho
- Presets de delay com nome, perfis de atalhos, globais ou só da janela
- Temas claro, escuro e personalizados; assistente inicial, modo compacto, sempre
  no topo, português e inglês, ícone na bandeja
- Segunda entrada de vídeo opcional para uma tela vertical, com o mesmo delay e
  proteção
- Plugin do Stream Deck, conexão com o Streamer.bot e chat unificado somente
  leitura, todos opcionais ([como configurar](docs/integrations.md)); **ainda não
  testados com esses produtos**
- Chaves de transmissão guardadas no Gerenciador de Credenciais do Windows

| Assistente | Plataformas | Modo compacto |
|---|---|---|
| ![Assistente](docs/images/after/wizard.png) | ![Plataformas](docs/images/after/platforms.png) | ![Modo compacto](docs/images/after/compact.png) |

## Requisitos

| Sistema | Situação |
|---|---|
| Windows 11 64 bits | testado, em um computador |
| Windows 10 64 bits | deve funcionar, **não testado** |
| macOS, Linux | não suportados |

Você também precisa do OBS Studio e do Microsoft Edge WebView2, que já vem no
Windows 11. Sem terminal e sem programas de desenvolvimento. Se o WebView2
faltar, a interface abre no navegador; o
[WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/),
gratuito, devolve a janela do programa.

## Começo rápido

1. **Instale** e abra pelo menu Iniciar.
2. **Aponte o OBS para ele** (servidor `rtmp://127.0.0.1:1935/live`).
3. **Adicione sua plataforma** no programa, com a chave de transmissão.
4. **Iniciar transmissão** no OBS.
5. **Controle o delay** pela janela, pela bandeja ou pelos atalhos.

## Instalar

1. Baixe o instalador pelo link acima.
2. O programa **não é assinado digitalmente**, então o Windows mostra *O Windows
   protegeu o computador*. Baixe só desta página e clique em *Mais informações* >
   *Executar assim mesmo*.
3. *Avançar* > *Instalar* > *Concluir*. Não precisa de administrador.
4. Abra **Live Delay Controller** no menu Iniciar. Um assistente guia você, e o
   guia completo com imagens também fica no menu Iniciar.

Para conferir se o arquivo não foi alterado, compare o SHA-256 com o publicado
nas [notas da versão](https://github.com/Y4GoD957/live-delay-controller/releases/tag/v0.1.0-alpha.6).
O programa gratuito [7-Zip](https://www.7-zip.org/) mostra o código: botão direito
no arquivo > *7-Zip* > *CRC SHA* > *SHA-256*.

## Configurar o OBS

Dica: crie antes um perfil novo no OBS, para não mexer no que já funciona.

1. *Configurações > Transmissão*: serviço **Personalizado**, servidor
   `rtmp://127.0.0.1:1935/live`, chave `obs` (qualquer texto).
2. *Configurações > Saída*: H.264, CBR, **intervalo de keyframe 2 s**, áudio AAC.
3. *Configurações > Avançado > Atraso da transmissão*: **desligado**.
4. No programa, *Plataformas > Adicionar plataforma*: cole o endereço e a chave
   de cada plataforma **somente ali**.
5. *Iniciar transmissão* no OBS.

## Usar

Clique em **Ativar delay**, num dos botões de segundos, em **Proteger** ou em
**Voltar ao vivo**, ou use os atalhos:

| Atalho | Ação |
|---|---|
| Ctrl+Alt+F6 / F7 / F8 | delay de 30 / 60 / 120 s |
| Ctrl+Alt+F9 | voltar ao vivo |
| Ctrl+Alt+F10 | alternar delay |
| Ctrl+Alt+F11 | alternar proteção |

Com a proteção rígida ligada, um atalho só a remove se você marcar *pode desativar
a proteção* nele.

- Aumentar o delay **repete** o que o público já viu; reduzir **pula** o que
  estava guardado.
- Fechar a janela mantém a live. *Sair* no menu da bandeja encerra a transmissão,
  e pede confirmação antes.
- A proteção não recolhe o que já foi enviado, e cada plataforma ainda soma a
  própria latência.

## Perguntas frequentes

**É grátis?** Sim. Sem assinatura, serviço pago ou conta.

**Preciso de GitHub, Git ou terminal?** Não. Baixe o instalador e use a janela.

**Substitui o OBS?** Não. O OBS continua capturando e codificando; este programa
envia o resultado às plataformas.

**A live cai quando mudo o delay?** O programa não reconecta para mudar o delay.
Falhas de rede ou da plataforma ainda podem derrubar a live, e plataformas reais
ainda não foram testadas.

**Por que o Windows mostra um aviso?** O programa não é assinado digitalmente (o
certificado é pago).

**Minha chave fica segura?** Ela fica no Gerenciador de Credenciais do Windows e
é enviada somente à plataforma para a qual você a digitou.

**Como atualizo ou removo?** *Sair* na bandeja e execute o instalador novo;
configurações e chaves são mantidas. Para remover, *Configurações do Windows >
Aplicativos*.

## Testar numa plataforma real

[Roteiro do primeiro teste](docs/platform-test.pt-BR.md): YouTube, Twitch, Kick
e Facebook, uma de cada vez.

## Limitações conhecidas

- Nenhuma plataforma real foi testada.
- O plugin do Stream Deck, a conexão com o Streamer.bot e o vídeo vertical não
  foram testados com o software ou o aparelho Stream Deck, o Streamer.bot nem o
  Aitum Multistream. O chat não se conecta a nenhuma plataforma sozinho.
- Não testado: computador limpo, Windows 10, escala de tela acima de 100%, leitor
  de tela, atalhos dentro de jogos e execuções de 6 horas ou mais.
- Somente H.264 e AAC. Sem aceleração ou desaceleração gradual.
- NVIDIA NVENC e Intel Quick Sync não foram testados.
- Problema em aberto: [uma vez o aplicativo não encerrou](https://github.com/Y4GoD957/live-delay-controller/issues/24).

## Segurança e privacidade

Tudo roda no seu computador. O programa escuta apenas em `127.0.0.1`, envia o
vídeo somente aos destinos que você adicionar e não tem telemetria nem conta.
Nunca compartilhe sua chave de transmissão.

## Ajuda

| Sintoma | O que conferir |
|---|---|
| O programa não abre | outro programa usando a porta 1935 ou 8750 |
| O OBS não conecta | programa aberto; servidor igual ao da página *OBS* |
| Destino fica *reconectando* | chave, endereço, *Testar rede* e seu upload |
| A mudança de delay demora | intervalo de keyframe de 2 s no OBS |

[Relatar um problema](https://github.com/Y4GoD957/live-delay-controller/issues)
(nunca inclua a chave de transmissão).

## Licença

O código é público, mas este **não é um projeto de código aberto**: nenhuma
licença foi concedida e todos os direitos são reservados ao autor. Os componentes
de terceiros e suas licenças estão em `THIRD_PARTY_NOTICES.txt`, instalado com o
programa.
