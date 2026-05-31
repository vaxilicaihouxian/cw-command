package cli

import (
	"net"
	"os"
	"path/filepath"
	"strconv"

	hatchet "github.com/hatchet-dev/hatchet/sdks/go"
	"github.com/hatchet-dev/hatchet/pkg/client"
	"github.com/spf13/viper"
)

const workflowPrefix = "coding-worker-"

func getHostname() string {
	h, _ := os.Hostname()
	return h
}

func generateBaseSuffix() string {
	return getHostname() + "-" + getCurrentDirName()
}

func generateWorkerName() string {
	return workflowPrefix + toLower(generateBaseSuffix())
}

func generateWorkflowName() string {
	return workflowPrefix + toLower(generateBaseSuffix())
}

func generateNotifyName() string {
	return "webhook-notify-" + toLower(generateBaseSuffix())
}

func toLower(s string) string {
	// simple ASCII lower
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

func getCurrentDirName() string {
	dir, _ := os.Getwd()
	return filepath.Base(dir)
}

func getPM2Name(prefix string) string {
	return prefix + "-" + getCurrentDirName()
}

func getHatchetToken() string {
	if t := os.Getenv("HATCHET_CLIENT_TOKEN"); t != "" {
		return t
	}
	return viper.GetString("hatchet-client-token")
}

func ensureHatchetToken() {
	if os.Getenv("HATCHET_CLIENT_TOKEN") == "" {
		if t := viper.GetString("hatchet-client-token"); t != "" {
			os.Setenv("HATCHET_CLIENT_TOKEN", t)
		}
	}
}

func getHatchetHost() string {
	if h := os.Getenv("HATCHET_HOST"); h != "" {
		return h
	}
	return viper.GetString("hatchet_host")
}

// ensureHatchetTLS sets HATCHET_CLIENT_TLS_STRATEGY based on config.
// Default: "none" (no TLS). Set hatchet_tls=true or HATCHET_TLS=true to enable TLS.
func ensureHatchetTLS() {
	if os.Getenv("HATCHET_CLIENT_TLS_STRATEGY") != "" {
		return
	}
	if getHatchetTLS() {
		os.Setenv("HATCHET_CLIENT_TLS_STRATEGY", "tls")
	} else {
		os.Setenv("HATCHET_CLIENT_TLS_STRATEGY", "none")
	}
}

func getHatchetTLS() bool {
	if t := os.Getenv("HATCHET_TLS"); t != "" {
		b, _ := strconv.ParseBool(t)
		return b
	}
	return viper.GetBool("hatchet_tls")
}

func newHatchedClient() (*hatchet.Client, error) {
	ensureHatchetTLS()

	opts := []client.ClientOpt{}

	host := getHatchetHost()
	if host != "" {
		h, port := parseHostPort(host)
		opts = append(opts, client.WithHostPort(h, port))
	}

	return hatchet.NewClient(opts...)
}

func parseHostPort(addr string) (string, int) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, 7077
	}
	port, _ := strconv.Atoi(portStr)
	if port == 0 {
		port = 7077
	}
	return host, port
}

func getCwBinary() string {
	exe, err := os.Executable()
	if err != nil {
		return "cw"
	}
	return exe
}

func getCCCliPath() string {
	if p := os.Getenv("CC_CLI_PATH"); p != "" {
		return p
	}
	if p := viper.GetString("cc_cli_path"); p != "" {
		return p
	}
	return "claude"
}

func getDuccCliPath() string {
	if p := os.Getenv("DUCC_CLI_PATH"); p != "" {
		return p
	}
	if p := viper.GetString("ducc_cli_path"); p != "" {
		return p
	}
	return ""
}

func getSlots() int {
	if s := os.Getenv("CODING_WORKER_SLOTS"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			return n
		}
	}
	if n := viper.GetInt("slots"); n > 0 {
		return n
	}
	return 2
}

func resolveSlots() int {
	if upSlots > 0 {
		return upSlots
	}
	return getSlots()
}

func resolveWorkerSlots() int {
	if workerSlots > 0 {
		return workerSlots
	}
	return getSlots()
}

func getTimeout() int {
	if s := os.Getenv("CODING_WORKER_TIMEOUT"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			return n
		}
	}
	if n := viper.GetInt("timeout"); n > 0 {
		return n
	}
	return 5
}

func resolveTimeout() int {
	if workerTimeout > 0 {
		return workerTimeout
	}
	return getTimeout()
}

func getRetry() int {
	if s := os.Getenv("CODING_WORKER_RETRY"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			return n
		}
	}
	if n := viper.GetInt("retry"); n > 0 {
		return n
	}
	return 3
}

func resolveRetry() int {
	if workerRetry > 0 {
		return workerRetry
	}
	return getRetry()
}

func isDucc(args []string) bool {
	return len(args) > 0 && args[0] == "ducc"
}

func getWebhookURL() string {
	if u := os.Getenv("NOTIFY_WEBHOOK_URL"); u != "" {
		return u
	}
	return viper.GetString("notify_webhook_url")
}
