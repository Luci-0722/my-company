//go:build darwin

package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"nocode_go/internal/domain"
)

const macOSSeatbeltPath = "/usr/bin/sandbox-exec"

const macOSSeatbeltBasePolicy = `(version 1)
(deny default)

; 子进程继承当前沙箱。
(allow process-exec)
(allow process-fork)
(allow signal (target same-sandbox))
(allow process-info* (target same-sandbox))

; 常用编译器、运行时和系统库需要的非文件能力。
(allow sysctl-read)
(allow sysctl-write (sysctl-name "kern.grade_cputype"))
(allow iokit-open)
(allow ipc-posix-sem)
(allow ipc-posix-shm-read-data)
(allow ipc-posix-shm-write-create)
(allow ipc-posix-shm-write-unlink)
(allow pseudo-tty)

(allow system-mac-syscall (mac-policy-name "vnguard"))
(allow system-mac-syscall
  (require-all
    (mac-policy-name "Sandbox")
    (mac-syscall-number 67)))
(allow file-read* file-test-existence (literal "/"))
(allow file-read-metadata file-test-existence
  (literal "/etc")
  (literal "/tmp")
  (literal "/var"))
(allow file-read* file-test-existence file-write-data
  (literal "/dev/null")
  (literal "/dev/zero"))
(allow file-read-data file-test-existence file-write-data (subpath "/dev/fd"))
(allow file-read* (regex "^/dev/fd/(0|1|2)$"))
(allow file-write* (regex "^/dev/fd/(1|2)$"))
(allow file-read-metadata (literal "/dev"))
(allow file-read-metadata (regex "^/dev/.*$"))
(allow file-map-executable
  (subpath "/System/Library/Frameworks")
  (subpath "/System/Library/PrivateFrameworks")
  (subpath "/usr/lib"))
(allow file-write-data
  (require-all
    (path "/dev/null")
    (vnode-type CHARACTER-DEVICE)))
`

type seatbeltPathRule struct {
	path      string
	recursive bool
	protect   bool
}

