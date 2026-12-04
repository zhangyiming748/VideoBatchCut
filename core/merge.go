package core

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"VideoBatchCut/ffmpeg"

	"github.com/zhangyiming748/GracefullyExit"
	"github.com/zhangyiming748/finder"
)

/*
Merge 遍历根目录下的每一个文件夹，把同一文件夹内同名的视频文件和字幕文件配对，内嵌字幕：
  - 原视频已是 MP4 时，视频/音频直接复制，仅字幕转 mov_text；
  - 原视频是非 MP4 时，转成 MP4（编码器由硬件自动选 NVENC / VideoToolbox / QSV / AMF / CPU）
    再内嵌字幕，输出文件扩展名统一变成 .mp4，原非 MP4 源文件在成功后删除。

配对严格限定在"同一个文件夹"内：A/01.wmv 只会与 A/01.srt 配对，不会与 B/01.srt 混淆。
视频支持：.mp4 .mkv .wmv .avi .mov .flv .webm .ts .m4v .mpg .mpeg .m2ts .3gp .asf
字幕支持：.srt .ass .ssa .vtt .sub

内嵌成功后删除外部字幕；内嵌失败时保留字幕以便排查或重试。
*/
func Merge(root string) {
	folders := finder.FindAllFolders(root)
	for _, folder := range folders {
		videos, srts := collectPairs(folder)
		for name, videoPath := range videos {
			srtPath, ok := srts[name]
			if !ok {
				log.Printf("文件夹%s中的%s没有同名字幕，跳过\n", folder, name)
				continue
			}
			if err := ffmpeg.MergeSubtitle(videoPath, srtPath); err != nil {
				// 内嵌失败：保留外部字幕，方便排查或重试
				log.Printf("文件夹%s中%s合并字幕失败，跳过并保留字幕: %v\n", folder, name, err)
				continue
			}
			// 内嵌成功：删除外部字幕；删除失败仅记录日志，不影响已完成的内嵌结果
			if err := os.Remove(srtPath); err != nil {
				log.Printf("删除字幕文件%s失败: %v\n", srtPath, err)
			}
			if GracefullyExit.ShouldExit() {
				log.Println("收到退出信号，结束任务")
				os.Exit(0)
			}
		}
	}
	log.Println("字幕内嵌任务全部完成")
}

// collectPairs 收集指定文件夹"直接包含"（不递归子文件夹）的视频文件和字幕文件，
// 以不含扩展名的文件名为键。扩展名大小写不敏感。
// 同一文件夹内出现多个同名同类文件时打印警告，以先出现的为准。
func collectPairs(folder string) (videos map[string]string, srts map[string]string) {
	videos = make(map[string]string)
	srts = make(map[string]string)
	entries, err := os.ReadDir(folder)
	if err != nil {
		log.Printf("读取文件夹%s失败: %v\n", folder, err)
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		fullPath := filepath.Join(folder, entry.Name())
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		switch {
		case isVideoExt(ext):
			if exist, dup := videos[name]; dup {
				log.Printf("警告 文件夹%s中存在多个同名视频: %s 和 %s\n", folder, exist, fullPath)
				continue
			}
			videos[name] = fullPath
		case isSubExt(ext):
			if exist, dup := srts[name]; dup {
				log.Printf("警告 文件夹%s中存在多个同名字幕: %s 和 %s\n", folder, exist, fullPath)
				continue
			}
			srts[name] = fullPath
		}
	}
	return
}

var videoExts = map[string]bool{
	".mp4": true, ".mkv": true, ".wmv": true, ".avi": true,
	".mov": true, ".flv": true, ".webm": true, ".ts": true,
	".m4v": true, ".mpg": true, ".mpeg": true, ".m2ts": true,
	".3gp": true, ".asf": true,
}

var subExts = map[string]bool{
	".srt": true, ".ass": true, ".ssa": true, ".vtt": true, ".sub": true,
}

func isVideoExt(ext string) bool { return videoExts[ext] }
func isSubExt(ext string) bool  { return subExts[ext] }

