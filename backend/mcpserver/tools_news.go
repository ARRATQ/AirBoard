package mcpserver

import (
	"context"
	"net/http"
	"net/url"

	"airboard/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type newsListInput struct {
	listInput
	Status string `json:"status,omitempty" jsonschema:"published or draft; omit for both"`
}

type slugInput struct {
	Slug string `json:"slug" jsonschema:"slug returned by the list or create tool"`
}

type createNewsInput struct {
	Title          string `json:"title" jsonschema:"article title"`
	Content        string `json:"content" jsonschema:"article body in Markdown (headings, lists, tables, links, images by URL, code). HTML is not interpreted."`
	Publish        bool   `json:"publish" jsonschema:"true: publish now, readers are notified by email and in the app. false: save a draft."`
	Summary        string `json:"summary,omitempty" jsonschema:"plain-text summary, 300 characters at most"`
	Type           string `json:"type,omitempty" jsonschema:"article type slug from get_publishing_options (default: article)"`
	Priority       string `json:"priority,omitempty" jsonschema:"normal (default), important or urgent"`
	CategoryID     *uint  `json:"category_id,omitempty" jsonschema:"id from news_categories"`
	TagIDs         []uint `json:"tag_ids,omitempty" jsonschema:"ids from tags"`
	TargetGroupIDs []uint `json:"target_group_ids,omitempty" jsonschema:"groups allowed to read it; omit for everyone, if the person may publish site-wide"`
	CoverImage     string `json:"cover_image,omitempty" jsonschema:"cover image URL (https) or AirBoard /uploads/ path"`
	ExpiresAt      string `json:"expires_at,omitempty" jsonschema:"when the article stops being shown, with UTC offset"`
}

type updateNewsInput struct {
	Slug           string  `json:"slug" jsonschema:"article to change"`
	Title          *string `json:"title,omitempty"`
	Content        *string `json:"content,omitempty" jsonschema:"new body in Markdown; replaces the whole body, and any colours, callouts or videos set in the editor are lost"`
	Publish        *bool   `json:"publish,omitempty" jsonschema:"true to publish, false to take it back to draft; omit to leave as is"`
	Summary        *string `json:"summary,omitempty"`
	Type           *string `json:"type,omitempty"`
	Priority       *string `json:"priority,omitempty" jsonschema:"normal, important or urgent"`
	CategoryID     *uint   `json:"category_id,omitempty"`
	TagIDs         *[]uint `json:"tag_ids,omitempty" jsonschema:"replaces all tags"`
	TargetGroupIDs *[]uint `json:"target_group_ids,omitempty" jsonschema:"replaces the target groups"`
	CoverImage     *string `json:"cover_image,omitempty"`
}

func (w *caller) addNewsTools(server *mcp.Server) {
	add(w, server, readTool("list_news", "List articles", "List articles the person manages, drafts included, newest first."), w.listNews)
	add(w, server, readTool("get_news", "Read an article", "Read one article with its body in Markdown."), w.getNews)
	add(w, server, createTool("create_news", "Create an article", "Write a news article, published immediately or saved as a draft."), w.createNews)
	add(w, server, updateTool("update_news", "Update an article", "Change an article, publish a draft or unpublish. Only the given fields change. Publishing an existing draft does not send notifications."), w.updateNews)
}

func (w *caller) newsView(n models.News, withContent bool) map[string]any {
	v := map[string]any{
		"slug": n.Slug, "title": n.Title, "summary": n.Summary, "type": n.Type, "priority": n.Priority,
		"published": n.IsPublished, "published_at": n.PublishedAt, "expires_at": n.ExpiresAt,
		"author": authorName(n.Author), "tags": tagRefs(n.Tags), "audience": audience(n.TargetGroups),
		"url": w.srv.baseURL + "/news/" + url.PathEscape(n.Slug),
	}
	if n.Category != nil {
		v["category"] = ref{n.Category.ID, n.Category.Name}
	}
	if withContent {
		v["content"] = richTextToMarkdown(n.Content)
		v["cover_image"] = n.CoverImage
	}
	return v
}

