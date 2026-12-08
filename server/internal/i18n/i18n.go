// Package i18n provides request-scoped localization for public API errors.
package i18n

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
)

// Locale identifies one supported public API language.
type Locale string

const (
	LocaleChinese Locale = "zh-CN"
	LocaleEnglish Locale = "en"
)

// Negotiate selects a supported locale from an HTTP Accept-Language value or gRPC metadata.
// Parameters: header contains the client language preferences.
// Returns: the best supported locale, defaulting to Simplified Chinese.
// Throws: none.
func Negotiate(header string) Locale {
	if strings.TrimSpace(header) == "" {
		return LocaleChinese
	}
	preferences := make([]languagePreference, 0)
	for _, item := range strings.Split(header, ",") {
		parts := strings.SplitN(strings.TrimSpace(item), ";", 2)
		language := strings.ToLower(strings.TrimSpace(parts[0]))
		quality := 1.0
		if len(parts) == 2 {
			quality = qualityValue(parts[1])
		}
		if quality == 0 {
			continue
		}
		preferences = append(preferences, languagePreference{
			language: language,
			quality:  quality,
		})
	}
	sort.SliceStable(preferences, func(left, right int) bool {
		return preferences[left].quality > preferences[right].quality
	})
	for _, preference := range preferences {
		switch preference.language {
		case "zh", "zh-cn", "zh-hans":
			return LocaleChinese
		case "en", "en-us", "en-gb":
			return LocaleEnglish
		}
	}
	return LocaleChinese
}

type languagePreference struct {
	language string
	quality  float64
}

func qualityValue(value string) float64 {
	parts := strings.SplitN(strings.TrimSpace(value), "=", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[0]) != "q" {
		return 0
	}
	quality, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || quality < 0 || quality > 1 {
		return 0
	}
	return quality
}

// LocalizeError converts a public error at a transport boundary without exposing internal failures.
// Parameters: err is the service error; locale is the negotiated request language.
// Returns: a translated API error preserving its HTTP code and reason.
// Throws: none; errors are returned as API errors.
func LocalizeError(err error, locale Locale) error {
	if err == nil {
		return nil
	}
	apiErr := kratoserrors.FromError(err)
	if apiErr.Code >= 500 && apiErr.Reason == "" {
		return kratoserrors.New(int(apiErr.Code), apiErr.Reason, translated(locale, "operation failed"))
	}
	message := translateMessage(locale, apiErr.Message)
	localized := kratoserrors.New(int(apiErr.Code), apiErr.Reason, message)
	if apiErr.Metadata != nil {
		localized = localized.WithMetadata(apiErr.Metadata)
	}
	return localized
}

func translateMessage(locale Locale, message string) string {
	if locale == LocaleEnglish {
		return message
	}
	if translatedMessage, ok := chineseMessages[message]; ok {
		return translatedMessage
	}
	if strings.HasPrefix(message, "invalid ") {
		return translateValidation(message)
	}
	if strings.Contains(message, "password must contain 8 to 32 visible ASCII characters") {
		return "密码长度须为 8 到 32 个可见 ASCII 字符，且至少包含字母、数字、符号中的两类"
	}
	return genericMessage(locale, message)
}

// Translate returns a localized catalog message while leaving English diagnostics intact.
// Parameters: locale is the selected language; message is a stable catalog key.
// Returns: the localized message or the original text when no catalog entry exists.
// Throws: none.
func Translate(locale Locale, message string) string {
	return translateMessage(locale, message)
}

func translateValidation(message string) string {
	field, reason, ok := validationParts(message)
	if !ok {
		return "请求参数无效"
	}
	return fmt.Sprintf("请求参数无效：%s %s", field, translateValidationReason(reason))
}

func validationParts(message string) (string, string, bool) {
	colon := strings.Index(message, ": ")
	if colon < 0 {
		return "", "", false
	}
	fieldStart := strings.LastIndex(message[:colon], ".") + 1
	field := message[fieldStart:colon]
	reason := strings.SplitN(message[colon+2:], " | caused by:", 2)[0]
	if field == "" || reason == "" {
		return "", "", false
	}
	return field, reason, true
}

func translateValidationReason(reason string) string {
	switch {
	case strings.Contains(reason, "length must be between"):
		if match := validationLengthRange.FindStringSubmatch(reason); len(match) == 3 {
			return fmt.Sprintf("长度须在 %s 到 %s 个字符之间", match[1], match[2])
		}
		return "长度不符合要求"
	case strings.Contains(reason, "length must be at most"):
		if match := validationLengthMaximum.FindStringSubmatch(reason); len(match) == 2 {
			return fmt.Sprintf("长度不得超过 %s 个字符", match[1])
		}
		return "长度不符合要求"
	case strings.Contains(reason, "must be greater than 0"):
		return "必须大于 0"
	case strings.Contains(reason, "does not match regex pattern"):
		return "格式不正确"
	case strings.Contains(reason, "valid email address"):
		return "须为有效的电子邮箱地址"
	case strings.Contains(reason, "must contain at least"):
		if match := validationMinimumItems.FindStringSubmatch(reason); len(match) == 2 {
			return fmt.Sprintf("至少需要包含 %s 个项目", match[1])
		}
		return "至少需要包含一个项目"
	case strings.Contains(reason, "must be in list"):
		return "值不在允许的范围内"
	case strings.Contains(reason, "must not be in list"):
		return "不能使用未指定值"
	case strings.Contains(reason, "must be inside range"):
		return "数值超出允许范围"
	case strings.Contains(reason, "one of the defined enum values"):
		return "枚举值无效"
	case strings.Contains(reason, "embedded message failed validation"), strings.Contains(reason, "typed-nil"):
		return "嵌套字段校验未通过"
	default:
		return "格式不符合要求"
	}
}

