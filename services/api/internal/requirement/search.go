package requirement

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/document"
	"traceplan/api/internal/knowledge"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

// 检索和异步构建索引共用相同的文本格式，同一版资料才能复用词频。
func SearchText(card project.Card) string {
	return strings.Join(append([]string{card.Title, card.Description}, card.Criteria...), "\n")
}

func searchSources(db *gorm.DB, uid, audience string, recipients ...string) (map[string]project.Card, map[string]int, error) {
	cards, err := Cards(db)
	if err != nil {
		return nil, nil, err
	}
	docs, err := document.Common(db, append([]string{uid}, recipients...))
	if err != nil {
		return nil, nil, err
	}
	versions := map[string]int{}
	// 文档只在本次授权查询中临时计算，不写入面向全项目的需求索引。
	for _, doc := range docs {
		// 在生成候选之前分离受众；私有词频和引用路径也不能影响项目答案。
		if (audience == "project" && doc.Visibility != "PROJECT") || (audience == "supplement" && doc.Visibility == "PROJECT") {
			continue
		}
		code := "DOC-" + strconv.FormatInt(doc.ID, 10)
		cards[code] = project.Card{ID: code, Title: doc.Title, Description: doc.Body, Version: doc.Version}
		versions[code] = doc.Version
	}
	for id, c := range cards {
		if c.Status == "CONFIRMED" && audience != "supplement" {
			versions[id] = c.Version
		}
	}
	return cards, versions, err
}

func registerSearch(api *gin.RouterGroup, db *gorm.DB) {
	api.Match([]string{"GET", "POST"}, "/search", func(c *gin.Context) {
		query, mode, audience := c.Query("q"), c.Query("mode"), c.Query("audience")
		var recipients []string
		if c.Request.Method == "POST" {
			input, ok := httpapi.Bind[struct {
				Q, Mode, Audience string
				Recipients        []string
			}](c)
			if !ok {
				return
			}
			query, mode, audience = input.Q, input.Mode, input.Audience
			recipients = input.Recipients
		}
		query = strings.TrimSpace(query)
		if mode == "" {
			mode = "hybrid"
		}
		if audience == "" {
			audience = "personal"
		}
		if !httpapi.Valid(query, 300) || (mode != "keyword" && mode != "vector" && mode != "hybrid") {
			httpapi.Fail(c, 400, "INVALID", "请检查检索词和检索方式")
			return
		}
		conn := db.WithContext(c.Request.Context())
		if !validAudience(audience) {
			httpapi.Fail(c, 400, "INVALID", "检索范围无效")
			return
		}
		ids, err := recipientIDs(conn, c.GetString("userID"), audience, recipients)
		if audienceError(c, err) {
			return
		}
		cards, versions, err := searchSources(conn, c.GetString("userID"), audience, ids...)
		if httpapi.DatabaseError(c, err) {
			return
		}
		links := []knowledge.SearchLink{}
		if mode == "hybrid" && audience != "supplement" {
			links, err = knowledge.SearchLinks(conn, cards, versions)
			if httpapi.DatabaseError(c, err) {
				return
			}
		}
		sources := map[string]string{}
		for code := range versions {
			sources[code] = SearchText(cards[code])
		}
		hits := []struct {
			Code, Via string
			Score     float64
		}{}
		if len(sources) > 0 {
			err = aiclient.Post(conn, "search", gin.H{"query": query, "mode": mode, "project": project.Current(conn), "sources": sources, "versions": versions, "links": links}, &hits)
			if err != nil || hits == nil || len(hits) > 8 {
				httpapi.Fail(c, 503, "SEARCH_FAILED", "检索暂不可用，可继续使用列表筛选")
				return
			}
		}
		// 排序期间可能发布新修订或撤销成员权限。只用数据库原文生成引用，绝不透传模型文本。
		ids, err = recipientIDs(conn, c.GetString("userID"), audience, recipients)
		if audienceError(c, err) {
			return
		}
		fresh, current, err := searchSources(conn, c.GetString("userID"), audience, ids...)
		if httpapi.DatabaseError(c, err) {
			return
		}
		var member bool
		if httpapi.DatabaseError(c, conn.Raw("SELECT EXISTS(SELECT 1 FROM app.project_members WHERE project_id=? AND user_id=?)", project.Current(conn), c.GetString("userID")).Scan(&member).Error) {
			return
		}
		if !member {
			httpapi.Fail(c, 404, "NOT_FOUND", "项目不可见")
			return
		}
		if !maps.Equal(versions, current) {
			httpapi.Fail(c, 409, "STALE", "资料已更新，请重新检索")
			return
		}
		if mode == "hybrid" && audience != "supplement" {
			latest, err := knowledge.SearchLinks(conn, fresh, current)
			if httpapi.DatabaseError(c, err) {
				return
			}
			if !slices.Equal(links, latest) {
				httpapi.Fail(c, 409, "STALE", "关系已更新，请重新检索")
				return
			}
		}
		items := []gin.H{}
		seen := map[string]bool{}
		for _, hit := range hits {
			card := fresh[hit.Code]
			if current[hit.Code] == 0 || seen[hit.Code] || hit.Score < 0 || hit.Score > 1.000001 {
				httpapi.Fail(c, 503, "SEARCH_FAILED", "检索结果无效")
				return
			}
			item := gin.H{"code": hit.Code, "version": card.Version, "title": card.Title, "quote": card.Description, "score": hit.Score, "via": hit.Via}
			if hit.Via != "" {
				link := knowledge.Path(links, hit.Via, hit.Code)
				if link == nil {
					httpapi.Fail(c, 503, "SEARCH_FAILED", "引用路径无效")
					return
				}
				item["relation"] = link
				item["viaVersion"] = current[hit.Via]
			}
			seen[hit.Code] = true
			items = append(items, item)
		}
		c.JSON(200, items)
	})
}
