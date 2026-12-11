<p align="center">
  <img src="internal/web/static/icon.svg" width="88" alt="Logo do Live Delay Controller">
</p>

<h1 align="center">Live Delay Controller</h1>

<p align="center">
  Ligue, desligue, aumente ou reduza o delay da sua live <b>enquanto transmite</b>,
  sem reiniciar o OBS e sem reconectar as plataformas.<br>
  <a href="README.md">Read in English</a>
</p>

<p align="center">
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.2/LiveDelayController-0.1.0-alpha.2-setup.exe"><b>⬇ Baixar o instalador para Windows</b></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.2/LiveDelayController-0.1.0-alpha.2-portable.zip">Versão portátil (ZIP)</a>
  &nbsp;·&nbsp;
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/tag/v0.1.0-alpha.2">Notas e SHA-256</a>
</p>

<p align="center">Versão 0.1.0-alpha.2 · grátis · não precisa de conta</p>

> [!WARNING]
> **Versão experimental.** YouTube, Twitch, Kick e Facebook **não foram
> testados**. Não use pela primeira vez numa transmissão importante.

![Visão geral com a proteção ativa](docs/images/after/overview-protected.png)

## O que faz

O OBS envia o vídeo para este programa, no seu próprio computador, e o programa o
repassa às plataformas, segurando-o pelo tempo que você pedir. Nada é
recodificado.

- Delay pronto ou personalizado, trocado durante a live
- Proteção contra stream sniping: nada mais novo que o delay é enviado, com uma
  tela de transição enquanto ele acumula
- Vários destinos ao mesmo tempo (RTMP e RTMPS), cada um reconectando sozinho
- Assistente inicial, modo compacto, temas claro e escuro, português e inglês,
  ícone na bandeja e atalhos globais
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
Windows 11. Sem terminal e sem programas de desenvolvimento.

## Instalar

1. Baixe o instalador pelo link acima.
2. O programa **não é assinado digitalmente**, então o Windows mostra *O Windows
   protegeu o computador*. Baixe só desta página e clique em *Mais informações* >
   *Executar assim mesmo*.
3. *Avançar* > *Instalar* > *Concluir*. Não precisa de administrador.
4. Abra **Live Delay Controller** no menu Iniciar. Um assistente guia você, e o
   guia completo com imagens também fica no menu Iniciar.

Para conferir se o arquivo não foi alterado, compare o SHA-256 com o publicado
nas [notas da versão](https://github.com/Y4GoD957/live-delay-controller/releases/tag/v0.1.0-alpha.2).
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

- Aumentar o delay **repete** o que o público já viu; reduzir **pula** o que
  estava guardado.
- Fechar a janela mantém a live. *Sair* no menu da bandeja encerra a transmissão,
  e pede confirmação antes.
- A proteção não recolhe o que já foi enviado, e cada plataforma ainda soma a
  própria latência.

## Limitações conhecidas

- Nenhuma plataforma real foi testada.
- Não testado: computador limpo, Windows 10, escala de tela acima de 100%, leitor
  de tela, atalhos dentro de jogos e execuções longas.
- Somente H.264 e AAC. Sem aceleração ou desaceleração gradual e sem atualização
  automática.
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
