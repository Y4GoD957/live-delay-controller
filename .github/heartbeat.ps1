# Posts one commit status a minute with numbers only (no names, keys or paths).
$n = 0
while ($true) {
    $n++
    $os = Get-CimInstance Win32_OperatingSystem
    $cpu = (Get-CimInstance Win32_Processor | Measure-Object LoadPercentage -Average).Average
    $text = "m=$n runnerCPU=$cpu free=$([int]($os.FreePhysicalMemory/1KB))"
    $csv = Join-Path $env:GITHUB_WORKSPACE "soak-$env:STEP/samples.csv"
    if (Test-Path $csv) {
        $lines = @(Get-Content $csv)
        if ($lines.Count -gt 1) {
            $s = @($lines[0], $lines[-1]) | ConvertFrom-Csv
            $text += " t=$($s.seconds) app=$($s.cpuPercent)% g=$($s.goroutines) priv=$($s.privateMB) buf=$($s.bufferSeconds)s $($s.state)/$($s.protection)"
        }
    }
    if ($text.Length -gt 140) { $text = $text.Substring(0, 140) }
    gh api "repos/$env:GITHUB_REPOSITORY/statuses/$env:GITHUB_SHA" -f state=success -f context=soak-heartbeat/$env:STEP -f "description=$text" *> $null
    Start-Sleep -Seconds 60
}
