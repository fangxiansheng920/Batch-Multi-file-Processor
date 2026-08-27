package cmd

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/spf13/cobra"
)

// 命令行参数
var (
	outputDir   string
	recursive   bool
	concurrency int
	verbose     bool
	overwrite   bool
	dryRun      bool
	extensions  []string
	regexFilter string
)

// 统计信息
var (
	successCount int
	failCount    int
	mu           sync.Mutex
	logger       *log.Logger
)

var processCmd = &cobra.Command{
	Use:   "process",
	Short: "批量处理文件",
	Long:  `批量处理文件，支持通配符、目录递归`,
	Args:  cobra.MinimumNArgs(1),
	Run:   runProcess,
}

func init() {
	// 命令绑定
	processCmd.Flags().StringVarP(&outputDir, "output", "o", "./output", "输出目录")
	processCmd.Flags().BoolVarP(&recursive, "recursive", "r", false, "递归处理子目录")
	processCmd.Flags().IntVarP(&concurrency, "concurrency", "c", 10, "并发处理数量")
	processCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "显示详细信息")
	processCmd.Flags().BoolVar(&overwrite, "overwrite", false, "覆盖已存在的输出文件")
	processCmd.Flags().BoolVar(&dryRun, "dry-run", false, "只列出文件，不执行实际处理")
	processCmd.Flags().StringSliceVar(&extensions, "ext", []string{}, "扩展名白名单过滤，如 .log .txt")
	processCmd.Flags().StringVar(&regexFilter, "regex", "", "正则表达式过滤文件名")
}

func runProcess(cmd *cobra.Command, args []string) {
	// 初始化日志
	logFile, err := os.OpenFile(outputDir, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		fmt.Printf("无法创建 error.log: %v\n", err)
		logger = log.New(os.Stderr, "ERROR ", log.LstdFlags)
	} else {
		defer logFile.Close()
		logger = log.New(logFile, "ERROR ", log.LstdFlags)
	}

	// 收集文件
	var files []string
	for _, pattern := range args {
		collected, err := collectFiles(pattern, recursive)
		if err != nil {
			fmt.Printf("收集文件失败 %s: %v\n", pattern, err)
			continue
		}
		files = append(files, collected...)
	}

	if len(files) == 0 {
		fmt.Println("没有找到任何匹配的文件")
		return
	}

	// 过滤扩展名
	if len(extensions) > 0 {
		files = filterByExtensions(files, extensions)
	}

	// 过滤正则
	if regexFilter != "" {
		re, err := regexp.Compile(regexFilter)
		if err != nil {
			fmt.Printf("正则表达式无效: %v\n", err)
			return
		}
		files = filterByRegex(files, re)
	}

	// 去重
	files = uniqueStrings(files)

	fmt.Printf("找到 %d 个文件待处理\n", len(files))

	if dryRun {
		fmt.Println("[DRY-RUN] 将处理以下文件: ")
		for _, file := range files {
			fmt.Printf(" " + file)
		}
		return
	}

	err = os.MkdirAll(outputDir, 0755)
	if err != nil {
		fmt.Printf("创建输出目录失败: %v\n", err)
		return
	}

	// 并发处理
	processFiles(files)
}

// 收集文件：支持目录、通配符、单个文件
func collectFiles(pattern string, recursive bool) ([]string, error) {
	var files []string

	// 获取文件信息
	info, err := os.Stat(pattern)
	// 如果是目录（文件夹）
	if err == nil && info.IsDir() {
		dir := pattern
		// 遍历每个文件，并进行判断
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// 如果当前文件是子目录
			if d.IsDir() {
				// 如果不递归处理子目录，跳过
				if !recursive && path != dir {
					return filepath.SkipDir
				}
				return nil
			}
			// 跳过隐藏文件（以 . 或 _ 开头）
			name := d.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return nil
			}
			files = append(files, path)
			return nil
		})
		return files, err
	}

	// 否则当作通配符处理
	// 获得符合通配符的文件切片
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	for _, file := range matches {
		info, err := os.Stat(file)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			files = append(files, file)
		}
	}
	return files, nil
}

