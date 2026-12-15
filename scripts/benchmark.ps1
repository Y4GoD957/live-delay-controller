<#
.SYNOPSIS
Measures CPU and memory of the controller relaying a synthetic stream to local
RTMP servers. Nothing leaves this computer.

.DESCRIPTION
For each case a second controller instance per destination plays the platform,
FFmpeg plays OBS, and the process under test is sampled. FFmpeg's own encoding
cost is not included. Temporary platforms and their fake stream keys are removed
afterwards.

-Features adds optional load to each case, to compare with the same case without
it: 'vertical' publishes a second, portrait video to one more destination,
'chat' turns the chat on and feeds it 20 messages a second, and 'surfaces'
follows the state the way two control surfaces do. 'chat' and 'surfaces' need
PowerShell 7.
#>
param(
    [string]$Binary = "$PSScriptRoot\..\bin\ldc.exe",
    [int]$Seconds = 60,
    [int]$DelaySeconds = 30,
    # resolution, frame rate, video Mbps, destinations
    [string[]]$Cases = @('1280x720,60,6,1', '1920x1080,60,6,1', '1920x1080,60,8,3', '1920x1080,60,12,3'),
<<<<<<< HEAD
    [ValidateSet('vertical', 'chat', 'surfaces')][string[]]$Features = @()
=======
    [ValidateSet('vertical', 'chat', 'surfaces')][string[]]$Features = @(),
    # return the results as objects, for another script, instead of printing them
    [switch]$PassThru
>>>>>>> origin/develop
)

$ErrorActionPreference = 'Stop'
$Binary = (Resolve-Path $Binary).Path
$work = Join-Path ([IO.Path]::GetTempPath()) "ldc-bench-$PID"
$cores = [Environment]::ProcessorCount
# Windows counts CPU time by sampling at clock ticks, which misjudges a process
# that wakes on timers by several times. Cycles are counted exactly.
Add-Type -Namespace Ldc -Name Native -MemberDefinition @'
[DllImport("kernel32.dll")] public static extern bool QueryProcessCycleTime(System.IntPtr process, out ulong cycles);
'@
function Get-Cycles($process) {
    $cycles = [uint64]0
    if (-not [Ldc.Native]::QueryProcessCycleTime($process.Handle, [ref]$cycles)) { throw 'cannot read the cycle count' }
    $cycles
}

function Start-Controller([string]$Name, [int]$Rtmp, [int]$Api, [bool]$AutoStart) {
    $dir = Join-Path $work $Name
    New-Item -ItemType Directory -Force $dir | Out-Null
    $config = @{
        ingestAddress = "127.0.0.1:$Rtmp"; apiAddress = "127.0.0.1:$Api"; hotkeys = @()
        autoStartOutputs = $AutoStart; maxDelaySeconds = [Math]::Max($DelaySeconds, 60)
        defaultDelaySeconds = 30
    }
    if ($Name -eq 'main' -and $Features -contains 'vertical') { $config.vertical = @{ enabled = $true; address = '127.0.0.1:19459' } }
    if ($Name -eq 'main' -and $Features -contains 'chat') { $config.chat = @{ enabled = $true; history = 200; fontSize = 14 } }
    $config | ConvertTo-Json | Set-Content "$dir\config.json"
    $process = Start-Process $Binary -ArgumentList '-config', "`"$dir\config.json`"", '-no-tray', '-no-hotkeys' `
        -PassThru -WindowStyle Hidden -RedirectStandardOutput "$dir\out.txt" -RedirectStandardError "$dir\err.txt"
    foreach ($attempt in 1..50) {
        try { Invoke-RestMethod "http://127.0.0.1:$Api/api/health" | Out-Null; break } catch { Start-Sleep -Milliseconds 100 }
    }
    @{ Process = $process; Headers = @{ Authorization = "Bearer $((Get-Content "$dir\api-token").Trim())" }; Url = "http://127.0.0.1:$Api/api" }
}

