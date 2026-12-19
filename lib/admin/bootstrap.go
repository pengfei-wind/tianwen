package admin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// BootstrapINIConfig 管理员引导 INI 配置内容
type BootstrapINIConfig struct {
	Username      string
	Password      string
	Role          string
	ResetPassword bool
}

// EnsureBootstrapINITemplate 在指定路径尚不存在时写入空白的管理员引导 INI 模板
func EnsureBootstrapINITemplate(path string) error {
	cleaned := strings.TrimSpace(path)
	if cleaned == "" {
		return nil
	}
	if _, err := os.Stat(cleaned); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	dir := filepath.Dir(cleaned)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("创建管理员引导配置目录失败: %w", err)
		}
	}

	content := strings.Join([]string{
		"[bootstrap]",
		"username =",
		"password =",
		"role = superadmin",
		"reset_password = false",
		"",
	}, "\n")

	if err := os.WriteFile(cleaned, []byte(content), 0600); err != nil {
		return fmt.Errorf("写入管理员引导模板失败: %w", err)
	}
	return nil
}

// ParseBootstrapINI 解析管理员引导 INI 文件内容，兼容 UTF-8 BOM、CRLF 与注释行
func ParseBootstrapINI(raw []byte) (BootstrapINIConfig, error) {
	cfg := BootstrapINIConfig{
		Role: RoleSuperAdmin,
	}

	text := strings.TrimPrefix(string(raw), "\xef\xbb\xbf")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	section := ""
	lines := strings.Split(text, "\n")
	for idx, line := range lines {
		lineNo := idx + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section = strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			continue
		}
		if section != "" && section != "bootstrap" && section != "admin" {
			continue
		}

		eq := strings.IndexByte(trimmed, '=')
		if eq <= 0 {
			return cfg, fmt.Errorf("管理员引导配置第 %d 行格式无效，应为 key = value", lineNo)
		}
		key := strings.ToLower(strings.TrimSpace(trimmed[:eq]))
		val := strings.TrimSpace(trimmed[eq+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}

		switch key {
		case "username", "user":
			cfg.Username = strings.TrimSpace(val)
		case "password", "pass":
			cfg.Password = val
		case "role":
			if trimmedRole := strings.ToLower(strings.TrimSpace(val)); trimmedRole != "" {
				cfg.Role = trimmedRole
			}
		case "reset_password", "reset":
			if parsed, ok := parseINIBool(val); ok {
				cfg.ResetPassword = parsed
			} else {
				return cfg, fmt.Errorf("管理员引导配置第 %d 行 reset_password 值无效: %q", lineNo, val)
			}
		}
	}

	return cfg, nil
}

func parseINIBool(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "0", "false", "no", "off":
		return false, true
	case "1", "true", "yes", "on":
		return true, true
	default:
		return false, false
	}
}

// ApplyBootstrapINI 读取引导 INI 创建管理员或重置密码，完成后清空明文密码
func ApplyBootstrapINI(path string, authStore *AuthStore) (bool, error) {
	cleaned := strings.TrimSpace(path)
	if cleaned == "" || authStore == nil {
		return false, nil
	}

	raw, err := os.ReadFile(cleaned)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("读取管理员引导配置失败: %w", err)
	}

	cfg, err := ParseBootstrapINI(raw)
	if err != nil {
		return false, err
	}
	if cfg.Username == "" || cfg.Password == "" {
		return false, nil
	}

	cleanUser, err := ValidateAdminUsername(cfg.Username)
	if err != nil {
		return false, err
	}
	if !IsValidRole(cfg.Role) {
		return false, ErrInvalidRole
	}
	if err := ValidatePasswordPolicy(cfg.Password); err != nil {
		return false, err
	}

	existing, err := authStore.GetAdminByUsername(cleanUser)
	if err != nil && !errors.Is(err, ErrAdminNotFound) {
		return false, err
	}

	if existing == nil {
		created, createErr := authStore.CreateAdmin(cleanUser, cfg.Password, cfg.Role)
		if createErr != nil {
			return false, createErr
		}
		_, _ = authStore.RecordAudit(AuditEntry{
			AdminUsername: "config",
			ClientIP:      "local",
			Action:        "config.bootstrap_admin",
			TargetType:    "admin",
			TargetID:      strconv.FormatInt(created.AdminID, 10),
			Detail: map[string]any{
				"username": created.Username,
				"role":     created.Role,
			},
		})
		if scrubErr := scrubBootstrapINI(cleaned, created.Username, created.Role, "created"); scrubErr != nil {
			return true, fmt.Errorf("管理员已创建但擦除明文密码失败: %w", scrubErr)
		}
		return true, nil
	}

	if cfg.ResetPassword {
		if resetErr := authStore.ResetAdminPassword(existing.Username, cfg.Password); resetErr != nil {
			return false, resetErr
		}
		_, _ = authStore.RecordAudit(AuditEntry{
			AdminUsername: "config",
			ClientIP:      "local",
			Action:        "config.reset_password",
			TargetType:    "admin",
			TargetID:      strconv.FormatInt(existing.AdminID, 10),
			Detail: map[string]any{
				"username":         existing.Username,
				"sessions_revoked": true,
			},
		})
		if scrubErr := scrubBootstrapINI(cleaned, existing.Username, existing.Role, "password_reset"); scrubErr != nil {
			return true, fmt.Errorf("管理员密码已重置但擦除明文密码失败: %w", scrubErr)
		}
		return true, nil
	}

	if scrubErr := scrubBootstrapINI(cleaned, existing.Username, existing.Role, "already_exists_scrubbed"); scrubErr != nil {
		return false, fmt.Errorf("擦除管理员引导配置残留明文失败: %w", scrubErr)
	}
	return false, nil
}

func scrubBootstrapINI(path, username, role, _ string) error {
	content := strings.Join([]string{
		"[bootstrap]",
		fmt.Sprintf("username = %s", username),
		"password =",
		fmt.Sprintf("role = %s", role),
		"reset_password = false",
		"",
	}, "\n")

	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		return err
	}
	_ = os.Chmod(path, 0600)
	return nil
}