func (w *caller) listNews(ctx context.Context, in newsListInput) (any, error) {
	if err := oneOf("status", in.Status, "published", "draft"); err != nil {
		return nil, err
	}
	q := in.query()
	q.Set("sort", "created_at")
	if in.Status != "" {
		q.Set("status", in.Status)
	}
	var res models.NewsListResponse
	if err := w.call(ctx, http.MethodGet, "/group-admin/news", q, nil, &res); err != nil {
		return nil, err
	}
	items := make([]map[string]any, len(res.News))
	for i, n := range res.News {
		items[i] = w.newsView(n, false)
	}
	return map[string]any{"news": items, "total": res.Total, "page": res.Page, "total_pages": res.TotalPages}, nil
}

func (w *caller) loadNews(ctx context.Context, slug string) (n models.News, err error) {
	err = w.call(ctx, http.MethodGet, "/news/article/"+url.PathEscape(slug), nil, nil, &n)
	return n, err
}

func (w *caller) getNews(ctx context.Context, in slugInput) (any, error) {
	n, err := w.loadNews(ctx, in.Slug)
	if err != nil {
		return nil, err
	}
	return w.newsView(n, true), nil
}

func checkNews(req models.NewsRequest) error {
	return firstError(
		maxLength("title", req.Title, 255), maxLength("summary", req.Summary, 300),
		oneOf("priority", req.Priority, "normal", "important", "urgent"), checkCover(req.CoverImage))
}

func (w *caller) createNews(ctx context.Context, in createNewsInput) (any, error) {
	content, err := markdownToRichText(in.Content)
	if err != nil {
		return nil, err
	}
	expires, err := parseWhen("expires_at", in.ExpiresAt, nil)
	if err != nil {
		return nil, err
	}
	req := models.NewsRequest{
		Title: in.Title, Summary: in.Summary, Content: content, CoverImage: in.CoverImage,
		Type: in.Type, Priority: in.Priority, IsPublished: in.Publish, ExpiresAt: expires,
		CategoryID: in.CategoryID, TagIDs: in.TagIDs, TargetGroupIDs: in.TargetGroupIDs,
	}
	if err := checkNews(req); err != nil {
		return nil, err
	}
	var created models.News
	if err := w.call(ctx, http.MethodPost, w.managePrefix(models.PermNewsManage)+"/news", nil, req, &created); err != nil {
		return nil, err
	}
	return w.newsView(created, false), nil
}

func (w *caller) updateNews(ctx context.Context, in updateNewsInput) (any, error) {
	n, err := w.loadNews(ctx, in.Slug)
	if err != nil {
		return nil, err
	}
	// La route remplace tous les champs : on repart des valeurs actuelles
	req := models.NewsRequest{
		Title: n.Title, Summary: n.Summary, Content: n.Content, CoverImage: n.CoverImage, Type: n.Type,
		Priority: n.Priority, IsPinned: n.IsPinned, IsPublished: n.IsPublished, ExpiresAt: n.ExpiresAt,
		CategoryID: n.CategoryID,
	}
	set(&req.Title, in.Title)
	set(&req.Summary, in.Summary)
	set(&req.CoverImage, in.CoverImage)
	set(&req.Type, in.Type)
	set(&req.Priority, in.Priority)
	set(&req.IsPublished, in.Publish)
	set(&req.TagIDs, in.TagIDs)
	set(&req.TargetGroupIDs, in.TargetGroupIDs)
	if in.CategoryID != nil {
		req.CategoryID = in.CategoryID
	}
	if in.Content != nil {
		if req.Content, err = markdownToRichText(*in.Content); err != nil {
			return nil, err
		}
	}
	if err := checkNews(req); err != nil {
		return nil, err
	}
	var updated models.News
	if err := w.call(ctx, http.MethodPut, w.managePrefix(models.PermNewsManage)+"/news/"+url.PathEscape(n.Slug), nil, req, &updated); err != nil {
		return nil, err
	}
	return w.newsView(updated, false), nil
}