func newExecutionShellCommand(ctx context.Context, command string, execCtx Execution, workspace string) (*exec.Cmd, func(), error) {
	if execCtx.FullAccessEnabled() {
		cmd := newShellCommand(command)
		return cmd, func() {}, nil
	}
	if _, err := os.Stat(macOSSeatbeltPath); err != nil {
		return nil, nil, fmt.Errorf("当前系统缺少 macOS Seatbelt 执行器，已拒绝在受限模式运行 Bash")
	}
	tempRoot, err := os.MkdirTemp("", "nocode-agent-sandbox-")
	if err != nil {
		return nil, nil, fmt.Errorf("创建 Bash 沙箱临时目录失败: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempRoot) }

	domains := grantedNetworkDomains(execCtx.PermissionGrants)
	var networkProxy *restrictedNetworkProxy
	if len(domains) > 0 {
		networkProxy, err = startRestrictedNetworkProxy(ctx, domains, execCtx.Proxy)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
	}
	cleanupAll := func() {
		if networkProxy != nil {
			networkProxy.Close()
		}
		cleanup()
	}

	policy, definitions, err := buildMacOSSeatbeltPolicy(execCtx, workspace, tempRoot, networkProxy)
	if err != nil {
		cleanupAll()
		return nil, nil, err
	}
	args := []string{"-p", policy}
	keys := make([]string, 0, len(definitions))
	for key := range definitions {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		args = append(args, "-D"+key+"="+definitions[key])
	}
	args = append(args, "/bin/sh", "-c", command)
	cmd := exec.Command(macOSSeatbeltPath, args...)
	cmd.Env = restrictedShellEnvironment(tempRoot, networkProxy)
	return cmd, cleanupAll, nil
}

func buildMacOSSeatbeltPolicy(execCtx Execution, workspace string, tempRoot string, networkProxy *restrictedNetworkProxy) (string, map[string]string, error) {
	roots, err := canonicalWorkspaceRoots(workspace, execCtx.WorkspaceRoots)
	if err != nil {
		return "", nil, err
	}
	readRules := []seatbeltPathRule{
		{path: "/System", recursive: true},
		{path: "/usr", recursive: true},
		{path: "/bin", recursive: true},
		{path: "/sbin", recursive: true},
		{path: "/Library", recursive: true},
		{path: "/Applications", recursive: true},
		{path: "/private/etc", recursive: true},
		{path: "/private/var/db", recursive: true},
		{path: "/private/var/run", recursive: true},
		{path: "/private/var/select", recursive: true},
		{path: "/dev", recursive: true},
		{path: tempRoot, recursive: true},
	}
	writeRules := []seatbeltPathRule{{path: tempRoot, recursive: true, protect: true}}
	for _, root := range roots {
		readRules = append(readRules, seatbeltPathRule{path: root, recursive: true})
		writeRules = append(writeRules, seatbeltPathRule{path: root, recursive: true, protect: true})
	}
	readRules = append(readRules, shellToolchainReadRules()...)
	for _, grant := range execCtx.PermissionGrants {
		if grant.Kind != domain.PermissionResourceFilesystem || strings.TrimSpace(grant.Path) == "" {
			continue
		}
		rule := seatbeltPathRule{path: grant.Path, recursive: grant.Recursive, protect: grant.Recursive}
		if grant.Access == domain.PermissionFilesystemRead {
			readRules = append(readRules, rule)
		}
		if grant.Access == domain.PermissionFilesystemWrite {
			writeRules = append(writeRules, rule)
		}
	}
	readRules = canonicalSeatbeltRules(readRules)
	writeRules = canonicalSeatbeltRules(writeRules)
	metadataRules := seatbeltAncestorRules(append(append([]seatbeltPathRule(nil), readRules...), writeRules...))

	definitions := make(map[string]string)
	var policy strings.Builder
	policy.WriteString(macOSSeatbeltBasePolicy)
	for index, rule := range readRules {
		key := fmt.Sprintf("READ_ROOT_%d", index)
		definitions[key] = rule.path
		policy.WriteString("(allow file-read* ")
		policy.WriteString(seatbeltMatcher(key, rule.recursive))
		policy.WriteString(")\n")
	}
	for index, rule := range writeRules {
		key := fmt.Sprintf("WRITE_ROOT_%d", index)
		definitions[key] = rule.path
		policy.WriteString("(allow file-write* ")
		policy.WriteString(seatbeltMatcher(key, rule.recursive))
		policy.WriteString(")\n")
		policy.WriteString("(allow file-read-metadata file-test-existence ")
		policy.WriteString(seatbeltMatcher(key, rule.recursive))
		policy.WriteString(")\n")
		if rule.protect {
			policy.WriteString("(deny file-write-unlink (require-all (vnode-type DIRECTORY) (literal (param \"")
			policy.WriteString(key)
			policy.WriteString("\"))))\n")
		}
	}
	for index, rule := range metadataRules {
		key := fmt.Sprintf("METADATA_ROOT_%d", index)
		definitions[key] = rule.path
		policy.WriteString("(allow file-read-metadata file-test-existence (literal (param \"")
		policy.WriteString(key)
		policy.WriteString("\")))\n")
	}
	if networkProxy != nil && networkProxy.Port() != "" {
		policy.WriteString("(allow network-outbound (remote ip \"localhost:")
		policy.WriteString(networkProxy.Port())
		policy.WriteString("\"))\n")
	}
	return policy.String(), definitions, nil
}

// seatbeltAncestorRules 只允许查看授权路径父目录的元数据，便于系统解析绝对路径，
// 但不会因此获得这些父目录下其他文件的读取权限。
func seatbeltAncestorRules(rules []seatbeltPathRule) []seatbeltPathRule {
	ancestors := make([]seatbeltPathRule, 0)
	seen := make(map[string]bool)
	for _, rule := range rules {
		current := filepath.Dir(filepath.Clean(rule.path))
		for current != "." && current != string(filepath.Separator) {
			if !seen[current] {
				seen[current] = true
				ancestors = append(ancestors, seatbeltPathRule{path: current})
			}
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
			current = parent
		}
	}
	return ancestors
}

func seatbeltMatcher(key string, recursive bool) string {
	if recursive {
		return "(subpath (param \"" + key + "\"))"
	}
	return "(literal (param \"" + key + "\"))"
}

func canonicalSeatbeltRules(rules []seatbeltPathRule) []seatbeltPathRule {
	result := make([]seatbeltPathRule, 0, len(rules))
	seen := make(map[string]bool)
	for _, rule := range rules {
		pathValue := strings.TrimSpace(rule.path)
		if pathValue == "" {
			continue
		}
		canonical, err := canonicalWorkspaceTarget(pathValue)
		if err != nil {
			continue
		}
		key := canonical + fmt.Sprintf(":%t", rule.recursive)
		if seen[key] {
			continue
		}
		seen[key] = true
		rule.path = canonical
		result = append(result, rule)
	}
	return result
}

func shellToolchainReadRules() []seatbeltPathRule {
	rules := make([]seatbeltPathRule, 0)
	for _, directory := range filepath.SplitList(os.Getenv("PATH")) {
		directory = strings.TrimSpace(directory)
		if directory == "" {
			continue
		}
		rules = append(rules, seatbeltPathRule{path: directory, recursive: true})
		if filepath.Base(directory) == "bin" {
			parent := filepath.Dir(directory)
			if parent != string(filepath.Separator) && pathContainsGoToolchain(directory) {
				rules = append(rules, seatbeltPathRule{path: parent, recursive: true})
			}
		}
	}
	return rules
}

func pathContainsGoToolchain(directory string) bool {
	for _, name := range []string{"go", "go.exe"} {
		info, err := os.Stat(filepath.Join(directory, name))
		if err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func restrictedShellEnvironment(tempRoot string, proxy *restrictedNetworkProxy) []string {
	result := make([]string, 0, len(os.Environ())+8)
	for _, entry := range os.Environ() {
		key := strings.ToUpper(strings.SplitN(entry, "=", 2)[0])
		if sensitiveShellEnvironmentKey(key) || isProxyEnvironmentKey(key) || key == "TMPDIR" || key == "TMP" || key == "TEMP" || key == "PATH" {
			continue
		}
		result = append(result, entry)
	}
	result = append(result,
		"TERM=dumb",
		"PAGER=cat",
		"GIT_PAGER=cat",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"COLUMNS=120",
		"LINES=40",
		"TMPDIR="+tempRoot,
		"TMP="+tempRoot,
		"TEMP="+tempRoot,
		"PATH="+restrictedShellPath(),
	)
	if proxy != nil {
		proxyURL := proxy.URL()
		result = append(result,
			"HTTP_PROXY="+proxyURL,
			"http_proxy="+proxyURL,
			"HTTPS_PROXY="+proxyURL,
			"https_proxy="+proxyURL,
			"NO_PROXY=",
			"no_proxy=",
		)
	}
	return result
}

func restrictedShellPath() string {
	directories := make([]string, 0)
	for _, candidate := range []string{
		"/Applications/Xcode.app/Contents/Developer/usr/bin",
		"/Library/Developer/CommandLineTools/usr/bin",
	} {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			directories = append(directories, candidate)
		}
	}
	directories = append(directories, filepath.SplitList(os.Getenv("PATH"))...)
	return strings.Join(directories, string(os.PathListSeparator))
}

func sensitiveShellEnvironmentKey(key string) bool {
	if key == "SSH_AUTH_SOCK" || strings.HasPrefix(key, "AWS_") {
		return true
	}
	for _, fragment := range []string{"TOKEN", "SECRET", "PASSWORD", "API_KEY", "APIKEY", "CREDENTIAL", "COOKIE"} {
		if strings.Contains(key, fragment) {
			return true
		}
	}
	return false
}

func isProxyEnvironmentKey(key string) bool {
	switch key {
	case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY":
		return true
	default:
		return false
	}
}

func grantedNetworkDomains(grants []domain.PermissionResource) []string {
	result := make([]string, 0)
	seen := make(map[string]bool)
	for _, grant := range grants {
		if grant.Kind != domain.PermissionResourceNetwork {
			continue
		}
		domainName := strings.ToLower(strings.TrimSpace(grant.Domain))
		if domainName == "" || seen[domainName] {
			continue
		}
		seen[domainName] = true
		result = append(result, domainName)
	}
	return result
}
