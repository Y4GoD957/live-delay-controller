package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The Streamer.bot snippets are compiled with the .NET Framework compiler and
// run against the real application. Streamer.bot itself is replaced by a stub
// offering only the three calls the snippets use.

const cphStub = `using System;
using System.Collections.Generic;
public class CPHStub {
    public Dictionary<string, string> Args = new Dictionary<string, string>();
    public Dictionary<string, string> Globals = new Dictionary<string, string>();
    public bool TryGetArg<T>(string name, out T value) {
        string found;
        if (Args.TryGetValue(name, out found)) { value = (T)(object)found; return true; }
        value = default(T); return false;
    }
    public T GetGlobalVar<T>(string name, bool persisted) {
        string found;
        return Globals.TryGetValue(name, out found) ? (T)(object)found : default(T);
    }
    public void SetArgument(string name, object value) { Console.Error.WriteLine(name + ": " + value); }
}
public class CPHBase { public static CPHStub CPH = new CPHStub(); }
public static class Program {
    public static int Main(string[] args) {
        foreach (var arg in args) {
            var parts = arg.Split(new[] { '=' }, 2);
            if (parts[0].StartsWith("global:")) CPHBase.CPH.Globals[parts[0].Substring(7)] = parts[1];
            else CPHBase.CPH.Args[parts[0]] = parts[1];
        }
        return new CPHInline().Execute() ? 0 : 1;
    }
}
`

func buildSnippet(t *testing.T, name string) string {
	t.Helper()
	compiler := filepath.Join(os.Getenv("SystemRoot"), `Microsoft.NET\Framework64\v4.0.30319\csc.exe`)
	if _, err := os.Stat(compiler); err != nil {
		t.Skip("no .NET Framework compiler")
	}
	source, err := os.ReadFile(filepath.Join("..", "..", "plugins", "streamerbot", name+".cs"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	code := strings.Replace(string(source), "public class CPHInline", "public class CPHInline : CPHBase", 1)
	for file, content := range map[string]string{"snippet.cs": code, "stub.cs": cphStub} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	build := exec.Command(compiler, "/nologo", "/warnaserror", "/out:snippet.exe", "snippet.cs", "stub.cs")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compile %s: %v\n%s", name, err, out)
	}
	return filepath.Join(dir, "snippet.exe")
}

func TestStreamerbotSnippets(t *testing.T) {
	command, chat := buildSnippet(t, "ldc-command"), buildSnippet(t, "ldc-chat")
	app := startApp(t, nil)
	var issued struct{ Token string }
	if err := app.call("POST", "integrations", map[string]any{
		"name": "Streamer.bot", "type": "streamerbot", "scopes": []string{"read", "delay", "chat"},
	}, &issued); err != nil {
		t.Fatal(err)
	}
	run := func(exe string, args ...string) error {
		all := append([]string{"global:ldcToken=" + issued.Token, "global:ldcAddress=" + app.api}, args...)
		out, err := exec.Command(exe, all...).CombinedOutput()
		if err != nil {
			t.Log(strings.TrimSpace(string(out)))
		}
		return err
	}

	if err := run(command, "ldcCommand=delay.preset", "ldcPreset=p60"); err != nil {
		t.Fatal("preset command:", err)
	}
	var delay struct{ RequestedSeconds float64 }
	if err := app.call("GET", "delay", nil, &delay); err != nil || delay.RequestedSeconds != 60 {
		t.Fatalf("delay after the preset: %v, %v", delay.RequestedSeconds, err)
	}
	if run(command, "ldcCommand=delay.live") == nil {
		t.Error("returned to live without the sensitive permission")
	}
	if run(command, "ldcCommand=delay.disable", "global:ldcAddress=example.com:80") == nil {
		t.Error("the credential could be sent to another computer")
	}

	if err := app.call("PUT", "settings", map[string]any{"chat": map[string]any{"enabled": true, "fontSize": 14, "history": 100}}, nil); err != nil {
		t.Fatal(err)
	}
	const message = `quote " backslash \ accent é`
	if err := run(chat, "ldcPlatform=twitch", "userName=viewer", "message="+message); err != nil {
		t.Fatal("chat:", err)
	}
	var feed struct {
		Messages []struct{ Platform, Author, Text string }
	}
	if err := app.call("GET", "chat?after=0", nil, &feed); err != nil {
		t.Fatal(err)
	}
	if len(feed.Messages) != 1 || feed.Messages[0].Text != message || feed.Messages[0].Author != "viewer" {
		t.Fatalf("chat feed: %+v", feed.Messages)
	}
}

func TestControlScriptPresetsAndState(t *testing.T) {
	shell, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("PowerShell 7 not found")
	}
	app := startApp(t, nil)
	run := func(args ...string) string {
		cmd := exec.Command(shell, append([]string{"-NoProfile", "-File", filepath.Join("..", "..", "scripts", "ldc-control.ps1")}, args...)...)
		cmd.Env = append(os.Environ(), "LDC_API_URL=http://"+app.api, "LDC_TOKEN="+app.token)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	run("preset", "60")
	if got := run("state"); !strings.Contains(got, "60") {
		t.Errorf("state after the preset: %s", got)
	}
	run("disable")
	if got := strings.TrimSpace(run("delay")); got != "0" {
		t.Errorf("delay after disabling: %q", got)
	}
}
