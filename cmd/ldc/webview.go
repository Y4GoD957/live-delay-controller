package main

import (
	"fmt"

	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
)

// webViewText explains why the window cannot open and what each answer does.
// installed is the version of a runtime that is present but did not start.
func webViewText(language, installed string) string {
	english := language == "en"
	problem := "A janela do aplicativo precisa do Microsoft Edge WebView2, que não foi encontrado neste computador."
	if english {
		problem = "The application window needs the Microsoft Edge WebView2 runtime, which was not found on this computer."
	}
	if installed != "" {
		problem = fmt.Sprintf("O Microsoft Edge WebView2 (versão %s) não conseguiu iniciar. Reinstalá-lo costuma resolver.", installed)
		if english {
			problem = fmt.Sprintf("The Microsoft Edge WebView2 runtime (version %s) could not start. Installing it again usually helps.", installed)
		}
	}
	if english {
		return problem + "\n\nThe controller keeps running in the tray.\n\n" +
			"Yes: open Microsoft's download page (free). Then open the window again.\n" +
			"No: use your browser instead, for now.\n" +
			"Cancel: do nothing.\n\n" +
			"If the installation is blocked on this computer, choose No."
	}
	return problem + "\n\nO controlador continua funcionando na bandeja.\n\n" +
		"Sim: abrir a página de download da Microsoft (gratuito). Depois, abra a janela de novo.\n" +
		"Não: usar o navegador como alternativa, por enquanto.\n" +
		"Cancelar: não fazer nada.\n\n" +
		"Se a instalação for bloqueada neste computador, escolha Não."
}

// withoutWebView lets the user decide what to do when the window cannot open.
// Nothing is downloaded or run by the application.
func withoutWebView(language, dashboard string) error {
	switch desktop.Choose(appName, webViewText(language, desktop.WebViewVersion())) {
	case desktop.Yes:
		return openBrowser(desktop.WebViewDownload)
	case desktop.No:
		return openBrowser(dashboard)
	}
	return nil
}
