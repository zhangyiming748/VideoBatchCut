package ffmpeg

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"VideoBatchCut/util"
)

// MergeSubtitle 将 srtPath 的字幕内嵌进 mp4Path。
//
// 行为分两条分支：
//   - MP4 输入：视频/音频直接复制（-c:v copy -c:a copy），仅字幕格式转 mov_text；
//   - 非 MP4 输入（AVI / WMV / MKV / ...）：容器强制转成 MP4，视频编码由 hwaccel.go 按硬件自动选定
//     （NVIDIA NVENC / Apple VideoToolbox / Intel QSV / AMD AMF / CPU libx264 依次探测），
//     音频默认高质量 Opus，字幕统一 mov_text。
//
// 两条路径的通用规则：MP4 中原有的字幕流保留，SRT 作为第二条字幕流追加；
// 含 MP4 装不下的原有字幕（如 MKV 的 PGS / DVB-SUB）时直接跳过，不动原文件。
//
// 处理时先输出到临时文件，校验成功后再替换目标文件。
// 本函数只负责内嵌与替换，外部 SRT 的去留由调用方（core.Merge）决定。
func MergeSubtitle(mp4Path, srtPath string) error {
	ext := strings.ToLower(filepath.Ext(mp4Path))
	isMP4 := ext == ".mp4"

	// 所有路径最终输出都是 MP4
	outExt := ".mp4"
	tempName := strings.TrimSuffix(mp4Path, filepath.Ext(mp4Path)) + "_mergetmp" + outExt
	finalName := strings.TrimSuffix(mp4Path, filepath.Ext(mp4Path)) + outExt

	// 字幕预检：含 MP4 装不下的字幕（如 PGS）时直接跳过，不动原文件
	if bad, err := util.IncompatibleSubtitles(mp4Path, finalName); err != nil {
		return fmt.Errorf("字幕预检失败 %s: %w", mp4Path, err)
	} else if len(bad) > 0 {
		return fmt.Errorf("跳过 %s：含 MP4 容器无法封装的字幕流 %v（如 PGS），未做任何处理", mp4Path, bad)
	}

	job := util.NewJob(mp4Path, tempName)

	if isMP4 {
		// MP4 → MP4：视频/音频直接复制，字幕只做格式转换
		job.Encoder = util.EncoderCopy
		job.Audio = util.AudioCopy()
	}
	// 非 MP4 → MP4：保持 NewJob 默认 EncoderAuto，由 hwaccel.go 自动选硬件编码器
	// 音频默认高质量 Opus（NewJob 默认值），无需额外设置

	// 第二路输入为 SRT。PostInputArgs 中手写 -map 后 MapAllStreams 自动让位：
	// 保留原视频的视频、音频、原有字幕，再追加 SRT 的字幕。
	job.PostInputArgs = []string{
		"-i", srtPath,
		"-map", "0:v?",
		"-map", "0:a?",
		"-map", "0:s?",
		"-map", "1:s:0",
	}
	// 所有字幕（原有字幕 + 新 SRT）统一指定 mov_text 以封装进 MP4
	job.ExtraArgs = []string{"-c:s", "mov_text"}

	if err := job.Run(); err != nil {
		return err
	}

	// 校验输出文件是否有效
	fi, err := os.Stat(tempName)
	if err != nil {
		return fmt.Errorf("输出文件%s不存在: %w", tempName, err)
	}
	if fi.Size() == 0 {
		os.Remove(tempName)
		return fmt.Errorf("输出文件%s大小为0字节，合并失败，保留原文件", tempName)
	}

	// 替换：如果原文件扩展名不是 .mp4（如 .mkv / .avi），最终文件名就变成 xxx.mp4，
	// 原文件在替换成功后再删除；如果原文件已经是 .mp4，则直接原地覆盖。
	if strings.EqualFold(mp4Path, finalName) {
		if err := os.Remove(mp4Path); err != nil {
			return fmt.Errorf("删除原文件%s失败: %w", mp4Path, err)
		}
	}
	if err := os.Rename(tempName, finalName); err != nil {
		return fmt.Errorf("重命名%s为%s失败: %w", tempName, finalName, err)
	}
	// 原文件扩展名非 .mp4 时，重命名到 finalName 后再把旧文件删掉
	if !strings.EqualFold(mp4Path, finalName) {
		if err := os.Remove(mp4Path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("删除原文件%s失败: %w", mp4Path, err)
		}
	}
	log.Printf("文件%s内嵌字幕成功，输出: %s\n", mp4Path, finalName)
	return nil
}