// MergeMulti 是 --multi 开关启用的多字幕流程：
//   - 递归遍历 root 下所有文件夹，只处理每个文件夹当前层的 MP4；
//   - 按“视频主干名”配对外部 SRT：base.srt / base.eng.srt 为英文，base.zh-CN.srt / base.chi.srt 等为中文；
//   - 有几条嵌几条，英文在前、中文在后，源视频自带字幕保留；
//   - 输出 base_softsub.mp4，原视频与外部字幕全部保留；
//   - 输出已存在时跳过，便于重复执行。
func MergeMulti(root string) {
	folders := finder.FindAllFolders(root)
	for _, folder := range folders {
		entries, err := os.ReadDir(folder)
		if err != nil {
			log.Printf("读取文件夹%s失败: %v\n", folder, err)
			continue
		}

		// 先收集当前目录可作为输入的 MP4 主干名（排除已生成的 _softsub / 临时文件）
		videoStems := make(map[string]bool)
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".mp4") {
				continue
			}
			stem := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			lower := strings.ToLower(stem)
			if strings.HasSuffix(lower, "_softsub") || strings.HasSuffix(lower, "_mergetmp") {
				continue
			}
			videoStems[stem] = true
		}

		// 收集当前目录的 SRT，按视频主干名分组：name -> 语言 -> 路径
		subsByVideo := make(map[string]map[string]string)
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".srt") {
				continue
			}
			fileName := entry.Name()
			stem := strings.TrimSuffix(fileName, filepath.Ext(fileName))
			videoName, lang, ok := matchSRTToVideo(stem, videoStems)
			if !ok {
				continue
			}
			if subsByVideo[videoName] == nil {
				subsByVideo[videoName] = make(map[string]string)
			}
			if exist := subsByVideo[videoName][lang]; exist != "" {
				log.Printf("警告 文件夹%s中视频%s存在多个%s字幕，保留 %s，忽略 %s\n",
					folder, videoName, lang, exist, filepath.Join(folder, fileName))
				continue
			}
			subsByVideo[videoName][lang] = filepath.Join(folder, fileName)
		}

		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".mp4") {
				continue
			}
			fileName := entry.Name()
			stem := strings.TrimSuffix(fileName, filepath.Ext(fileName))
			// 已经生成的成品和临时文件不能再次作为输入
			if strings.HasSuffix(strings.ToLower(stem), "_softsub") ||
				strings.HasSuffix(strings.ToLower(stem), "_mergetmp") {
				continue
			}

			langSubs := subsByVideo[stem]
			if len(langSubs) == 0 {
				continue
			}

			videoPath := filepath.Join(folder, fileName)
			outPath := filepath.Join(folder, stem+"_softsub.mp4")
			if _, err := os.Stat(outPath); err == nil {
				log.Printf("输出文件已存在，跳过: %s\n", outPath)
				continue
			} else if !os.IsNotExist(err) {
				log.Printf("检查输出文件%s失败: %v\n", outPath, err)
				continue
			}

			// 固定顺序：英文 -> 中文；缺失的语言自动跳过
			var subs []ffmpeg.SoftSubtitle
			if p := langSubs["eng"]; p != "" {
				subs = append(subs, ffmpeg.SoftSubtitle{Path: p, Language: "eng", Title: "English"})
			}
			if p := langSubs["chi"]; p != "" {
				subs = append(subs, ffmpeg.SoftSubtitle{Path: p, Language: "chi", Title: "中文"})
			}

			if err := ffmpeg.MergeSoftSubtitles(videoPath, outPath, subs); err != nil {
				log.Printf("文件夹%s中%s合并多字幕失败: %v\n", folder, fileName, err)
				continue
			}

			// 合并成功：删除原视频和本次用到的外部字幕，只保留 _softsub 成品
			if err := os.Remove(videoPath); err != nil {
				log.Printf("删除原视频%s失败: %v\n", videoPath, err)
			}
			for _, subPath := range langSubs {
				if err := os.Remove(subPath); err != nil {
					log.Printf("删除字幕文件%s失败: %v\n", subPath, err)
				}
			}

			// 把成品重命名为原视频文件名，对外表现与原文件一致
			if err := os.Rename(outPath, videoPath); err != nil {
				log.Printf("重命名%s为%s失败: %v\n", outPath, videoPath, err)
			}

			if GracefullyExit.ShouldExit() {
				log.Println("收到退出信号，结束任务")
				os.Exit(0)
			}
		}
	}
	log.Println("多字幕内嵌任务全部完成")
}
// matchSRTToVideo 把字幕文件名主干匹配到实际存在的视频主干名，并识别语言类别。
// 必须先知道目录里有哪些视频，避免把视频名本身含点号的字幕误判成语言后缀。
//
//	视频名.srt       -> 英文（无语言后缀时按示例视为英文）
//	视频名.eng.srt   -> 英文
//	视频名.zh-CN.srt -> 中文（zh / zh-CN / chi / zho / chs 及 zh-* 地区变体）
func matchSRTToVideo(stem string, videos map[string]bool) (videoName, lang string, ok bool) {
	// 优先按完整主干精确匹配：视频名.srt 视为英文
	if videos[stem] {
		return stem, "eng", true
	}

	dot := strings.LastIndex(stem, ".")
	if dot < 0 {
		return "", "", false
	}
	base := stem[:dot]
	if !videos[base] {
		return "", "", false
	}
	suffix := strings.ToLower(strings.TrimSpace(stem[dot+1:]))
	suffix = strings.ReplaceAll(suffix, "_", "-")

	switch suffix {
	case "eng", "en", "english":
		return base, "eng", true
	case "chi", "zho", "zh", "zh-cn", "zh-hans", "chs", "sc", "cn", "chinese":
		return base, "chi", true
	}
	if strings.HasPrefix(suffix, "zh-") {
		return base, "chi", true
	}
	return "", "", false
}
