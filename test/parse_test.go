package t_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"VideoBatchCut/util"
)

func TestParse(t *testing.T) {
	segments, err := util.ParseSegments("C-proj.llc")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(segments) != 5 {
		t.Fatalf("期望 5 段，实际 %d 段", len(segments))
	}

	want := []util.Segment{
		{Start: 0, End: 112.379046},
		{Start: 112.379046, End: 1747.280614},
		{Start: 1747.280614, End: 2982.882882882883},
		{Start: 2982.882882882883, End: 4669.602936269604},
		{Start: 4669.602936269604, End: 7324.691358},
	}
	for i, seg := range segments {
		if math.Abs(seg.Start-want[i].Start) > 1e-9 || math.Abs(seg.End-want[i].End) > 1e-9 {
			t.Errorf("第 %d 段不匹配: got {%.12f, %.12f}, want {%.12f, %.12f}",
				i, seg.Start, seg.End, want[i].Start, want[i].End)
		}
	}
}

func TestParseUnorderedAndExtraFields(t *testing.T) {
	content := `{
		version: 2,
		cutSegments: [
			{ end: 10, start: 0, foo: 'bar', selected: true },
			{ name: 'mid', start: 10, extra: 123, end: 20 },
		],
	}`

	tmp := filepath.Join(t.TempDir(), "test.llc")
	if err := os.WriteFile(tmp, []byte(content), 0644); err != nil {
		t.Fatalf("写临时文件失败: %v", err)
	}

	segments, err := util.ParseSegments(tmp)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(segments) != 2 {
		t.Fatalf("期望 2 段，实际 %d 段", len(segments))
	}

	if segments[0].Start != 0 || segments[0].End != 10 || segments[0].Name != "" {
		t.Errorf("第 0 段不匹配: %+v", segments[0])
	}
	if segments[1].Start != 10 || segments[1].End != 20 || segments[1].Name != "mid" {
		t.Errorf("第 1 段不匹配: %+v", segments[1])
	}
}
