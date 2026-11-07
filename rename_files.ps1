<#
按修改时间给文件夹内的文件重新编号命名：0001、0002 ... 9999，保留原扩展名。
用法: .\rename_files.ps1 "D:\视频\待整理"
#>

param(
    [Parameter(Mandatory = $true, Position = 0)]
    [string]$Folder
)

$ErrorActionPreference = 'Stop'

if (-not (Test-Path -LiteralPath $Folder -PathType Container)) {
    Write-Error "文件夹不存在: $Folder"
    exit 1
}

# 只取当前目录下的文件（不含子目录），按修改时间从早到晚排序，同一时间按文件名排序
$items = @(Get-ChildItem -LiteralPath $Folder -File | Sort-Object LastWriteTime, Name)

if ($items.Count -eq 0) {
    Write-Host "文件夹内没有文件: $Folder"
    exit 0
}

if ($items.Count -gt 9999) {
    Write-Error "文件数量 $($items.Count) 超过 9999，无法用 4 位编号"
    exit 1
}

# 临时名前缀带 PID，避免与已有文件重名
$tag = "__tmp_rename_$PID" + "_"

# 第一步：全部先改成临时名，避免编号之间互相覆盖（例如 0001 已存在）
$plan = @()
for ($i = 0; $i -lt $items.Count; $i++) {
    $src = $items[$i]
    $ext = [System.IO.Path]::GetExtension($src.Name)
    $newName = '{0:D4}{1}' -f ($i + 1), $ext
    $tmpName = $tag + $i
    Rename-Item -LiteralPath $src.FullName -NewName $tmpName
    $plan += [pscustomobject]@{
        Temp = Join-Path $Folder $tmpName
        New  = $newName
        Old  = $src.Name
    }
}

# 第二步：临时名 -> 最终编号
foreach ($p in $plan) {
    Rename-Item -LiteralPath $p.Temp -NewName $p.New
    Write-Host ("{0} -> {1}" -f $p.Old, $p.New)
}

Write-Host "完成，共重命名 $($plan.Count) 个文件"