// SoftSubtitle 描述一条待内嵌的外部字幕及其语言元数据。
type SoftSubtitle struct {
	Path     string // 字幕文件路径
	Language string // ISO 639-2 语言码，如 eng / chi
	Title    string // 播放器显示的字幕轨道名，如 English / 中文
}

// MergeSoftSubtitles 将一条或多条外部字幕封装进 MP4，输出 <原名>_softsub.mp4。
// 视频、音频、源视频自带字幕全部保留并直接复制/转 mov_text，新字幕追加在源字幕之后。
// 与 MergeSubtitle 不同：本函数不覆盖原视频、不删除任何外部字幕，供人工审核后再清理。
func MergeSoftSubtitles(mp4Path, outPath string, subs []SoftSubtitle) error {
	if len(subs) == 0 {
		return fmt.Errorf("没有可内嵌的字幕")
	}
	if bad, err := util.IncompatibleSubtitles(mp4Path, outPath); err != nil {
		return fmt.Errorf("字幕预检失败 %s: %w", mp4Path, err)
	} else if len(bad) > 0 {
		return fmt.Errorf("跳过 %s：含 MP4 容器无法封装的字幕流 %v（如 PGS）", mp4Path, bad)
	}

	base := strings.TrimSuffix(outPath, filepath.Ext(outPath))
	tempName := base + "_mergetmp.mp4"

	job := util.NewJob(mp4Path, tempName)
	job.Encoder = util.EncoderCopy
	job.Audio = util.AudioCopy()

	// 第二路起为外部字幕输入；手写 -map 后 MapAllStreams 自动让位。
	post := make([]string, 0, 8+len(subs)*4)
	for _, sub := range subs {
		post = append(post, "-i", sub.Path)
	}
	post = append(post,
		"-map", "0:v?",
		"-map", "0:a?",
		"-map", "0:s?",
	)
	for i := range subs {
		post = append(post, "-map", fmt.Sprintf("%d:s:0", i+1))
	}
	job.PostInputArgs = post

	// 所有字幕（源字幕 + 新字幕）统一 mov_text；视频/音频 copy 由 Encoder/Audio 配置生成。
	extra := []string{"-c:s", "mov_text"}

	// 新字幕的输出流序号 = 源字幕流数量 + 在 subs 中的下标。
	// 每条新字幕写 language / title，与示例命令保持一致。
	sourceSubCount, err := util.SubtitleStreamCount(mp4Path)
	if err != nil {
		return fmt.Errorf("探测源字幕流数量失败 %s: %w", mp4Path, err)
	}
	for i, sub := range subs {
		streamIndex := sourceSubCount + i
		if sub.Language != "" {
			extra = append(extra,
				fmt.Sprintf("-metadata:s:s:%d", streamIndex), "language="+sub.Language)
		}
		if sub.Title != "" {
			extra = append(extra,
				fmt.Sprintf("-metadata:s:s:%d", streamIndex), "title="+sub.Title)
		}
	}
	job.ExtraArgs = extra

	if err := job.Run(); err != nil {
		return err
	}

	fi, err := os.Stat(tempName)
	if err != nil {
		return fmt.Errorf("输出文件%s不存在: %w", tempName, err)
	}
	if fi.Size() == 0 {
		os.Remove(tempName)
		return fmt.Errorf("输出文件%s大小为0字节，合并失败，保留原文件", tempName)
	}
	if err := os.Rename(tempName, outPath); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("重命名%s为%s失败: %w", tempName, outPath, err)
	}
	log.Printf("文件%s内嵌 %d 条字幕成功，输出: %s\n", mp4Path, len(subs), outPath)
	return nil
}
