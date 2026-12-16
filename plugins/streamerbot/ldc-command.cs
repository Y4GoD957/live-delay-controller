// Live Delay Controller: run one command from Streamer.bot.
// Paste into a "Core > C# > Execute C# Code" sub-action.
//
// Global variable (persisted): ldcToken   the credential of this integration
//                              ldcAddress optional, default 127.0.0.1:8750
// Arguments (Set Argument):    ldcCommand for example delay.enable
//                              ldcSeconds, ldcPreset, ldcPage, ldcMode, optional
// On failure the action stops and ldcError says why.
using System;
using System.Collections.Generic;
using System.Net;
using System.Text;
using System.Text.RegularExpressions;

public class CPHInline
{
    public bool Execute()
    {
        string command;
        if (!CPH.TryGetArg("ldcCommand", out command) || !Regex.IsMatch(command ?? "", "^[a-zA-Z]+\\.[a-zA-Z]+$"))
            return Fail("set the ldcCommand argument, for example delay.toggle");

        var fields = new List<string>();
        string value;
        int seconds;
        if (CPH.TryGetArg("ldcSeconds", out value) && int.TryParse(value, out seconds) && seconds > 0)
            fields.Add("\"seconds\":" + seconds);
        if (CPH.TryGetArg("ldcPreset", out value) && !string.IsNullOrEmpty(value))
            fields.Add("\"preset\":" + Quote(value));
        if (CPH.TryGetArg("ldcPage", out value) && !string.IsNullOrEmpty(value))
            fields.Add("\"page\":" + Quote(value));
        if (CPH.TryGetArg("ldcMode", out value) && !string.IsNullOrEmpty(value))
            fields.Add("\"mode\":" + Quote(value));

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
                client.UploadString("http://" + address + "/api/commands/" + command, "{" + string.Join(",", fields.ToArray()) + "}");
            }
        }
        catch (WebException error)
        {
            var response = error.Response as HttpWebResponse;
            return Fail(response == null ? "the application is not answering" : "refused: HTTP " + (int)response.StatusCode);
        }
        return true;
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
