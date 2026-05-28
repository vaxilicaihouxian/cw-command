package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "cw",
	Short: "基于 Hatchet 工作流的命令行工具，整合 coding-worker 和 ducc-worker",
}

func Execute() {
	printBanner()
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func isRoot() bool {
	return os.Geteuid() == 0
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "配置文件路径 (默认 ~/.cw.json)")
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "无法获取用户目录:", err)
			os.Exit(1)
		}
		viper.AddConfigPath(home)
		viper.SetConfigName(".cw")
		viper.SetConfigType("json")
	}
	viper.AutomaticEnv()
	if err := viper.ReadInConfig(); err != nil {
		// 配置文件不存在不影响运行，init 命令会处理
	}
}

func getConfigDir() string {
	home, _ := os.UserHomeDir()
	return home
}
