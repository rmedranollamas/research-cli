package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	DefaultModelFallback  = "deep-research-preview-04-2026"
	ConfigDir             string
	DbPath                string
	DefaultModel          string
	GeminiApiKeyVar       = "RESEARCH_GEMINI_API_KEY"
	GeminiApiBaseUrl      string
	McpServers            []string
	QueryTruncationLength = 50
	RecentTasksLimit      = 20
	PollIntervalDefault   = 10.0
	WorkspaceDir          string
)

func Load() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME") // Fallback
	}
	defaultConfigDir := filepath.Join(home, ".research-cli")
	ConfigDir = getEnv("RESEARCH_CONFIG_DIR", defaultConfigDir)

	dotenvPath := filepath.Join(ConfigDir, ".env")
	loadDotenv(dotenvPath)

	DbPath = getEnv("RESEARCH_DB_PATH", filepath.Join(ConfigDir, "history.json"))
	DefaultModel = getEnv("RESEARCH_MODEL", DefaultModelFallback)
	GeminiApiBaseUrl = getEnv("GEMINI_API_BASE_URL", "")

	McpServers = nil
	mcpServersRaw := getEnv("RESEARCH_MCP_SERVERS", "")
	if mcpServersRaw != "" {
		parts := strings.Split(mcpServersRaw, ",")
		for _, s := range parts {
			trimmed := strings.TrimSpace(s)
			if trimmed != "" {
				McpServers = append(McpServers, trimmed)
			}
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}
	WorkspaceDir = getEnv("RESEARCH_WORKSPACE", cwd)
}

func loadDotenv(dotenvPath string) {
	lstatInfo, err := os.Lstat(dotenvPath)
	if err != nil || !lstatInfo.Mode().IsRegular() {
		return
	}

	f, err := os.Open(dotenvPath)
	if err != nil {
		return
	}
	defer func() {
		if err := f.Close(); err != nil {
			warnConfigf("failed to close %s: %v", dotenvPath, err)
		}
	}()

	fInfo, err := f.Stat()
	if err != nil || !fInfo.Mode().IsRegular() || !os.SameFile(fInfo, lstatInfo) {
		return
	}

	// Attempt to set permissions to 0600 directly on the file descriptor to avoid TOCTOU/symlink races
	if err := f.Chmod(0600); err != nil {
		warnConfigf("failed to chmod %s: %v", dotenvPath, err)
	}

	envMap, err := parseDotenv(f)
	if err != nil {
		return
	}

	for k, v := range envMap {
		if _, exists := os.LookupEnv(k); !exists {
			if err := os.Setenv(k, v); err != nil {
				warnConfigf("failed to set env var %s: %v", k, err)
			}
		}
	}
}

func parseDotenv(r io.Reader) (map[string]string, error) {
	envMap := make(map[string]string)
	scanner := bufio.NewScanner(r)
	firstLine := true
	for scanner.Scan() {
		line := scanner.Text()
		if firstLine {
			line = strings.TrimPrefix(line, "\uFEFF")
			firstLine = false
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") || strings.HasPrefix(line, "export\t") {
			line = strings.TrimSpace(line[len("export"):])
		}
		key, rawVal, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		envMap[key] = parseDotenvValue(rawVal)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return envMap, nil
}

func parseDotenvValue(raw string) string {
	val := strings.TrimLeft(raw, " \t")
	if val == "" {
		return ""
	}
	if val[0] == '"' {
		var b strings.Builder
		escaped := false
		for i := 1; i < len(val); i++ {
			c := val[i]
			if escaped {
				switch c {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case '"', '\\':
					b.WriteByte(c)
				default:
					b.WriteByte('\\')
					b.WriteByte(c)
				}
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				return b.String()
			}
			b.WriteByte(c)
		}
		if escaped {
			b.WriteByte('\\')
		}
		return b.String()
	}
	if val[0] == '\'' {
		if end := strings.IndexByte(val[1:], '\''); end >= 0 {
			return val[1 : 1+end]
		}
		return val[1:]
	}
	for i := 0; i < len(val); i++ {
		if val[i] == '#' && i > 0 && (val[i-1] == ' ' || val[i-1] == '\t') {
			return strings.TrimSpace(val[:i])
		}
	}
	return strings.TrimSpace(val)
}

func warnConfigf(format string, args ...any) {
	if _, err := fmt.Fprintf(os.Stderr, "Warning: "+format+"\n", args...); err != nil {
		return
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
