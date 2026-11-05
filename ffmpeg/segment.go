// Package ffmpeg 视频切割相关功能的实现
package ffmpeg

import (
	"VideoBatchCut/util"
	"fmt"
	"log"
	"path/filepath"
	"strings"
)

// CutBySegments 根据给定的片段列表切割视频文件。
// 如果某段的 Name 非空，则输出文件按 Name 命名；否则继续按序号命名。
// mp4: 输入视频文件路径
// segments: 切割片段列表
func CutBySegments(mp4 string, segments []util.Segment) error {
	// 补零宽度由分段总数决定：不超过99补一位（两位宽度），超过99但不超过999补两位（三位宽度）
	width := 2
	if len(segments) > 99 {
		width = 3
	}
	used := make(map[string]bool)
	for i, segment := range segments {
		// 默认按序号命名
		index := fmt.Sprintf("%0*d", width, i+1)

		// 如果 name 非空，则优先按 name 命名，并做清理与段间去重
		if name := strings.TrimSpace(segment.Name); name != "" {
			base := sanitizeFileName(name)
			unique := base
			suffix := 1
			for used[unique] {
				unique = fmt.Sprintf("%s_%d", base, suffix)
				suffix++
			}
			used[unique] = true
			index = unique
		} else {
			used[index] = true
		}

		total := fmt.Sprintf("%0*d", width, len(segments))
		start := util.FormatSecondToHMS(segment.Start)
		end := util.FormatSecondToHMS(segment.End)
		// 调用 CutBySegment 函数进行切割
		if err := CutBySegment(index, total, mp4, start, end); err != nil {
			return fmt.Errorf("cut File: %s By Segment error: %v", mp4, err)
		}
	}
	return nil
}

// sanitizeFileName 清理文件名中不能使用的字符，限制长度并保证非空。
func sanitizeFileName(name string) string {
	name = strings.TrimSpace(name)
	replacer := strings.NewReplacer(
		"<", "_", ">", "_", ":", "_", "\"", "_",
		"/", "_", "\\", "_", "|", "_", "?", "_", "*", "_",
	)
	name = replacer.Replace(name)
	// 移除末尾的空格和点，避免 Windows 拒绝创建
	name = strings.TrimRight(name, " .")
	if len(name) > 100 {
		name = name[:100]
	}
	if name == "" {
		name = "_"
	}
	return name
}

// CutBySegment 执行单个视频片段的切割
// index: 输出文件的序号（两位数字）
// mp4: 输入视频文件路径
// start: 开始时间点
// end: 结束时间点
func CutBySegment(index, total, mp4, start, end string) error {
	out := filepath.Join(filepath.Dir(mp4), index+".mp4")
	// "00:00:00.000" 表示该端不限制；Job 只按是否为空决定加不加 -ss/-to，故转成空串。
	if start == "00:00:00.000" {
		start = ""
	}
	if end == "00:00:00.000" {
		end = ""
	}
	// 精确切割：自动硬件编码 + 高质量 Opus 音频 + 时间戳/同步修复，参数由 util/ffmpeg.go 统一决定。
	job := util.NewCutJob(mp4, out, start, end)
	// 在 A/V 重同步基础上追加“真下混为立体声”，供 libopus 立体声编码（勿用 pan，见 util.AudioFilterStereoDownmix 注释）。
	job.AudioFilter = util.AudioFilterSync + ", " + util.AudioFilterStereoDownmix
	if err := job.Run(); err != nil {
		return err
	}
	log.Printf("此次文件:%s分割成功并写入sqlite数据库成功\n", mp4)
	return nil
}
