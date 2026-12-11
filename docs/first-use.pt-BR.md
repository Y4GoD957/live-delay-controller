# Primeiro uso (pt-BR)

Versão alfa, para testes controlados. Nenhuma plataforma real foi testada: não
use numa transmissão importante.

As imagens são capturas do executável `0.1.0-alpha.2` em uma instância de teste,
com vídeo sintético e destinos locais de teste.

## 1. Baixar

Entre no GitHub com a sua conta e abra
<https://github.com/Y4GoD957/live-delay-controller/releases>. Baixe:

- `LiveDelayController-0.1.0-alpha.2-setup.exe` (recomendado) **ou**
  `...-portable.zip` (sem instalação);
- `SHA256SUMS.txt`.

## 2. Conferir o arquivo

No PowerShell, na pasta do download:

```powershell
Get-FileHash .\LiveDelayController-0.1.0-alpha.2-setup.exe -Algorithm SHA256
Get-Content .\SHA256SUMS.txt
```

Os dois códigos precisam ser iguais (maiúsculas ou minúsculas tanto faz). Se
forem diferentes, não execute.

## 3. Instalar

Execute o instalador. O programa não é assinado, então o Windows mostra *O
Windows protegeu o computador*: depois de conferir o código, clique em *Mais
informações > Executar assim mesmo*. Não precisa de administrador. Se um
antivírus bloquear, não o desative: anote a detecção.

Na versão portátil, extraia o ZIP e execute `LiveDelayController.exe`.

## 4. Abrir

Pelo menu Iniciar, *Live Delay Controller*. Aparece um ícone na bandeja (perto do
relógio) e a janela. Na primeira vez abre um **assistente** que leva pelos passos
abaixo e testa a conexão do OBS sem enviar nada às plataformas. Ele pode ser
reaberto na página *Sobre*.

![Visão geral](images/after/overview.png)

## 5 e 6. Configurar o OBS

Para não mexer no que já funciona, crie antes um perfil novo no OBS.

1. *Configurações > Transmissão*: serviço **Personalizado**.
2. **Servidor:** `rtmp://127.0.0.1:1935/live`
3. **Chave:** qualquer texto, por exemplo `obs`. (Não é a chave da plataforma.)
4. *Saída* (modo avançado): H.264, **CBR**, **intervalo de keyframe 2 s**, áudio
   AAC. Com Twitch, no máximo 6000 kbps. HEVC e AV1 não funcionam.
5. *Áudio*: 48 kHz, estéreo.
6. *Avançado > Atraso da transmissão*: **desligado**.

![Página OBS](images/after/obs.png)

## 7 e 8. Adicionar destinos e chaves

*Plataformas > Adicionar plataforma*. Escolha o modelo, confira a **URL do
servidor** no painel da própria plataforma e cole a **chave de transmissão**
somente nesta tela. A chave vai para o Gerenciador de Credenciais do Windows e não
volta a ser mostrada. Nunca a envie em conversas ou capturas de tela.

![Adicionar plataforma](images/after/add-platform.png)

*Testar rede* confere se o servidor responde; não confere a chave.

## 9. Ajustar os delays

*Configurações*: delay padrão (30 s), delay da proteção (120 s), os botões de
delay e o **delay máximo** (300 s). Para usar o botão de 600 s, aumente o máximo
e reinicie o aplicativo.

![Configurações](images/after/settings.png)

Depois clique em *Iniciar transmissão* no OBS. As saídas começam sozinhas.

## 10. Proteção anti stream sniping

Clique em **Proteger com 120 s** (ou `Ctrl+Alt+F11`). Nada do
jogo mais novo que o delay é enviado; enquanto não há conteúdo suficiente, o
público vê a tela de transição. O que já foi transmitido antes não pode ser
recolhido. Aparece *PROTEÇÃO ATIVA* quando está valendo.

## 11. Ativar delay durante o jogo

| Atalho | Ação |
|---|---|
| `Ctrl+Alt+F6` / `F7` / `F8` | delay de 30 / 60 / 120 s |
| `Ctrl+Alt+F9` | voltar ao vivo |
| `Ctrl+Alt+F10` | alternar |
| `Ctrl+Alt+F11` | proteção |

Ou use os botões da janela ou o menu da bandeja. Teste os atalhos antes no jogo
pelo *modo de teste* da página *Atalhos*.

![Controle de delay](images/after/delay.png)

Aumentar o delay repete o que o público já viu; sem proteção, enquanto acumula,
ele ainda vê sem o delay novo.

## 12. Voltar ao normal

**Voltar ao vivo** (`Ctrl+Alt+F9`). O trecho guardado é pulado. Desligar só a
proteção mantém o delay.

## 13. Bandeja

Fechar a janela **não** encerra a transmissão: o aplicativo continua na bandeja
(em *Configurações* é possível mudar; aí ele pergunta antes se houver live no ar).
Para começar sem janela, marque *Iniciar minimizado na bandeja*. Para encerrar de
verdade, *Sair* no menu da bandeja; durante uma transmissão ele pede
confirmação.

## 14. Logs

Página *Registros* (com busca, exportação e solução de problemas), ou o arquivo
`%APPDATA%\LiveDelayController\logs\ldc.log`. Não contêm chaves, mas leia antes
de compartilhar.

## 15. Se não conectar

| Sintoma | O que conferir |
|---|---|
| O aplicativo não abre | outro programa usando a porta 1935 ou 8750 |
| OBS: falha ao conectar | aplicativo aberto; servidor exatamente `rtmp://127.0.0.1:1935/live` |
| Destino fica *reconectando* | chave, URL, *Testar rede* e sua velocidade de upload; o erro aparece ao lado do destino |
| Mudança de delay demora | intervalo de keyframe deve ser 2 s |
| Atalho não funciona no jogo | modo de teste na página *Atalhos* |

## Atualizar do alpha.1

*Sair* na bandeja e execute o instalador novo. Configurações, destinos e chaves
são mantidos.

Próximo passo: [validar nas plataformas](manual-validation.pt-BR.md).
