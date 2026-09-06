package observability

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxDetailBytes = 256 << 10
const maxTraceDetailBytes = 10 << 20

var credentialPattern = regexp.MustCompile(`(?i)(bearer\s+[^\s"',;]+|(?:sk-|ghp_|github_pat_|xox[baprs]-)[A-Za-z0-9_\-]{8,}|(?:api[_-]?key|access[_-]?token|password|secret)\s*[:=]\s*[^\s,;]+)`)
var jsonCredentialPattern = regexp.MustCompile(`(?i)("(?:[^"\\]*(?:authorization|api[_-]?key|cookie|password|secret|access[_-]?token|refresh[_-]?token|private[_-]?key)[^"\\]*)"\s*:\s*)("(?:\\.|[^"\\])*"|[^,}\s]+)`)
var absolutePathPattern = regexp.MustCompile(`(^|[\s"'=:])(?:/[A-Za-z0-9_.-]+(?:/[^\s"'<>]*)?|[A-Za-z]:[\\/][^\s"'<>]+)`)
var urlPattern = regexp.MustCompile(`https?://[^\s"'<>]+`)
var identifierPattern = regexp.MustCompile(`^[a-zA-Z0-9_.:/ -]{1,160}$`)
var routePattern = regexp.MustCompile(`^(?:[A-Z]+ )?/[a-zA-Z0-9_/{}.*$-]{0,150}$`)

func safeText(value string) string {
	// 工具结果和模型 arguments 常把 JSON 放在字符串内，不能只依赖结构化键过滤。
	value = jsonCredentialPattern.ReplaceAllString(value, `${1}"[已脱敏]"`)
	value = credentialPattern.ReplaceAllString(value, "[已脱敏]")
	value = absolutePathPattern.ReplaceAllString(value, "${1}[本地路径]")
	return urlPattern.ReplaceAllStringFunc(value, func(v string) string {
		u, err := url.Parse(v)
		if err != nil {
			return "[地址已隐藏]"
		}
		hadPrivate := u.User != nil || u.RawQuery != "" || u.Fragment != ""
		u.User = nil
		u.RawQuery = ""
		u.Fragment = ""
		if hadPrivate {
			return u.String() + "[参数已隐藏]"
		}
		return u.String()
	})
}
func sensitiveKey(key string) bool {
	k := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
	for _, token := range []string{"authorization", "apikey", "cookie", "password", "secret", "accesstoken", "refreshtoken", "privatekey", "reasoningcontent", "thinking", "base64", "imagedata", "audiodata"} {
		if strings.Contains(k, token) {
			return true
		}
	}
	return false
}

