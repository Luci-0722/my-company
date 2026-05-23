package resources

import (
	"strings"
)

// frontmatter 表示 Markdown 文件头部的简单 YAML 字段集合。
type frontmatter map[string]string

// parseFrontmatter 将 Markdown 拆分为 frontmatter 和正文。
func parseFrontmatter(raw string) (frontmatter, string) {
	text := strings.TrimSpace(raw)
	if !strings.HasPrefix(text, "---") {
		return frontmatter{}, text
	}

	rest := text[3:]
	close := strings.Index(rest, "\n---")
	if close < 0 {
		return frontmatter{}, text
	}

	fmText := strings.TrimSpace(rest[:close])
	body := strings.TrimSpace(rest[close+4:])
	return parseSimpleYAML(fmText), body
}

// parseSimpleYAML 解析项目配置中常用的 key: value 形式。
func parseSimpleYAML(raw string) frontmatter {
	values := frontmatter{}
	currentListKey := ""
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "- ") && currentListKey != "" {
			item := trimYAMLScalar(strings.TrimSpace(strings.TrimPrefix(line, "- ")))
			if item == "" {
				continue
			}
			if values[currentListKey] == "" {
				values[currentListKey] = item
			} else {
				values[currentListKey] += "," + item
			}
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			currentListKey = ""
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			currentListKey = ""
			continue
		}
		value = trimYAMLScalar(value)
		values[key] = value
		if value == "" {
			currentListKey = key
		} else {
			currentListKey = ""
		}
	}
	return values
}

// get 读取多个候选字段中的第一个非空值。
func (fm frontmatter) get(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(fm[key]); value != "" {
			return value
		}
	}
	return ""
}

// getBool 读取布尔字段，不存在时返回默认值。
func (fm frontmatter) getBool(defaultValue bool, keys ...string) bool {
	value := strings.ToLower(fm.get(keys...))
	if value == "" {
		return defaultValue
	}
	return value == "true" || value == "yes" || value == "1"
}

// getList 读取逗号分隔或 YAML 行内数组形式的字符串列表。
func (fm frontmatter) getList(keys ...string) []string {
	value := fm.get(keys...)
	if value == "" {
		return nil
	}
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "[")
	value = strings.TrimSuffix(value, "]")
	parts := strings.Split(value, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		item := trimYAMLScalar(part)
		if item != "" {
			items = append(items, item)
		}
	}
	return items
}

func trimYAMLScalar(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"'`)
	return value
}