var (
	validationLengthRange   = regexp.MustCompile(`value length must be between ([0-9]+) and ([0-9]+) (?:runes|bytes), inclusive`)
	validationLengthMaximum = regexp.MustCompile(`value length must be at most ([0-9]+) (?:runes|bytes)`)
	validationMinimumItems  = regexp.MustCompile(`value must contain at least ([0-9]+) item`)
)

func genericMessage(locale Locale, message string) string {
	if locale == LocaleEnglish {
		return message
	}
	return "操作失败，请稍后重试"
}

func translated(locale Locale, message string) string {
	if locale == LocaleEnglish {
		return message
	}
	return genericMessage(locale, message)
}

// #nosec G101 -- this catalog contains credential labels and validation messages, never credential values.
var chineseMessages = map[string]string{
	"invalid configuration data":                                "配置数据无效",
	"operation conflicts with current configuration":            "操作与当前配置冲突",
	"operation conflicts with current state":                    "操作与当前状态冲突",
	"permission denied":                                         "没有执行此操作的权限",
	"resource not found":                                        "请求的资源不存在",
	"invalid request":                                           "请求参数无效",
	"operation failed":                                          "操作失败，请稍后重试",
	"authentication failed":                                     "身份验证失败",
	"authentication is unavailable":                             "身份验证服务暂不可用",
	"password change required":                                  "请先修改密码",
	"API key authentication failed":                             "API 密钥验证失败",
	"runtime config read failed":                                "读取运行时配置失败",
	"invalid runtime config request":                            "运行时配置请求无效",
	"runtime config was not found":                              "运行时配置不存在",
	"setup status is unavailable":                               "无法获取初始化状态",
	"HTTP setup request required":                               "此操作需要通过 HTTP 请求",
	"request origin is not allowed":                             "请求来源不被允许",
	"administrator setup is already complete":                   "管理员初始化已完成",
	"administrator setup failed":                                "管理员初始化失败",
	"administrator credentials are required":                    "必须提供管理员账号和密码",
	"administrator credentials are invalid":                     "管理员账号或密码无效",
	"administrator name is invalid":                             "管理员名称无效",
	"client address is invalid":                                 "客户端地址无效",
	"HTTP authentication request required":                      "此操作需要通过 HTTP 请求",
	"username or email already exists":                          "用户名或电子邮箱已存在",
	"self registration is disabled":                             "当前未开放自主注册",
	"too many authentication attempts":                          "身份验证尝试次数过多，请稍后重试",
	"HTTP request is unavailable":                               "HTTP 请求不可用",
	"public request address is invalid":                         "公开请求地址无效",
	"asset request is invalid":                                  "资源请求无效",
	"asset operation is not permitted":                          "无权执行此资源操作",
	"asset scope was not found":                                 "资源范围不存在",
	"asset upload was already completed":                        "资源上传已完成",
	"uploaded asset failed integrity validation":                "上传的资源未通过完整性校验",
	"asset operation failed":                                    "资源操作失败，请稍后重试",
	"method not allowed":                                        "不支持此请求方法",
	"request rate limit exceeded":                               "请求频率超限，请稍后重试",
	"missing role":                                              "缺少角色",
	"duplicate role":                                            "角色重复",
	"unknown role":                                              "角色无效",
	"duplicate permission":                                      "权限重复",
	"unknown permission":                                        "权限无效",
	"owner permissions cannot be restricted":                    "所有者权限不能受限",
	"object storage is unavailable":                             "对象存储暂不可用",
	"unable to read web content":                                "无法读取网页内容",
	"Bad Request":                                               "请求无效",
	"Internal Server Error":                                     "服务器内部错误",
	"Unauthorized":                                              "未授权",
	"Not Found":                                                 "请求的资源不存在",
	"Method Not Allowed":                                        "不支持此请求方法",
	"Requested Range Not Satisfiable":                           "请求范围无效或无法满足",
	"management credentials are not accepted by object storage": "对象存储请求不接受管理凭据",
	"invalid or expired upload ticket":                          "上传凭证无效或已过期",
	"content type does not match upload ticket":                 "请求内容类型与上传凭证不匹配",
	"content length does not match upload ticket":               "请求内容长度与上传凭证不匹配",
}
