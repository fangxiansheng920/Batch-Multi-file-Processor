package cmd

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{
	Use:   "processor",
	Short: "多文件批量处理工具",
	Long:  `一个基于 Cobra 的批量文件处理工具，支持递归遍历、并发控制、原子写入等。`,
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.AddCommand(processCmd)
}