// 按扩展名白名单过滤
func filterByExtensions(files []string, exts []string) []string {
	extMap := make(map[string]bool)
	// 遍历扩展名，并写入白名单中
	for _, ext := range exts {
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		extMap[ext] = true
	}
	// 过滤
	var result []string
	for _, file := range files {
		if extMap[filepath.Ext(file)] {
			result = append(result, file)
		}
	}
	return result
}

// 按正则表达式过滤
func filterByRegex(files []string, re *regexp.Regexp) []string {
	var result []string
	for _, file := range files {
		// 返回文件路径的最后一个元素
		base := filepath.Base(file)
		if re.MatchString(base) {
			result = append(result, file)
		}
	}
	return result
}

// 去重
func uniqueStrings(files []string) []string {
	m := make(map[string]bool)
	var result []string
	for _, file := range files {
		if !m[file] {
			m[file] = true
			result = append(result, file)
		}
	}
	return result
}

// 并发处理
func processFiles(files []string) {
	var wg sync.WaitGroup
	c := make(chan struct{}, concurrency)

	for _, file := range files {
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			c <- struct{}{}
			defer func() {
				<-c
			}()
			// 恢复panic，防止整体崩溃
			defer func() {
				if r := recover(); r != nil {
					mu.Lock()
					failCount++
					mu.Unlock()
					errMsg := fmt.Sprintf("panic: %v", r)
					logger.Printf("× 文件 %s 处理崩溃: %v", path, errMsg)
					if verbose {
						fmt.Printf("%s: %s\n", path, errMsg)
					}
				}
			}()

			if verbose {
				fmt.Printf("正在处理: %s\n", path)
			}

			err := processSingleFile(path)
			if err != nil {
				mu.Lock()
				failCount++
				mu.Unlock()
				logger.Printf("×文件 %s 处理失败: %v\n", path, err)
				if verbose {
					fmt.Printf("%s: %s\n", path, err)
				}
				return
			}

			mu.Lock()
			successCount++
			mu.Unlock()
			if verbose {
				fmt.Printf("√ %s 处理成功\n", path)
			}
			// 打印进度
			total := successCount + failCount
			if total%10 == 0 || total == len(files) {
				fmt.Printf("进度: %d / %d (成功%d, 失败%d)\n", total, len(files), successCount, failCount)
			}

		}(file)
	}

	wg.Wait()

	fmt.Printf("\n处理完成！成功: %d, 失败: %d\n", successCount, failCount)
	if failCount > 0 {
		fmt.Println("详细错误请查看 error.log")
	}
}

// 处理单个文件
func processSingleFile(inputPath string) error {
	// 读取文件
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("读取失败: %w", err)
	}

	// ========== 这里替换为实际业务逻辑 ==========
	// 将内容全部转为大写
	processedData := []byte(strings.ToUpper(string(data)))
	// ===============================================

	// 构造输出路径
	filename := filepath.Base(inputPath)
	outputPath := filepath.Join(outputDir, filename)

	// 检查是否覆盖
	if !overwrite {
		if _, err := os.Stat(outputPath); err == nil {
			if verbose {
				fmt.Printf("跳过 %s（文件已存在）\n", inputPath)
			}
			return nil
		}
	}
	// 原子写入
	return atomicWriteFile(outputPath, processedData, 0644)
}

// 原子写入（临时文件 + rename）
func atomicWriteFile(filename string, data []byte, perm os.FileMode) error {
	tmpFile := filename + ".tmp"
	// 写入临时文件
	if err := os.WriteFile(tmpFile, data, perm); err != nil {
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	// 原子替换
	if err := os.Rename(tmpFile, filename); err != nil {
		// 如果rename失败，尝试删除临时文件
		os.Remove(tmpFile)
		return fmt.Errorf("重命名失败: %w", err)
	}
	return nil
}