$results = foreach ($case in $Cases) {
    $size, $fps, $mbps, $count = $case -split ','
    $processes = @()
    $platforms = @()
    $main = $null
    $jobs = @()
    try {
        $main = Start-Controller 'main' 19460 18860 $true
        $processes += $main.Process
        foreach ($i in 1..[int]$count) {
            $processes += (Start-Controller "sink$i" (19460 + $i) (18860 + $i) $false).Process
            $body = @{ name = "sink$i"; url = "rtmp://127.0.0.1:$(19460 + $i)/live"; streamKey = 'benchmark-fake-key'; enabled = $true } | ConvertTo-Json
            $platforms += (Invoke-RestMethod -Method Post "$($main.Url)/platforms" -Headers $main.Headers -Body $body).id
        }

        $gop = 2 * [int]$fps
        $ffmpeg = "-hide_banner -loglevel error -re -f lavfi -i testsrc2=size=${size}:rate=$fps " +
        "-f lavfi -i anoisesrc=sample_rate=48000:amplitude=0.2 -c:v libx264 -preset ultrafast -pix_fmt yuv420p " +
        "-b:v ${mbps}M -minrate ${mbps}M -maxrate ${mbps}M -bufsize ${mbps}M -x264-params nal-hrd=cbr " +
        "-g $gop -keyint_min $gop -sc_threshold 0 -c:a aac -b:a 160k -ac 2 -f flv rtmp://127.0.0.1:19460/live/bench"
        $processes += Start-Process ffmpeg -ArgumentList $ffmpeg -PassThru -WindowStyle Hidden

        if ($Features -contains 'vertical') {
            $i = [int]$count + 1
            $processes += (Start-Controller "sink$i" (19460 + $i) (18860 + $i) $false).Process
            $body = @{ name = 'tall'; url = "rtmp://127.0.0.1:$(19460 + $i)/live"; streamKey = 'benchmark-fake-key'; enabled = $true; vertical = $true } | ConvertTo-Json
            $platforms += (Invoke-RestMethod -Method Post "$($main.Url)/platforms" -Headers $main.Headers -Body $body).id
            $w, $h = $size -split 'x'
            $tall = $ffmpeg.Replace("size=$size", "size=${h}x$w").Replace('rtmp://127.0.0.1:19460/live/bench', 'rtmp://127.0.0.1:19459/live/tall')
            $processes += Start-Process ffmpeg -ArgumentList $tall -PassThru -WindowStyle Hidden
        }
        if ($Features -contains 'chat') {
            $jobs += Start-ThreadJob -ArgumentList $main.Url, $main.Headers {
                param($url, $headers)
                $body = @{ platform = 'twitch'; author = 'viewer'; text = 'benchmark message ' * 4 } | ConvertTo-Json
                while ($true) {
                    Invoke-RestMethod -Method Post "$url/chat/messages" -Headers $headers -Body $body | Out-Null
                    Start-Sleep -Milliseconds 50
                }
            }
        }
        if ($Features -contains 'surfaces') {
            foreach ($n in 1..2) {
                $jobs += Start-ThreadJob -ArgumentList $main.Url, $main.Headers {
                    param($url, $headers)
                    $revision = ''
                    while ($true) { $revision = (Invoke-RestMethod "$url/integration/state?since=$revision" -Headers $headers).revision }
                }
            }
        }

        Start-Sleep 5
        Invoke-RestMethod -Method Post "$($main.Url)/delay/set" -Headers $main.Headers -Body (@{ seconds = $DelaySeconds } | ConvertTo-Json) | Out-Null
        Start-Sleep ($DelaySeconds + 5)

        $main.Process.Refresh()
        $cpuStart = $main.Process.TotalProcessorTime
        $cycleStart = Get-Cycles $main.Process
        $clock = [Diagnostics.Stopwatch]::StartNew()
        Start-Sleep $Seconds
        $main.Process.Refresh()
        $cpu = ($main.Process.TotalProcessorTime - $cpuStart).TotalSeconds / $clock.Elapsed.TotalSeconds
        $cycles = ((Get-Cycles $main.Process) - $cycleStart) / $clock.Elapsed.TotalSeconds / 1e6

        $status = Invoke-RestMethod "$($main.Url)/status" -Headers $main.Headers
        [pscustomobject]@{
            Features      = $Features -join ','
            Video         = "$size@$fps ${mbps}Mbps"
            Destinations  = [int]$count
            DelaySeconds  = [Math]::Round($status.delay.appliedSeconds, 1)
            State         = $status.delay.state
            McyclesPerSec = [Math]::Round($cycles, 1)
            CpuOneCore    = '{0:N1} %' -f ($cpu * 100)
            CpuTotal      = '{0:N2} %' -f ($cpu * 100 / $cores)
            WorkingSetMB  = [int]($main.Process.WorkingSet64 / 1MB)
            PeakMB        = [int]($main.Process.PeakWorkingSet64 / 1MB)
            BufferMB      = [int]($status.buffer.bytes / 1MB)
            BufferSeconds = [int]$status.buffer.seconds
            Dropped       = ($status.platforms | Measure-Object dropped -Sum).Sum
            Reconnects    = ($status.platforms | ForEach-Object { $_.connections - 1 } | Measure-Object -Sum).Sum
        }
    }
    finally {
        $jobs | Remove-Job -Force
        foreach ($id in $platforms) {
            try { Invoke-RestMethod -Method Delete "$($main.Url)/platforms/$id" -Headers $main.Headers | Out-Null }
            catch { Write-Warning "could not remove benchmark platform ${id}: $_" }
        }
        # only the processes started above
        foreach ($p in $processes) { Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue }
        Start-Sleep 1
        Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
    }
}

if ($PassThru) { $results } else { $results | Format-List }
