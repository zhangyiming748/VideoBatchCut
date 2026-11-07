#!/bin/sh
# 按修改时间给文件夹内的文件重新编号命名：0001、0002 ... 9999，保留原扩展名。
# 用法: ./rename_files.sh "/data/videos"

set -eu

tab=$(printf '\t')
folder=${1:-}

if [ -z "$folder" ]; then
    echo "用法: $0 <文件夹路径>" >&2
    exit 2
fi

if [ ! -d "$folder" ]; then
    echo "错误: 文件夹不存在或不是目录: $folder" >&2
    exit 2
fi

# 选择 stat 参数格式：GNU coreutils 用 -c，BSD/macOS 用 -f
if stat -c '%Y' "$folder" >/dev/null 2>&1; then
    stat_gnu=1
else
    stat_gnu=0
fi

# 只取当前目录下的文件（不含子目录），按修改时间从早到晚排序，同一时间按路径排序
files=$(for f in "$folder"/*; do
    [ -f "$f" ] || continue
    if [ "$stat_gnu" -eq 1 ]; then
        stat -c "%Y${tab}%n" "$f"
    else
        stat -f "%m${tab}%n" "$f"
    fi
done | LC_ALL=C sort -n -t "$tab" -k1,1 -k2,2)

total=$(printf '%s\n' "$files" | awk 'NF { n++ } END { print n + 0 }')

if [ "$total" -eq 0 ]; then
    echo "文件夹内没有文件: $folder"
    exit 0
fi

if [ "$total" -gt 9999 ]; then
    echo "错误: 文件数量 $total 超过 9999，无法用 4 位编号" >&2
    exit 1
fi

tmp_tag=".__tmp_rename_$$_"
manifest=$(mktemp)
trap 'rm -f "$manifest"' EXIT

# 第一步：全部先改成临时名，避免编号之间互相覆盖（例如 0001 已存在）
idx=0
printf '%s\n' "$files" | while IFS= read -r line; do
    [ -n "$line" ] || continue
    path=$(printf '%s\n' "$line" | cut -f 2-)
    idx=$((idx + 1))

    base=${path##*/}
    ext=""
    case $base in
        *.*) ext=".${base##*.}" ;;
    esac

    mv "$path" "$folder/$tmp_tag$idx"
    printf '%s\n' "$idx$tab$ext" >> "$manifest"
done

# 第二步：临时名 -> 最终编号
while IFS= read -r line; do
    [ -n "$line" ] || continue
    idx=$(printf '%s\n' "$line" | cut -f 1)
    ext=$(printf '%s\n' "$line" | cut -f 2)
    new=$(printf '%04d%s' "$idx" "$ext")
    mv "$folder/$tmp_tag$idx" "$folder/$new"
    echo "$new"
done < "$manifest"

echo "完成，共重命名 $total 个文件"
