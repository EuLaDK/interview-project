package document

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDocumentProjection(test *testing.T) {
	body, raw, err := normalize(json.RawMessage(`{"type":"doc","content":[
      {"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"规则"}]},
      {"type":"paragraph","content":[{"type":"text","text":"第一行","marks":[{"type":"bold"}]},{"type":"hardBreak"},{"type":"text","text":"第二行","marks":[{"type":"link","attrs":{"href":"https://example.org","target":"_self"}}]}]},
      {"type":"requirementBlock","attrs":{"requirementId":"REQ-008"}},
      {"type":"requirementBlock","attrs":{"requirementId":"REQ-008"}}]}`))
	if err != nil || body != "规则\n第一行\n第二行\n[REQ-008]\n[REQ-008]" || strings.Contains(string(raw), "_self") {
		test.Fatalf("投影错误 %s %v", body, err)
	}
}

func TestDocumentRejectsInvalidNodes(test *testing.T) {
	for _, child := range []string{
		`{"type":"script"}`, `{"type":"heading","attrs":{"level":12}}`,
		`{"type":"requirementBlock","attrs":{"requirementId":"REQ-002","description":"假正文"}}`,
		`{"type":"requirementBlock","attrs":{"requirementId":"P-2/REQ-001"}}`,
		`{"type":"paragraph","content":[{"type":"text","text":"地址","marks":[{"type":"link","attrs":{"href":"javascript:alert(1)"}}]}]}`,
		`{"type":"bulletList","content":[{"type":"paragraph"}]}`,
		strings.Repeat(`{"type":"blockquote","content":[`, 34) + `{"type":"paragraph"}` + strings.Repeat(`]}`, 34),
	} {
		if _, _, err := normalize(json.RawMessage(`{"type":"doc","content":[` + child + `]}`)); err == nil {
			test.Fatalf("错误接受 %s", child)
		}
	}
}
