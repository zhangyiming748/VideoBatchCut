// 提供视频片段（Segment）的定义、解析与时间格式转换工具。
// 包括：proj.llc 工程文件的片段解析、秒数与 HH:MM:SS.mmm 互转等，
// 供 ffmpeg 包 CutBySegments 及 core.Cut 使用。
package util

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 搜索目标文件夹是否包含后缀为proj.llc的文件
func FindProjLLCFile(folderPath string) (string, bool) {
	var projLLCFile string
	err := filepath.Walk(folderPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(path, "-proj.llc") {
			projLLCFile = path
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		fmt.Printf("遍历文件夹时出错: %v\n", err)
		return "", false
	}
	if projLLCFile != "" {
		return projLLCFile, true
	}
	return "", false
}

// Segment 定义视频片段的结构
type Segment struct {
	Start float64 // 开始时间（秒）
	End   float64 // 结束时间（秒）
	Name  string  // 片段名称
}

// FormatSecondToHMS 将秒数转换为时分秒格式
// 输入: 秒数（float64）
// 输出: "HH:MM:SS.mmm" 格式的时间字符串
// 毫秒用截断而非四舍五入：旧实现 math.Round 在秒的小数部分 ≥0.9995 时会进位到 1000，
// 格式化出 13 位再被 [:12] 硬截断，切割点会整整提前 0.9 秒。
func FormatSecondToHMS(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	// 先整体截断到毫秒，再拆分时分秒，从根上消灭“毫秒进位到 1000”的可能
	totalMs := int64(seconds * 1000)
	hours := totalMs / 3600000
	minutes := totalMs % 3600000 / 60000
	secs := totalMs % 60000 / 1000
	ms := totalMs % 1000
	return fmt.Sprintf("%02d:%02d:%02d.%03d", hours, minutes, secs, ms)
}

// ParseSegments 解析 proj.llc 工程文件中的片段信息。
// 按 key-value 方式读取每个对象：start/end/name/selected 等字段顺序无关，
// 额外字段会被忽略；字符串支持单/双引号及常见转义。
func ParseSegments(filename string) ([]Segment, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	tokens := tokenizeLLC(data)
	var segments []Segment
	var stack []map[string]string

	for i := 0; i < len(tokens); {
		tok := tokens[i]

		if tok == "{" {
			stack = append(stack, make(map[string]string))
			i++
			continue
		}

		if tok == "}" {
			if len(stack) > 0 {
				cur := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if seg, ok := segmentFromMap(cur); ok {
					segments = append(segments, seg)
				}
			}
			i++
			continue
		}

		// 数组符号与逗号不参与键值解析
		if tok == "[" || tok == "]" || tok == "," {
			i++
			continue
		}

		// key : value
		if len(stack) > 0 && i+2 < len(tokens) && tokens[i+1] == ":" {
			key := strings.ToLower(tok)
			stack[len(stack)-1][key] = tokens[i+2]
			i += 3
			continue
		}

		i++
	}

	return segments, nil
}

// tokenizeLLC 把类似 JSON5/JS 对象字面量的内容拆成 token。
// 支持 // 与 /* */ 注释、单/双引号字符串、数字、标识符/裸键。
func tokenizeLLC(data []byte) []string {
	var tokens []string
	i := 0
	for i < len(data) {
		c := data[i]

		if isSpace(c) {
			i++
			continue
		}

		if c == '/' && i+1 < len(data) {
			if data[i+1] == '/' {
				i += 2
				for i < len(data) && data[i] != '\n' && data[i] != '\r' {
					i++
				}
				continue
			}
			if data[i+1] == '*' {
				i += 2
				for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
					i++
				}
				i += 2
				continue
			}
		}

		if c == '{' || c == '}' || c == '[' || c == ']' || c == ',' || c == ':' {
			tokens = append(tokens, string(c))
			i++
			continue
		}

		if c == '\'' || c == '"' {
			quote := c
			i++
			var b strings.Builder
			for i < len(data) {
				if data[i] == '\\' && i+1 < len(data) {
					i++
					switch data[i] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					case 'r':
						b.WriteByte('\r')
					case '\\':
						b.WriteByte('\\')
					case '\'':
						b.WriteByte('\'')
					case '"':
						b.WriteByte('"')
					default:
						b.WriteByte(data[i])
					}
					i++
					continue
				}
				if data[i] == quote {
					i++
					break
				}
				b.WriteByte(data[i])
				i++
			}
			tokens = append(tokens, b.String())
			continue
		}

		if isDigit(c) || (c == '-' && i+1 < len(data) && isDigit(data[i+1])) {
			start := i
			i++
			for i < len(data) && (isDigit(data[i]) || data[i] == '.' || data[i] == 'e' || data[i] == 'E' || data[i] == '+' || data[i] == '-') {
				i++
			}
			tokens = append(tokens, string(data[start:i]))
			continue
		}

		if isIdentStart(c) {
			start := i
			i++
			for i < len(data) && isIdentChar(data[i]) {
				i++
			}
			tokens = append(tokens, string(data[start:i]))
			continue
		}

		i++
	}
	return tokens
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '$'
}

func isIdentChar(c byte) bool {
	return isIdentStart(c) || isDigit(c) || c == '-'
}

// segmentFromMap 把对象内的键值对转成 Segment。
// 只有对象里至少包含 start 或 end 时才认为是一个片段。
func segmentFromMap(m map[string]string) (Segment, bool) {
	_, hasStart := m["start"]
	_, hasEnd := m["end"]
	if !hasStart && !hasEnd {
		return Segment{}, false
	}

	var seg Segment
	seg.Start, _ = strconv.ParseFloat(m["start"], 64)
	seg.End, _ = strconv.ParseFloat(m["end"], 64)
	seg.Name = m["name"]
	return seg, true
}
