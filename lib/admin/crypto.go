package admin

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	PasswordHashAlgorithm  = "pbkdf2_sha256"
	PasswordHashIterations = 310000
	PasswordSaltBytes      = 32
	PasswordKeyBytes       = 32
	MinPasswordLength      = 12
	MaxPasswordBytes       = 256

	TOTPPeriodSeconds = 30
	TOTPDigits        = 6
	TOTPSkewSteps     = 1
	TOTPSecretBytes   = 20

	AuditGenesisHash = "GENESIS"
)

var (
	ErrWeakPassword = errors.New("admin: 密码长度须不少于 12 位，且包含大写字母、小写字母、数字和符号中的至少 3 类")

	dummyPasswordSalt []byte
	dummyPasswordHash []byte
)

func init() {
	dummyPasswordSalt = make([]byte, PasswordSaltBytes)
	dummyPasswordHash = make([]byte, PasswordKeyBytes)
	_, _ = rand.Read(dummyPasswordSalt)
	_, _ = rand.Read(dummyPasswordHash)
}

// ValidatePasswordPolicy 校验管理员密码强度策略
func ValidatePasswordPolicy(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return ErrWeakPassword
	}
	if len(password) > MaxPasswordBytes {
		return fmt.Errorf("%w（密码长度超出上限）", ErrWeakPassword)
	}

	var hasUpper, hasLower, hasDigit, hasSymbol bool
	for _, r := range password {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w（密码不可包含控制字符）", ErrWeakPassword)
		}
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		default:
			hasSymbol = true
		}
	}

	categories := 0
	if hasUpper {
		categories++
	}
	if hasLower {
		categories++
	}
	if hasDigit {
		categories++
	}
	if hasSymbol {
		categories++
	}
	if categories < 3 {
		return ErrWeakPassword
	}
	return nil
}

// HashAdminPassword 使用 PBKDF2-SHA256 与 32 字节随机盐计算管理员密码哈希
func HashAdminPassword(password string) (string, error) {
	salt := make([]byte, PasswordSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("生成密码随机盐失败: %w", err)
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, PasswordHashIterations, PasswordKeyBytes)
	if err != nil {
		return "", fmt.Errorf("派生密码摘要失败: %w", err)
	}
	return fmt.Sprintf("%s$%d$%s$%s",
		PasswordHashAlgorithm,
		PasswordHashIterations,
		hex.EncodeToString(salt),
		hex.EncodeToString(dk),
	), nil
}

// VerifyAdminPassword 使用常时间比较校验明文密码是否匹配存储哈希
func VerifyAdminPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != PasswordHashAlgorithm {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 10000 || iterations > 2000000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	expected, err := hex.DecodeString(parts[3])
	if err != nil || len(expected) == 0 {
		return false
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(dk, expected) == 1
}

// DummyVerifyAdminPassword 用户名不存在时做一次等耗时校验
func DummyVerifyAdminPassword(password string) {
	dk, err := pbkdf2.Key(sha256.New, password, dummyPasswordSalt, PasswordHashIterations, PasswordKeyBytes)
	if err == nil {
		_ = subtle.ConstantTimeCompare(dk, dummyPasswordHash)
	}
}

// GenerateRandomToken 使用加密级随机源生成指定字节长度的十六进制随机令牌
func GenerateRandomToken(byteLen int) (string, error) {
	if byteLen <= 0 {
		byteLen = 32
	}
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成随机令牌失败: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// SHA256Hex 计算字符串的 SHA-256 小写十六进制摘要
func SHA256Hex(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])
}

// ConstantTimeEqualString 常时间比较两个字符串
func ConstantTimeEqualString(a, b string) bool {
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	if subtle.ConstantTimeCompare(ha[:], hb[:]) != 1 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// GenerateTOTPSecret 生成 160 位无填充 Base32 编码的 TOTP 共享密钥
func GenerateTOTPSecret() (string, error) {
	raw := make([]byte, TOTPSecretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("生成 TOTP 密钥失败: %w", err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), nil
}

// BuildTOTPAuthURI 构造标准 otpauth URI，便于导入双因素认证器
func BuildTOTPAuthURI(issuer, accountName, secret string) string {
	cleanIssuer := strings.TrimSpace(issuer)
	if cleanIssuer == "" {
		cleanIssuer = "TianWenAdmin"
	}
	cleanAccount := strings.TrimSpace(accountName)
	label := url.PathEscape(cleanIssuer + ":" + cleanAccount)
	q := url.Values{}
	q.Set("secret", normalizeTOTPSecret(secret))
	q.Set("issuer", cleanIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", strconv.Itoa(TOTPDigits))
	q.Set("period", strconv.Itoa(TOTPPeriodSeconds))
	return fmt.Sprintf("otpauth://totp/%s?%s", label, q.Encode())
}

func normalizeTOTPSecret(secret string) string {
	cleaned := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	return strings.TrimRight(cleaned, "=")
}

func decodeTOTPSecret(secret string) ([]byte, error) {
	normalized := normalizeTOTPSecret(secret)
	if normalized == "" {
		return nil, fmt.Errorf("TOTP 密钥为空")
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(normalized)
}

func computeHOTP(key []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))

	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", code%1000000)
}

// ComputeTOTPCode 计算指定时刻对应的 6 位 RFC 6238 动态验证码与时间步长
func ComputeTOTPCode(secret string, at time.Time) (string, int64, error) {
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return "", 0, err
	}
	step := at.Unix() / TOTPPeriodSeconds
	return computeHOTP(key, step), step, nil
}

// VerifyTOTPCode 在前后一个时间步容错窗口内校验 6 位动态码，并拒绝重放已使用步长
func VerifyTOTPCode(secret, code string, at time.Time, lastUsedStep int64) (int64, bool) {
	trimmed := strings.TrimSpace(code)
	if len(trimmed) != TOTPDigits {
		return 0, false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < '0' || trimmed[i] > '9' {
			return 0, false
		}
	}

	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return 0, false
	}

	baseStep := at.Unix() / TOTPPeriodSeconds
	for offset := int64(-TOTPSkewSteps); offset <= TOTPSkewSteps; offset++ {
		step := baseStep + offset
		if step < 0 || step <= lastUsedStep {
			continue
		}
		expected := computeHOTP(key, step)
		if subtle.ConstantTimeCompare([]byte(trimmed), []byte(expected)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// ComputeAuditEntryHash 计算审计记录链式 SHA-256 摘要
func ComputeAuditEntryHash(
	prevHash string,
	adminID int64,
	adminUsername string,
	clientIP string,
	action string,
	targetType string,
	targetID string,
	detailJSON string,
	createdAt int64,
) string {
	h := sha256.New()
	fields := []string{
		prevHash,
		strconv.FormatInt(adminID, 10),
		adminUsername,
		clientIP,
		action,
		targetType,
		targetID,
		detailJSON,
		strconv.FormatInt(createdAt, 10),
	}
	for _, f := range fields {
		h.Write([]byte(strconv.Itoa(len(f))))
		h.Write([]byte{':'})
		h.Write([]byte(f))
		h.Write([]byte{'|'})
	}
	return hex.EncodeToString(h.Sum(nil))
}
