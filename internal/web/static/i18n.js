"use strict";

// Each entry is [pt-BR, en].
const MESSAGES = {
  "nav.overview": ["Visão geral", "Overview"],
  "nav.delay": ["Controle de delay", "Delay control"],
  "nav.platforms": ["Plataformas", "Platforms"],
  "nav.obs": ["OBS", "OBS"],
  "nav.transition": ["Tela de transição", "Transition screen"],
  "nav.hotkeys": ["Atalhos", "Hotkeys"],
  "nav.performance": ["Desempenho", "Performance"],
  "nav.logs": ["Logs", "Logs"],
  "nav.settings": ["Configurações", "Settings"],
  "nav.about": ["Sobre", "About"],
  "nav.main": ["Navegação principal", "Main navigation"],
  "nav.collapse": ["Recolher menu", "Collapse menu"],
  "group.stream": ["Transmissão", "Stream"],
  "group.setup": ["Configuração", "Setup"],
  "group.system": ["Sistema", "System"],

  "bar.engine": ["Motor ativo", "Engine running"],
  "bar.engineLost": ["Motor sem resposta", "Engine not responding"],
  "bar.video": ["Vídeo do OBS chegando", "Receiving OBS video"],
  "bar.noVideo": ["Sem vídeo do OBS", "No OBS video"],
  "bar.destinations": ["Destinos: {connected} de {enabled}", "Destinations: {connected} of {enabled}"],
  "bar.delay": ["Delay local: {delay}", "Local delay: {delay}"],
  "bar.local": ["Processamento local", "Local processing"],
  "pill.broadcasting": ["Transmitindo", "Broadcasting"],
  "copied": ["Copiado.", "Copied."],
  "copyFailed": ["Não foi possível copiar.", "Could not copy."],
  "error.command": ["O comando não foi aplicado:", "The command was not applied:"],

  "mode.offline": ["SEM SINAL", "NO SIGNAL"],
  "mode.normal": ["AO VIVO (SEM DELAY)", "NORMAL"],
  "mode.buffering": ["ACUMULANDO", "BUFFERING"],
  "mode.delayed": ["DELAY ATIVO", "DELAY ACTIVE"],
  "mode.transition": ["TRANSIÇÃO", "TRANSITIONING"],
  "mode.arming": ["ARMANDO PROTEÇÃO", "ARMING PROTECTION"],
  "mode.protected": ["PROTEÇÃO ATIVA", "PROTECTION ACTIVE"],
  "mode.degraded": ["PROTEÇÃO DEGRADADA", "DEGRADED"],
  "mode.error": ["ERRO", "ERROR"],

  "overview.enforced": ["delay aplicado neste computador", "delay enforced by this computer"],
  "overview.requested": ["Delay pedido", "Requested delay"],
  "overview.buffered": ["No buffer", "Buffered"],
  "overview.remaining": ["Falta para aplicar", "Time until applied"],
  "overview.onAir": ["No ar", "On air"],
  "overview.exposed": ["Jogo ao vivo exposto", "Live gameplay exposed"],
  "overview.receiving": ["Plataformas recebendo", "Platforms receiving"],
  "overview.stream": ["Transmissão", "Stream"],
  "overview.uptime": ["Tempo no ar", "Uptime"],
  "overview.active": ["Plataformas conectadas", "Connected platforms"],
  "overview.events": ["Avisos e reconexões recentes", "Recent warnings and reconnections"],
  "overview.localOnly": [
    "Este é o delay aplicado aqui. Cada plataforma ainda soma a própria latência.",
    "This is the delay applied here. Each platform adds its own latency on top."],

  "air.game": ["Jogo", "Gameplay"],
  "air.screen": ["Tela de transição", "Transition screen"],
  "air.nothing": ["Nada", "Nothing"],
  "yes": ["SIM", "YES"],
  "no": ["Não", "No"],
  "all": ["Todas", "All"],
  "notAll": ["Não todas", "Not all"],

  "action.protect": ["Ativar proteção anti stream sniping", "Activate stream sniping protection"],
  "action.unprotect": ["Desligar proteção (mantém o delay)", "Turn protection off (keeps delay)"],
  "action.enable": ["Ativar delay", "Enable delay"],
  "action.decrease": ["− Menos", "− Less"],
  "action.increase": ["+ Mais", "+ More"],
  "action.toggle": ["Alternar", "Toggle"],
  "action.live": ["Voltar ao vivo", "Return to live"],
  "action.save": ["Salvar", "Save"],
  "action.cancel": ["Cancelar", "Cancel"],
  "action.confirm": ["Confirmar", "Confirm"],
  "saved": ["Salvo.", "Saved."],

  "delay.title": ["Delay", "Delay"],
  "delay.custom": ["Personalizado (segundos)", "Custom (seconds)"],
  "delay.apply": ["Aplicar", "Apply"],
  "delay.applyProtected": ["Aplicar com proteção", "Apply with protection"],
  "delay.rewind": [
    "Aumentar o delay repete o que o público já viu; reduzir pula o trecho guardado para sempre. A troca acontece no próximo keyframe. No modo ACUMULANDO sem proteção, o público ainda vê a transmissão SEM o delay novo.",
    "Adding delay replays what viewers already saw; removing it skips the buffered part for good. Changes apply on the next keyframe. While BUFFERING without protection, viewers still see the stream WITHOUT the new delay."],
  "delay.protection": [
    "Com a proteção, nenhum trecho do jogo mais novo que o delay pedido é enviado: enquanto não houver conteúdo suficiente, vai a tela de transição.",
    "With protection, no gameplay younger than the requested delay is sent: until enough is buffered, the transition screen goes out instead."],
  "delay.published": [
    "O que já foi transmitido antes de ativar não pode ser recolhido.",
    "What was sent before activating cannot be taken back."],

  "platform.name": ["Nome", "Name"],
  "platform.server": ["Servidor", "Server"],
  "platform.status": ["Estado", "Status"],
  "platform.bitrate": ["Bitrate", "Bitrate"],
  "platform.dropped": ["Descartados", "Dropped"],
  "platform.add": ["Adicionar plataforma", "Add platform"],
  "platform.edit": ["Editar", "Edit"],
  "platform.remove": ["Remover", "Remove"],
  "platform.enable": ["Ativar", "Enable"],
  "platform.disable": ["Desativar", "Disable"],
  "platform.test": ["Testar rede", "Test network"],
  "platform.disabled": ["desativada", "disabled"],
  "platform.none": ["Nenhuma plataforma configurada.", "No platforms configured yet."],
  "platform.noKey": ["sem chave salva", "no stream key stored"],
  "platform.start": ["Iniciar saídas", "Start output"],
  "platform.stop": ["Parar saídas", "Stop output"],
  "platform.emergency": ["Parada de emergência", "Emergency stop"],
  "platform.testHint": [
    "“Testar rede” só verifica se o servidor responde (e o certificado, em RTMPS). Não publica nada e não confere a chave.",
    "“Test network” only checks that the server answers (and its certificate, for RTMPS). It publishes nothing and does not check the key."],
  "platform.reachable": ["Servidor acessível em", "Server reachable in"],
  "platform.preset": ["Modelo", "Preset"],
  "platform.custom": ["RTMP/RTMPS personalizado", "Custom RTMP/RTMPS"],
  "platform.url": ["URL do servidor", "Server URL"],
  "platform.key": ["Chave de transmissão", "Stream key"],
  "platform.keepKey": ["vazio mantém a chave salva", "leave empty to keep the stored key"],
  "platform.reveal": ["Mostrar a chave ao digitar", "Show key while typing"],
  "platform.enabled": ["Ativada", "Enabled"],
  "platform.hint": [
    "Confirme o endereço no painel da própria plataforma. As chaves ficam no Gerenciador de Credenciais do Windows e nunca voltam para esta tela.",
    "Confirm the address in the platform's own dashboard. Keys are stored in Windows Credential Manager and are never sent back to this page."],
  "platform.addTitle": ["Adicionar plataforma", "Add platform"],
  "platform.editTitle": ["Editar plataforma", "Edit platform"],
  "confirm.remove": ["Remover esta plataforma e apagar a chave salva? A transmissão nela termina.", "Remove this platform and delete its stored key? Its broadcast ends."],
  "confirm.stop": ["Parar as saídas? A transmissão termina em todas as plataformas.", "Stop output? The broadcast ends on every platform."],
  "confirm.emergency": ["PARADA DE EMERGÊNCIA: cortar a transmissão em todas as plataformas agora?", "EMERGENCY STOP: cut the broadcast on every platform right now?"],

  "pill.obsWaiting": ["Sem vídeo do OBS", "No video from OBS"],
  "pill.obsReceiving": ["Recebendo do OBS", "Receiving from OBS"],
  "pill.outputsOn": ["Saídas ligadas", "Outputs running"],
  "pill.outputsOff": ["Saídas paradas", "Outputs stopped"],

  "state.stopped": ["parada", "stopped"],
  "state.connecting": ["conectando", "connecting"],
  "state.connected": ["conectada", "connected"],
  "state.retrying": ["reconectando", "retrying"],
  "state.failed": ["falhou", "failed"],

  "obs.stream": ["Envio do vídeo", "Video input"],
  "obs.setup": ["No OBS: Configurações → Transmissão → Serviço “Personalizado”, com este servidor e qualquer chave:", "In OBS: Settings → Stream → Service “Custom”, with this server and any key:"],
  "obs.encoder": ["Saída: H.264 e AAC, CBR, intervalo de keyframe 2 s. Deixe o “Atraso da transmissão” do OBS desligado.", "Output: H.264 and AAC, CBR, keyframe interval 2 s. Leave OBS “Stream Delay” off."],
  "obs.enable": ["Conectar ao OBS WebSocket", "Connect to OBS WebSocket"],
  "obs.address": ["Endereço (somente este computador)", "Address (this computer only)"],
  "obs.password": ["Senha do WebSocket", "WebSocket password"],
  "obs.forget": ["Apagar a senha salva", "Delete the stored password"],
  "obs.automation": ["Aplicar as regras por cena", "Apply scene rules"],
  "obs.rules": ["Regras por cena", "Scene rules"],
  "obs.addRule": ["Adicionar regra", "Add rule"],
  "obs.ruleHint": [
    "Uma regra nunca desliga nem reduz uma proteção que você ativou manualmente. O aplicativo só lê o estado do OBS.",
    "A rule never turns off or reduces protection you activated yourself. The application only reads from OBS."],
  "obs.scene": ["Cena", "Scene"],
  "obs.disabled": ["Desativado", "Disabled"],
  "obs.connecting": ["Não conectado", "Not connected"],
  "obs.connected": ["Conectado ao OBS", "Connected to OBS"],
  "obs.streaming": ["transmitindo", "streaming"],
  "obs.recording": ["gravando", "recording"],
  "rule.live": ["Ao vivo", "Live"],
  "rule.delay": ["Delay", "Delay"],
  "rule.protect": ["Proteção", "Protection"],

  "transition.text": ["Texto", "Text"],
  "transition.color": ["Cor de fundo", "Background color"],
  "transition.logo": ["Logo PNG (caminho do arquivo, opcional)", "PNG logo (file path, optional)"],
  "transition.countdown": ["Mostrar contagem regressiva", "Show countdown"],
  "transition.startup": ["Mostrar também ao iniciar a live já com delay", "Also show when starting a stream with delay already set"],
  "transition.preview": ["Pré-visualizar", "Preview"],
  "transition.textColor": ["Cor do texto", "Text color"],
  "transition.textSize": ["Tamanho do texto (%)", "Text size (%)"],
  "transition.align": ["Alinhamento", "Alignment"],
  "transition.image": ["Imagem de fundo PNG, JPEG ou WebP (caminho, opcional)", "PNG, JPEG or WebP background (path, optional)"],
  "transition.audio": ["Som em loop, AAC .aac (caminho; vazio = mudo)", "Looping sound, AAC .aac (path; empty = muted)"],
  "align.left": ["Esquerda", "Left"],
  "align.center": ["Centro", "Center"],
  "align.right": ["Direita", "Right"],
  "transition.hint": [
    "Use imagens com áreas lisas: fotos detalhadas são recusadas. O som precisa ter a mesma taxa de amostragem e os mesmos canais da live (48 kHz estéreo no OBS padrão) e toca no volume do arquivo. Animação e vídeo ainda não são suportados.",
    "Use pictures with flat areas: detailed photographs are refused. The sound needs the sample rate and channels of the stream (48 kHz stereo by default in OBS) and plays at the file's volume. Animation and video are not supported yet."],

  "hotkey.add": ["Adicionar atalho", "Add shortcut"],
  "hotkey.keys": ["Teclas", "Keys"],
  "hotkey.seconds": ["segundos", "seconds"],
  "hotkey.active": ["ativo", "active"],
  "hotkey.test": ["Testar atalhos", "Test hotkeys"],
  "hotkey.testHint": [
    "Por 5 minutos os atalhos só tocam um som e aparecem aqui, sem mudar o delay. Ligue, vá para o jogo, aperte e volte. Com a transmissão no ar os atalhos agem normalmente.",
    "For 5 minutes the shortcuts only play a sound and show up here, without changing the delay. Turn it on, go to your game, press them and come back. While you are broadcasting they act as usual."],
  "hotkey.testStart": ["Iniciar teste", "Start test"],
  "hotkey.testStop": ["Encerrar teste", "End test"],
  "hotkey.hint": [
    "Clique no campo e pressione a combinação. O Windows entrega a combinação somente a este aplicativo: o jogo não a recebe. Letras e números exigem Ctrl, Alt ou Win.",
    "Click the field and press the combination. Windows delivers it only to this application: the game does not receive it. Letters and digits need Ctrl, Alt or Win."],
  "action.name.enable": ["Ativar delay", "Enable delay"],
  "action.name.disable": ["Voltar ao vivo", "Return to live"],
  "action.name.toggle": ["Alternar delay", "Toggle delay"],
  "action.name.protect": ["Alternar proteção", "Toggle protection"],
  "action.name.increase": ["Aumentar delay", "Increase delay"],
  "action.name.decrease": ["Diminuir delay", "Decrease delay"],

  "perf.cpu": ["CPU", "CPU"],
  "perf.memory": ["Memória do processo", "Process memory"],
  "perf.bufferMemory": ["Memória do buffer", "Buffer memory"],
  "perf.in": ["Entrada", "Incoming"],
  "perf.out": ["Saída total", "Total outgoing"],
  "perf.repairs": ["Reparos de timestamp / saltos", "Timestamp repairs / resyncs"],
  "perf.capacity": ["Buffer em relação ao delay máximo:", "Buffer relative to the maximum delay:"],
  "perf.gpu": ["O aplicativo não usa a GPU: o vídeo não é recodificado.", "The application does not use the GPU: video is not re-encoded."],

  "logs.hint": ["Últimos registros desta execução. Chaves e tokens nunca são registrados.", "Latest records of this run. Keys and tokens are never logged."],

  "settings.language": ["Idioma", "Language"],
  "settings.autostart": ["Iniciar com o Windows", "Start with Windows"],
  "settings.minimized": ["Iniciar minimizado na bandeja", "Start minimized to the tray"],
  "settings.notifications": ["Notificações do Windows (problemas sempre incluídos)", "Windows notifications (problems always included)"],
  "settings.notifyDelay": ["Avisar quando delay ou proteção ligam e desligam", "Notify when delay or protection go on and off"],
  "settings.notifyConnections": ["Avisar quedas e reconexões do OBS e dos destinos", "Notify about OBS and destination drops and reconnections"],
  "settings.sounds": ["Som ao usar um atalho", "Sound when a shortcut is used"],
  "settings.defaultDelay": ["Delay padrão (s)", "Default delay (s)"],
  "settings.protectionDelay": ["Delay da proteção (s)", "Protection delay (s)"],
  "settings.presets": ["Botões de delay (segundos, separados por vírgula)", "Delay buttons (seconds, comma separated)"],
  "settings.restart": ["Valem na próxima inicialização", "Applied on the next start"],
  "settings.autoOutputs": ["Iniciar saídas quando o OBS transmitir", "Start outputs when OBS streams"],
  "settings.maxDelay": ["Delay máximo (s)", "Maximum delay (s)"],
  "settings.maxMemory": ["Memória máxima do buffer (MB)", "Maximum buffer memory (MB)"],
  "settings.retryInitial": ["Primeira reconexão após (s)", "First reconnection after (s)"],
  "settings.retryMax": ["Intervalo máximo de reconexão (s)", "Longest reconnection interval (s)"],
  "settings.retryAttempts": ["Tentativas (0 = sem limite)", "Attempts (0 = unlimited)"],
  "settings.logLevel": ["Nível de log", "Log level"],

  "about.version": ["Versão", "Version"],
  "about.text": ["Controle de delay para transmissões com OBS Studio, sem reiniciar a live.", "Dynamic livestream delay for OBS Studio, without restarting the stream."],
  "about.limits": [
    "Versão experimental: YouTube, Twitch, Kick e Facebook ainda não foram verificados. Encerrar o aplicativo, desligar o Windows ou perder a internet interrompe a transmissão.",
    "Experimental version: YouTube, Twitch, Kick and Facebook have not been verified yet. Quitting the application, shutting down Windows or losing the network interrupts the broadcast."],

  "unreachable": [
    "Sem comunicação com o motor. Se ele foi reiniciado, abra o painel de novo pelo ícone na bandeja.",
    "Cannot reach the engine. If it was restarted, open the dashboard again from the tray icon."],

  // engine warnings
  "delay was reduced: the buffer memory limit cannot hold it": [
    "O delay foi reduzido: o limite de memória do buffer não comporta o pedido.",
    "Delay was reduced: the buffer memory limit cannot hold it."],
  "buffer memory limit is too low for the requested delay": [
    "O limite de memória do buffer é baixo demais para o delay pedido.",
    "The buffer memory limit is too low for the requested delay."],
  "the buffer memory limit cannot hold the protected delay": [
    "A memória do buffer não comporta o delay protegido: o jogo está retido.",
    "The buffer memory cannot hold the protected delay: gameplay is withheld."],
};

let language = "pt-BR";

function t(key) {
  const entry = MESSAGES[key];
  if (!entry) return key;
  return entry[language === "en" ? 1 : 0];
}

function translate(root = document) {
  document.documentElement.lang = language;
  // each attribute sets one property of the element
  for (const [attribute, apply] of [
    ["i18n", (node, value) => (node.textContent = value)],
    ["i18nAria", (node, value) => node.setAttribute("aria-label", value)],
    ["i18nTitle", (node, value) => (node.title = value)],
    ["i18nPlaceholder", (node, value) => (node.placeholder = value)],
  ]) {
    const name = "data-" + attribute.replace(/[A-Z]/g, (c) => "-" + c.toLowerCase());
    for (const node of root.querySelectorAll(`[${name}]`)) apply(node, t(node.getAttribute(name)));
  }
}
