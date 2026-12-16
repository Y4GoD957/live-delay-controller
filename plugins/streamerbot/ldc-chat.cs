// Live Delay Controller: send one chat message to the unified chat.
// Paste into a "Core > C# > Execute C# Code" sub-action of an action triggered
// by a chat message.
//
// Global variable (persisted): ldcToken   credential with the Chat permission
//                              ldcAddress optional, default 127.0.0.1:8750
// Arguments (Set Argument):    ldcPlatform youtube, twitch, kick, facebook or other
//                              ldcAuthor   the variable with the sender's name
//                              ldcText     the variable with the message
// Without ldcAuthor or ldcText the arguments userName/user and message/rawInput
// are tried; check the names your trigger provides in Action History.
using System;
using System.Net;
using System.Text;
using System.Text.RegularExpressions;

public class CPHInline
{
    public bool Execute()
    {
        var platform = First("ldcPlatform");
        if (platform == "") platform = "other";
        var author = First("ldcAuthor", "userName", "user");
        var text = First("ldcText", "message", "rawInput");
        if (author == "" || text == "") return Fail("no author or message in the arguments");

        var token = CPH.GetGlobalVar<string>("ldcToken", true);
        if (string.IsNullOrEmpty(token))
            return Fail("create the ldcToken global variable with the credential shown by the application");
        var address = CPH.GetGlobalVar<string>("ldcAddress", true);
        if (string.IsNullOrEmpty(address)) address = "127.0.0.1:8750";
        // the credential is only ever sent to this computer
        if (!Regex.IsMatch(address, "^(127\\.0\\.0\\.1|localhost):[0-9]{1,5}$"))
            return Fail("ldcAddress must be an address of this computer");

        try
        {
            using (var client = new WebClient())
            {
                client.Proxy = null;
                client.Encoding = Encoding.UTF8;
                client.Headers[HttpRequestHeader.Authorization] = "Bearer " + token;
                client.UploadString("http://" + address + "/api/chat/messages",
                    "{\"platform\":" + Quote(platform) + ",\"author\":" + Quote(author) + ",\"text\":" + Quote(text) + "}");
            }
        }
        catch (WebException error)
        {
            var response = error.Response as HttpWebResponse;
            return Fail(response == null ? "the application is not answering" : "refused: HTTP " + (int)response.StatusCode);
        }
        return true;
    }

    private string First(params string[] names)
    {
        foreach (var name in names)
        {
            string value;
            if (CPH.TryGetArg(name, out value) && !string.IsNullOrEmpty(value)) return value;
        }
        return "";
    }

    private bool Fail(string why)
    {
        CPH.SetArgument("ldcError", why);
        return false;
    }

    private static string Quote(string text)
    {
        var quoted = new StringBuilder("\"");
        foreach (var c in text)
        {
            if (c == '"' || c == '\\') quoted.Append('\\').Append(c);
            else if (c < ' ') quoted.Append(' ');
            else quoted.Append(c);
        }
        return quoted.Append('"').ToString();
    }
}
