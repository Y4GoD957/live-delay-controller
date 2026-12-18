# Live Delay Controller: guia de uso

Versão **0.1.0-alpha.7**, experimental. YouTube, Twitch, Kick e Facebook ainda
**não foram testados** com este aplicativo: não o use pela primeira vez numa
transmissão importante.

Você não precisa de terminal, programas de desenvolvimento nem arquivos de
configuração. Tudo é feito pela janela do aplicativo.

**Requisitos:** Windows 10 ou 11 de 64 bits e OBS Studio. A janela usa o
Microsoft Edge WebView2, que já vem no Windows 11. Se ele faltar ou não iniciar
(pode acontecer no Windows 10), o aplicativo explica e deixa você escolher: abrir
a [página de download da Microsoft](https://developer.microsoft.com/microsoft-edge/webview2/consumer/)
(gratuito), usar o navegador como alternativa, ou cancelar. Nada é baixado nem
instalado sem você.

As imagens são do aplicativo em uma instância de teste, com vídeo sintético e
destinos locais.

## 1. Baixar o instalador

Baixe `LiveDelayController-0.1.0-alpha.7-setup.exe` somente da página
*Releases* do projeto, ou use o arquivo que o responsável pelo projeto lhe
entregou. Existe também a versão portátil (`...-portable.zip`), que não precisa
de instalação: extraia e dê dois cliques em `LiveDelayController.exe`.

## 2. Conferir o arquivo

O programa **não é assinado digitalmente**. Por isso o Windows não consegue
confirmar quem o publicou, e nenhum passo abaixo substitui isso.

- Baixe apenas da origem oficial e não aceite cópias reenviadas por terceiros.
- Clique com o botão direito no arquivo e escolha *Analisar com o Microsoft
  Defender*.
- Para conferir se o arquivo não foi alterado, compare o código **SHA-256**. O
  Windows não mostra esse código pela janela; o programa gratuito
  [7-Zip](https://www.7-zip.org/) mostra: botão direito no arquivo > *7-Zip* >
  *CRC SHA* > *SHA-256*. Compare com o arquivo `SHA256SUMS.txt` (abra no Bloco de
  Notas). Se for diferente, não execute.

## 3. Instalar

Dê dois cliques no instalador. Na tela azul *O Windows protegeu o computador*,
clique em *Mais informações* > *Executar assim mesmo* (somente depois do passo
2). Siga o assistente com *Avançar*. Não precisa de administrador. Se um
antivírus bloquear o arquivo, não o desative: anote o nome da detecção.

![Instalador](images/after/installer.png)

## 4. Abrir

Menu Iniciar > **Live Delay Controller**. A janela abre e um ícone aparece na
bandeja, perto do relógio. Este guia também fica no menu Iniciar.

## 5. Assistente inicial

Na primeira vez abre um assistente de sete passos: idioma e tema, OBS,
plataformas, delay, atalhos, teste e resumo. Enquanto ele está aberto, **nada é
enviado às plataformas**, então o teste com o OBS é seguro. Para abri-lo de
novo, vá em *Sobre*.

![Assistente](images/after/wizard.png)

## 6. Configurar o OBS

Para não mexer no que já funciona, crie antes um perfil novo no OBS (menu
*Perfil* > *Novo*).

1. *Configurações* > *Transmissão*: serviço **Personalizado**.
2. **Servidor:** copie pelo botão *Copiar* do aplicativo
   (`rtmp://127.0.0.1:1935/live`).
3. **Chave:** qualquer texto, por exemplo `obs`. Não é a chave da plataforma.
4. *Saída* (modo avançado): H.264, **CBR**, **intervalo de keyframe 2 s**, áudio
   AAC. Para a Twitch, no máximo 6000 kbps. HEVC e AV1 não funcionam.
5. *Áudio*: 48 kHz, estéreo.
6. *Avançado* > *Atraso da transmissão*: **desligado**. Quem atrasa é este
   aplicativo.

Depois clique em *Iniciar transmissão* no OBS e confira **Recebendo do OBS** no
aplicativo.

![Página OBS](images/after/obs.png)

## 7. Adicionar destinos

Em *Plataformas* > *Adicionar plataforma*, escolha o serviço. O endereço do
servidor vem preenchido apenas para a Twitch; para as demais, copie do painel da
própria plataforma.

![Adicionar plataforma](images/after/add-platform.png)

## 8. Informar a chave de transmissão

Cole a chave **somente** nessa tela. Ela fica escondida (o botão do olho mostra
enquanto você digita), é guardada no Gerenciador de Credenciais do Windows e não
volta a ser exibida. Nunca a envie em conversas nem a mostre na live.

*Testar rede* confere se o servidor responde, sem publicar nada; não confere a
chave. Salvar um destino com as saídas paradas não começa a transmitir.

Com *Iniciar saídas quando o OBS transmitir* ligado (padrão), clicar em *Iniciar
transmissão* no OBS já envia para os destinos ativados.

![Plataformas](images/after/platforms.png)

## 9. Ajustar os delays

Em *Configurações* > *Transmissão*: delay padrão (30 s) e delay da proteção
(120 s). Os botões de delay são editados em *Controle de delay* > *Presets de
delay*. O **delay máximo** (300 s) fica em *Buffer*, limita
o delay comum e o da proteção e vale na próxima inicialização; aumente-o antes de
criar delays maiores.

![Configurações](images/after/settings.png)

## 10. Ativar a proteção contra stream sniping

Clique em **Proteger com 120 s** (ou `Ctrl+Alt+F11`). Nada do jogo mais novo que
esse delay é enviado; enquanto o buffer enche, o público vê a tela de transição.

- **Preparando proteção:** ainda não está completa.
- **Proteção ativa:** o delay está valendo neste computador.
- **Proteção degradada:** o delay vale, mas algum destino não está recebendo.

Sem vídeo chegando nem saindo, o estado volta a *preparando*: não há nada no ar
para proteger.

Com a proteção ligada, **nenhum comando comum reduz o delay**: botões de delay,
atalhos, script, Stream Deck e Streamer.bot podem aumentar, mas não diminuir.
Reduzir o mínimo ou desligar a proteção é uma ação separada, que o aplicativo
confirma antes. Aumentar o delay também aumenta o mínimo protegido.

O que já foi transmitido antes não pode ser recolhido, e cada plataforma ainda
soma a própria latência.

![Proteção ativa](images/after/overview-protected.png)

## 11. Ligar o delay durante a live

Use **Ativar delay**, os botões de segundos ou os atalhos:

| Atalho | Ação |
|---|---|
| `Ctrl+Alt+F6` / `F7` / `F8` | delay de 30 / 60 / 120 s |
| `Ctrl+Alt+F9` | voltar ao vivo |
| `Ctrl+Alt+F10` | alternar: liga de novo com o último delay usado |
| `Ctrl+Alt+F11` | proteção |

Com a proteção ligada, um atalho **não a desliga nem a reduz** sem você permitir:
`Ctrl+Alt+F9` e `Ctrl+Alt+F11` respondem com o aviso *Proteção mantida*. Para
permitir, marque **pode desativar a proteção** no atalho, em *Atalhos*. Pela
janela e por *Voltar ao vivo* na bandeja você continua podendo voltar ao vivo,
depois de confirmar.

Teste os atalhos antes no jogo em *Atalhos* > *Iniciar teste*. Aumentar o delay
repete o que o público já viu; sem proteção, enquanto acumula, ele ainda assiste
sem o delay novo.

![Visão geral](images/after/overview.png)

O botão no canto superior direito abre o **modo compacto**, que pode ficar sempre
no topo.

![Modo compacto](images/after/compact.png)

## 12. Voltar ao normal

Clique em **Voltar ao vivo** (`Ctrl+Alt+F9`). O trecho guardado é pulado.
*Desligar proteção* mantém o delay.

## Presets, perfis de atalhos e aparência

- Em *Controle de delay* > *Presets de delay* você cria, renomeia, duplica,
  reordena e apaga delays com nome, escolhe o padrão e o passo de aumentar e
  diminuir.
- Em *Atalhos* cada **perfil** tem os seus atalhos, e só o selecionado vale. Um
  atalho pode ser *Global* ou *No aplicativo* (só com a janela em foco). Ao
  gravar uma combinação que outro atalho do perfil já usa, aparece um aviso e é
  preciso mudar um deles para salvar. Um atalho global sem `Ctrl`, `Alt`,
  `Shift` ou `Win` tira a tecla do jogo: o aplicativo avisa.
- Em *Aparência* escolha ou crie temas de cores, com prévia, e importe ou exporte.
  Cores que deixariam o texto invisível não são salvas nem aplicadas; o editor
  usa sempre as cores originais, para você conseguir desfazer.

## Vídeo vertical

Desligado por padrão. Em *Configurações* > *Vídeo vertical (segunda entrada)*,
ligue, reabra o aplicativo e envie o vídeo vertical para o endereço mostrado.
Depois marque *Vídeo vertical* nos destinos que o recebem. Delay e proteção
valem para os dois vídeos. Detalhes em
[vídeo vertical e multistream](https://github.com/Y4GoD957/live-delay-controller/blob/main/docs/multistream-plugins.md).

## Stream Deck, Streamer.bot e chat

Tudo opcional e ajustado em *Configurações* > *Integrações*; cada programa
recebe só as permissões que você marcar. O plugin do Stream Deck vem com o
aplicativo, e o chat unificado, somente leitura, mostra o que o Streamer.bot
envia: o aplicativo não se conecta sozinho a nenhuma plataforma. *Janela
separada* abre o chat em uma janela própria, que continua aberta com a janela
principal escondida. Ainda **não
foram testados** com o software Stream Deck nem com o Streamer.bot reais.
Detalhes em [integrações](https://github.com/Y4GoD957/live-delay-controller/blob/main/docs/integrations.md).

## 13. Bandeja e encerramento

Fechar a janela **não** encerra a transmissão: o aplicativo continua na bandeja,
e o menu do ícone abre a janela, muda o delay e encerra. Para encerrar de
verdade, *Sair* nesse menu; com live no ar ele pede confirmação.

Em *Configurações* > *Inicialização e bandeja* você escolhe iniciar com o
Windows, iniciar minimizado, ocultar na bandeja ao minimizar ou fazer o fechar
da janela encerrar o aplicativo.

## 14. Atualizar

Escolha *Sair* na bandeja e execute o instalador novo. Configurações, destinos e
chaves são mantidos. O instalador se recusa a continuar com o aplicativo aberto,
para nunca derrubar uma live.

Há também *Sobre > Atualizações*:
escolha o canal (versões experimentais só se você marcar), verifique, baixe e
instale. O arquivo é conferido pelo SHA-256 publicado, e a instalação é recusada
com o OBS enviando vídeo, transmissão no ar ou proteção ativa. Nada é instalado
sem você confirmar.

Para desinstalar, use *Configurações do Windows* > *Aplicativos*. Ele pergunta se
deve apagar também configurações, registros e chaves; nesse caso as autorizações
de integrações também são apagadas. Se algo não puder ser apagado, um aviso diz
onde está. Respondendo *não*, tudo é mantido para a próxima instalação.

Quem apagou os dados com o **alpha.6 ou anterior** ficou com as autorizações de
integrações no computador. Se instalou de novo antes desta versão, abra
*Configurações* > *Integrações* e revogue as que não reconhecer.

### Backup das configurações

*Configurações > Backup das configurações* exporta suas
preferências para um arquivo e as importa de volta. O arquivo não leva chaves,
senha do OBS nem caminhos de arquivos. Destinos novos ou com outro endereço
entram desativados e pedem a chave. Se o arquivo de configuração se corromper, o
aplicativo restaura a última cópia boa, guarda o arquivo danificado e avisa.

### Editar as configurações em um lugar de cada vez

Nesta versão há um defeito conhecido ([#83](https://github.com/Y4GoD957/live-delay-controller/issues/83)). Em *Configurações* e *Controle de
delay*, uma alteração que você deixou sem salvar continua na tela quando você sai
e volta. Se nesse intervalo outra janela, outra aba do navegador ou um script
mudar as configurações, não aparece aviso, e *Salvar* grava os valores antigos por
cima.

**Atenção:** uma das opções que podem voltar ao valor antigo é o início
automático das transmissões. Se ela voltar ligada, depois de reiniciar o
aplicativo basta o OBS começar a transmitir para os destinos ativados receberem o
vídeo, sem nenhum clique e sem proteção.

Para evitar:

- não edite as configurações em dois lugares ao mesmo tempo;
- se algo pode ter mudado, clique em **Descartar** para recarregar os valores
  atuais e só então edite e salve;
- se aparecer o aviso *As configurações mudaram fora desta janela*, use
  **Descartar** (nessas duas páginas, reabrir a página não recarrega).

## 15. Problemas comuns

O botão de avisos no topo e a página *Registros* explicam o que aconteceu e o que
fazer.

| Sintoma | O que conferir |
|---|---|
| O aplicativo não abre | outro programa usando a porta 1935 ou 8750, ou outra cópia aberta |
| O OBS não conecta | aplicativo aberto; servidor igual ao mostrado na página *OBS* |
| Destino fica *reconectando* | chave, endereço, *Testar rede* e sua velocidade de upload |
| A mudança de delay demora | no OBS, intervalo de keyframe de 2 s |
| O delay não completa | em *Configurações* > *Buffer*, aumente o limite de memória |
| Imagem ou som da tela de transição recusados | use imagem com áreas lisas e som AAC com a mesma taxa e canais da live |
| Atalho não funciona no jogo | *Atalhos* > *Iniciar teste*; jogo como administrador pode reter a tecla |
| Sem notificações do Windows | ative em *Configurações* e desligue o *Não incomodar* |

Ao relatar um problema, informe a versão (*Sobre*), o que fez e exporte os
registros. Nunca inclua a chave de transmissão.