// redactValue 在复制时限制深度和字节预算，避免先序列化巨大输入再截断。
func redactValue(v reflect.Value, budget *int, depth int, truncated *bool) any {
	if !v.IsValid() {
		return nil
	}
	if *budget <= 0 || depth > 16 {
		*truncated = true
		return "[已截断]"
	}
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		depth++
		if depth > 16 {
			*truncated = true
			return "[已截断]"
		}
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.String:
		str := v.String()
		if len(str) > *budget {
			str = str[:*budget]
			for !utf8.ValidString(str) && len(str) > 0 {
				str = str[:len(str)-1]
			}
			*truncated = true
		}
		*budget -= len(str)
		return safeText(str)
	case reflect.Bool:
		*budget -= 8
		return v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		*budget -= 24
		return v.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		*budget -= 24
		return v.Uint()
	case reflect.Float32, reflect.Float64:
		*budget -= 24
		return v.Float()
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return "[二进制内容不采集]"
		}
		out := []any{}
		for i := 0; i < v.Len(); i++ {
			if *budget <= 0 || i >= 1024 {
				*truncated = true
				break
			}
			out = append(out, redactValue(v.Index(i), budget, depth+1, truncated))
		}
		return out
	case reflect.Map:
		out := map[string]any{}
		it := v.MapRange()
		for it.Next() {
			if *budget <= 0 || len(out) >= 256 {
				*truncated = true
				break
			}
			key := fmt.Sprint(it.Key().Interface())
			if len(key) > 128 {
				key = key[:128]
				*truncated = true
			}
			*budget -= len(key) + 8
			if sensitiveKey(key) {
				out[key] = "[已脱敏]"
			} else {
				out[key] = redactValue(it.Value(), budget, depth+1, truncated)
			}
		}
		return out
	case reflect.Struct:
		out := map[string]any{}
		typ := v.Type()
		for i := 0; i < v.NumField(); i++ {
			f := typ.Field(i)
			if f.PkgPath != "" {
				continue
			}
			key := strings.Split(f.Tag.Get("json"), ",")[0]
			if key == "-" {
				continue
			}
			if key == "" {
				key = f.Name
			}
			if *budget <= 0 {
				*truncated = true
				break
			}
			*budget -= len(key) + 8
			if sensitiveKey(key) {
				out[key] = "[已脱敏]"
			} else {
				out[key] = redactValue(v.Field(i), budget, depth+1, truncated)
			}
		}
		return out
	default:
		return "[未采集]"
	}
}
func redactDetail(value any) (any, bool) {
	budget := maxDetailBytes / 2
	truncated := false
	out := redactValue(reflect.ValueOf(value), &budget, 0, &truncated)
	encoded, err := json.Marshal(out)
	if err != nil || len(encoded) > maxDetailBytes {
		return "[内容超限，未采集]", true
	}
	return out, truncated
}

var allowedAttributes = map[string]bool{
	"gen_ai.provider.name": true, "gen_ai.operation.name": true, "gen_ai.request.model": true, "gen_ai.response.model": true, "gen_ai.request.reasoning.level": true, "gen_ai.response.finish_reasons": true,
	"provider": true, "model": true, "requested_model": true, "response_model": true, "reasoning_effort": true, "purpose": true, "tool": true, "tool_name": true, "iteration": true, "attempt": true, "error_type": true, "finish_reason": true,
	"http.request.method": true, "http.route": true, "http.response.status_code": true, "error.type": true,
	"nocode.queue_wait_ms": true, "nocode.iteration": true, "nocode.logical_call_id": true,
	"nocode.attempt": true, "nocode.retry_delay_ms": true, "nocode.tool_name": true,
	"nocode.tool_call_id": true, "nocode.execution_attempt": true, "nocode.permission_allowed": true,
	"nocode.permission_scope": true, "nocode.permission_required": true,
	"nocode.context_tokens_before": true, "nocode.context_tokens_after": true,
	"nocode.forced": true, "nocode.compaction_strategy": true, "nocode.requested_model": true,
	"nocode.message_count": true, "nocode.tool_count": true, "nocode.first_output_ms": true,
	"nocode.first_text_ms": true, "nocode.request_duration_ms": true, "nocode.headers_ms": true,
	"nocode.usage_available": true, "nocode.permission_wait_ms": true,
	"nocode.transport_attempts": true,
}

func cleanAttributes(input map[string]any) map[string]any {
	out := map[string]any{}
	for key, v := range input {
		if len(out) >= 64 {
			break
		}
		if sensitiveKey(key) || strings.Contains(key, "prompt") || strings.Contains(key, "content") || strings.Contains(key, "path") || strings.Contains(key, "url") {
			continue
		}
		if !allowedAttributes[key] {
			continue
		}
		switch val := v.(type) {
		case string:
			if key == "http.route" && routePattern.MatchString(val) {
				out[key] = val
			} else if identifierPattern.MatchString(val) && safeText(val) == val {
				out[key] = val
			}
		case bool, int, int32, int64, uint, uint32, uint64, float32, float64:
			out[key] = val
		case []string:
			values := []string{}
			for _, item := range val {
				if len(values) >= 8 {
					break
				}
				if identifierPattern.MatchString(item) && safeText(item) == item {
					values = append(values, item)
				}
			}
			out[key] = values
		}
	}
	return out
}
