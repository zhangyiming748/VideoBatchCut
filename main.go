package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"VideoBatchCut/core"
	"VideoBatchCut/util"

	"github.com/spf13/cobra"
	"github.com/zhangyiming748/GracefullyExit"
)

// 版本信息，通过 ldflags 注入
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
	builtBy = "unknown"
)

func init() {
	// 初始化日志文件和配置
	home, _ := os.UserHomeDir()
	util.SetLog(filepath.Join(home, "BitchCut.log"))
}

// printVersion 打印版本信息
func printVersion() {
	fmt.Printf("VideoBatchCut 版本: %s\n", version)
	fmt.Printf("Git Commit: %s\n", commit)
	fmt.Printf("构建时间: %s\n", date)
	fmt.Printf("构建者: %s\n", builtBy)
	fmt.Printf("Go版本: %s\n", runtime.Version())
	fmt.Printf("操作系统: %s/%s\n", runtime.GOOS, runtime.GOARCH)
}

func main() {
	var rootCmd = &cobra.Command{
		Use:   "vbc",
		Short: "VideoBatchCut的命令行版",
		Long:  `一个用golang写的视频批量切割工具`,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("欢迎使用VideoBatchCut")
		},
	}
	var cutCmd = &cobra.Command{
		Use:   "cut",
		Short: "切割文件",
		Long:  "根据指定的根目录切割文件",
		Run: func(cmd *cobra.Command, args []string) {
			dir, _ := cmd.Flags().GetString("dir")
			if dir == "" {
				fmt.Println("错误：必须指定 --dir 参数")
				return
			}
			fmt.Printf("开始执行视频切割任务...\n根目录：%s\n", dir)
			core.Cut(dir)
		},
	}
	// 为 cut 命令添加标志
	cutCmd.Flags().StringP("dir", "d", "./", "根目录路径 (必需)")

	// 添加fastmp4命令
	var fastmp4Cmd = &cobra.Command{
		Use:   "fastmp4",
		Short: "快速转换MP4",
		Long:  "根据指定的根目录快速转换MP4",
		Run: func(cmd *cobra.Command, args []string) {
			dir, _ := cmd.Flags().GetString("dir")
			if dir == "" {
				fmt.Println("错误：必须指定 --dir 参数")
				return
			}
			fmt.Printf("开始执行快速转换 mp4 任务...\n根目录：%s\n", dir)
			core.FastMP4(dir)
		},
	}
	// 为 fast 命令添加标志
	fastmp4Cmd.Flags().StringP("dir", "d", "./", "根目录路径 (必需)")

	// 添加mirror命令
	var mirrorCmd = &cobra.Command{
		Use:   "mirror",
		Short: "硬件加速生成镜像MP4",
		Long:  "根据指定的根目录，使用硬件加速在原视频相同位置生成扩展名前加_mirror后缀的MP4文件，不修改原视频，供其他软件打断点使用",
		Run: func(cmd *cobra.Command, args []string) {
			dir, _ := cmd.Flags().GetString("dir")
			if dir == "" {
				fmt.Println("错误：必须指定 --dir 参数")
				return
			}
			fmt.Printf("开始执行镜像 MP4 任务...\n根目录：%s\n", dir)
			force, _ := cmd.Flags().GetBool("force")
			if force {
				fmt.Println("已启用强制模式：跳过 AVC/HEVC 编码检测，所有视频都重新生成镜像")
			}
			core.Mirror(dir, force)
		},
	}
	// 为 mirror 命令添加标志
	mirrorCmd.Flags().StringP("dir", "d", "./", "根目录路径 (必需)")
	mirrorCmd.Flags().BoolP("force", "f", false, "强制重新生成镜像，即使视频已是 AVC/HEVC 编码")

	// 添加fix命令
	var fixCmd = &cobra.Command{
		Use:   "fix",
		Short: "强制转换视频为MP4 H264",
		Long:  "无论视频是什么扩展名或编码格式，都使用硬件加速强制转换为MP4容器的H264；无论成功失败均保留原文件，新文件在扩展名前加duplicate后缀",
		Run: func(cmd *cobra.Command, args []string) {
			dir, _ := cmd.Flags().GetString("dir")
			fmt.Printf("开始执行强制转换 MP4 H264 任务...\n根目录：%s\n", dir)
			core.Fix(dir)
		},
	}
	// 为 fix 命令添加标志，并用 cobra 自带的必填校验强制要求 --dir
	fixCmd.Flags().StringP("dir", "d", "./", "根目录路径 (必需)")
	fixCmd.MarkFlagRequired("dir")

	// 添加 archive 命令
	var archiveCmd = &cobra.Command{
		Use:   "archive",
		Short: "转换符合特征的视频文件",
		Long:  "转换一个文件夹中已经经过分割的视频文件",
		Run: func(cmd *cobra.Command, args []string) {
			dir, _ := cmd.Flags().GetString("dir")
			if dir == "" {
				fmt.Println("错误：必须指定 --dir 参数")
				return
			}
			fmt.Printf("开始执行视频归档转换任务...\n根目录：%s\n", dir)
			core.Archive(dir)
		},
	}
	// 为 archive 命令添加标志
	archiveCmd.Flags().StringP("dir", "d", "./", "根目录路径 (必需)")

	// 添加 merge 命令
	var mergeCmd = &cobra.Command{
		Use:   "merge",
		Short: "内嵌字幕",
		Long:  "默认将同一文件夹内同名的视频和字幕配对并覆盖原视频；--multi 启用多字幕模式：MP4 同时内嵌英文字幕（同名或 .eng）与中文字幕（.zh-CN 等），输出 _softsub.mp4，保留原视频和外部字幕",
		Run: func(cmd *cobra.Command, args []string) {
			dir, _ := cmd.Flags().GetString("dir")
			multi, _ := cmd.Flags().GetBool("multi")
			fmt.Printf("开始执行字幕内嵌任务...\n根目录：%s\n", dir)
			if multi {
				core.MergeMulti(dir)
				return
			}
			core.Merge(dir)
		},
	}
	// 为 merge 命令添加标志，并用 cobra 自带的必填校验强制要求 --dir
	mergeCmd.Flags().StringP("dir", "d", "./", "根目录路径 (必需)")
	mergeCmd.Flags().BoolP("multi","m", false, "启用多字幕模式：英文/中文同时内嵌，输出 *_softsub.mp4，保留原文件")
	mergeCmd.MarkFlagRequired("dir")

	// 添加version命令
	var versionCmd = &cobra.Command{
		Use:   "version",
		Short: "显示版本信息",
		Run: func(cmd *cobra.Command, args []string) {
			printVersion()
		},
	}

	rootCmd.AddCommand(cutCmd)
	rootCmd.AddCommand(fastmp4Cmd)
	rootCmd.AddCommand(mirrorCmd)
	rootCmd.AddCommand(fixCmd)
	rootCmd.AddCommand(archiveCmd)
	rootCmd.AddCommand(mergeCmd)
	rootCmd.AddCommand(versionCmd)

	// 添加全局 -v/--version 标志
	rootCmd.Flags().BoolP("version", "v", false, "显示版本信息")
	rootCmd.PreRun = func(cmd *cobra.Command, args []string) {
		if flag, _ := cmd.Flags().GetBool("version"); flag {
			printVersion()
			os.Exit(0)
		}
	}
	// 启动信号处理器，监听用户输入
	go GracefullyExit.StartReceivedExit()
	// 执行命令
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
