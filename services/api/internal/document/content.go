package document

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Web 只提交一个内容源。服务端按节点顺序生成搜索、图谱和旧客户端都能使用的正文。
type node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Text    string         `json:"text,omitempty"`
	Marks   []mark         `json:"marks,omitempty"`
	Content []node         `json:"content,omitempty"`
}

type mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

var invalidContent = errors.New("请检查文档格式、链接和需求编号")
var requirementCode = regexp.MustCompile(`^REQ-[0-9]{1,16}$`)
var language = regexp.MustCompile(`^[a-zA-Z0-9_+#-]{1,40}$`)

func validMarks(marks []mark) bool {
	seen := map[string]bool{}
	for _, item := range marks {
		if seen[item.Type] {
			return false
		}
		seen[item.Type] = true
		switch item.Type {
		case "bold", "italic", "strike", "code", "underline":
			if len(item.Attrs) != 0 {
				return false
			}
		case "link":
			address, _ := item.Attrs["href"].(string)
			parsed, err := url.Parse(address)
			if err != nil || parsed.Hostname() == "" || parsed.User != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
				return false
			}
			// 不信任客户端提供的 HTML 属性，渲染时由编辑器统一补齐 rel 和 target。
			for key, value := range item.Attrs {
				switch key {
				case "href":
				case "target", "rel", "class", "title":
					delete(item.Attrs, key)
				default:
					return false
				}
				if value != nil {
					if _, ok := value.(string); !ok {
						return false
					}
				}
			}
		default:
			return false
		}
	}
	return !seen["code"] || len(marks) == 1
}

func validAttrs(item node) bool {
	attrs := item.Attrs
	switch item.Type {
	case "requirementBlock":
		code, _ := attrs["requirementId"].(string)
		return len(attrs) == 1 && requirementCode.MatchString(code)
	case "heading":
		level, _ := attrs["level"].(float64)
		return len(attrs) == 1 && (level == 1 || level == 2 || level == 3)
	case "orderedList":
		for key, value := range attrs {
			if key == "type" && value == nil {
				continue
			}
			start, ok := value.(float64)
			if key != "start" || !ok || start < 1 || start > 999999 || float64(int(start)) != start {
				return false
			}
		}
		return true
	case "codeBlock":
		for key, value := range attrs {
			tag, _ := value.(string)
			if key != "language" || (value != nil && !language.MatchString(tag)) {
				return false
			}
		}
		return true
	default:
		return len(attrs) == 0
	}
}

func render(item node, depth int, output *strings.Builder) error {
	if depth > 32 || !validAttrs(item) || (item.Type != "text" && (item.Text != "" || len(item.Marks) > 0)) {
		return invalidContent
	}
	inline := false
	switch item.Type {
	case "doc", "blockquote", "bulletList", "orderedList", "listItem":
		if len(item.Content) == 0 {
			return invalidContent
		}
	case "paragraph", "heading", "codeBlock":
		inline = true
	case "text", "requirementBlock", "hardBreak", "horizontalRule":
		if len(item.Content) != 0 {
			return invalidContent
		}
		switch item.Type {
		case "text":
			if item.Text == "" || !validMarks(item.Marks) {
				return invalidContent
			}
			output.WriteString(item.Text)
		case "requirementBlock":
			output.WriteString("[" + item.Attrs["requirementId"].(string) + "]")
		case "hardBreak":
			output.WriteByte('\n')
		case "horizontalRule":
			output.WriteString("---")
		}
	default:
		return invalidContent
	}
	for index, child := range item.Content {
		// 校验父子关系，避免只读页面和编辑器对同一份 JSON 作不同的修复。
		switch item.Type {
		case "bulletList", "orderedList":
			if child.Type != "listItem" {
				return invalidContent
			}
		case "paragraph", "heading":
			if child.Type != "text" && child.Type != "hardBreak" {
				return invalidContent
			}
		case "codeBlock":
			if child.Type != "text" || len(child.Marks) > 0 {
				return invalidContent
			}
		default:
			if child.Type == "doc" || child.Type == "text" || child.Type == "hardBreak" || child.Type == "listItem" {
				return invalidContent
			}
			if item.Type == "listItem" && index == 0 && child.Type != "paragraph" {
				return invalidContent
			}
		}
		if !inline && index > 0 {
			output.WriteByte('\n')
		}
		if err := render(child, depth+1, output); err != nil {
			return err
		}
	}
	return nil
}

func normalize(raw json.RawMessage) (string, json.RawMessage, error) {
	var root node
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var body strings.Builder
	if decoder.Decode(&root) != nil || root.Type != "doc" || render(root, 0, &body) != nil {
		return "", nil, invalidContent
	}
	canonical, err := json.Marshal(root)
	return body.String(), canonical, err
}
