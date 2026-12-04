$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

Write-Host "==> go vet"
go vet ./...

Write-Host "==> go test"
go test ./...

Write-Host "==> go build"
go build -trimpath -ldflags "-H=windowsgui -s -w" -o sketchshot.exe ./cmd/sketchshot

Write-Host "==> done: sketchshot.exe"
Get-Item .\sketchshot.exe | Select-Object Name, @{n='MB';e={[math]::Round($_.Length/1MB,2)}} | Format-Table -AutoSize
