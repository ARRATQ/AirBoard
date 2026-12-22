package mcpserver

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"airboard/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Descriptions en anglais, comme il est d'usage pour les modèles ; les messages d'erreur sont
// ceux de l'API. Aucun outil ne supprime : on dépublie ou on clôt, ce qui se rattrape.

func readTool(name, title, description string) *mcp.Tool {
	closed := false
	return &mcp.Tool{Name: name, Title: title, Description: description,
		Annotations: &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, OpenWorldHint: &closed}}
}

func createTool(name, title, description string) *mcp.Tool {
	no := false
	return &mcp.Tool{Name: name, Title: title, Description: description,
		Annotations: &mcp.ToolAnnotations{Title: title, DestructiveHint: &no, OpenWorldHint: &no}}
}

func updateTool(name, title, description string) *mcp.Tool {
	yes, no := true, false
	return &mcp.Tool{Name: name, Title: title, Description: description,
		Annotations: &mcp.ToolAnnotations{Title: title, DestructiveHint: &yes, IdempotentHint: true, OpenWorldHint: &no}}
}

// add enregistre un outil dont le résultat est renvoyé en JSON, et journalise son usage.
func add[In any](w *caller, server *mcp.Server, tool *mcp.Tool, run func(context.Context, In) (any, error)) {
	mcp.AddTool(server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := run(ctx, in)
		if err != nil {
			log.Printf("[MCP] %s par le compte %d via %q : %v", tool.Name, w.user.ID, w.client, err)
			return nil, nil, err
		}
		log.Printf("[MCP] %s par le compte %d via %q", tool.Name, w.user.ID, w.client)
		return nil, out, nil
	})
}

// addTools n'expose que les modules où le compte peut publier.
func (w *caller) addTools(server *mcp.Server) {
	add(w, server, readTool("get_publishing_options", "Get publishing options",
		"What the signed-in person may publish, and the ids of the categories, tags, article types and target groups to use. Call this first."),
		w.publishingOptions)
	if w.access.Scope(models.PermNewsManage) != "" {
		w.addNewsTools(server)
	}
	if w.access.Scope(models.PermEventsManage) != "" {
		w.addEventTools(server)
	}
	if w.access.Scope(models.PermPollsManage) != "" {
		w.addPollTools(server)
	}
	if w.access.Role == "admin" {
		w.addAnnouncementTools(server)
	}
}

type ref struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type empty struct{}

func (w *caller) publishingOptions(ctx context.Context, _ empty) (any, error) {
	type module struct {
		// Audience : « everyone » si la personne peut publier pour tout le site
		Audience string `json:"audience"`
		Groups   []ref  `json:"target_groups"`
	}
	modules := map[string]*module{}
	for key, perm := range map[string]string{
		"news": models.PermNewsManage, "events": models.PermEventsManage, "polls": models.PermPollsManage,
	} {
		scope := w.access.Scope(perm)
		if scope == "" {
			continue
		}
		m := &module{Audience: "everyone, or only the listed groups", Groups: []ref{}}
		if scope != models.ScopeAll {
			m.Audience = "only the listed groups: at least one target group is required"
		}
		if err := w.call(ctx, http.MethodGet, "/group-admin/managed-groups", url.Values{"permission": {perm}}, nil, &m.Groups); err != nil {
			// Sans groupe géré, l'API refuse : la personne ne peut rien publier dans ce module
			m.Groups = []ref{}
		}
		modules[key] = m
	}
	out := map[string]any{
		"signed_in_as":             strings.TrimSpace(w.user.FirstName + " " + w.user.LastName),
		"username":                 w.user.Username,
		"can_publish":              modules,
		"can_manage_announcements": w.access.Role == "admin",
	}
	lists := []struct{ key, path string }{{"tags", "/news/tags"}}
	if modules["news"] != nil {
		lists = append(lists, struct{ key, path string }{"news_categories", "/news/categories"})
		var types []models.NewsType
		if err := w.call(ctx, http.MethodGet, "/news/types", url.Values{"active": {"true"}}, nil, &types); err != nil {
			return nil, err
		}
		slugs := map[string]string{}
		for _, t := range types {
			slugs[t.Slug] = t.Name
		}
		out["news_types"] = slugs
	}
	if modules["events"] != nil {
		lists = append(lists, struct{ key, path string }{"event_categories", "/events/categories"})
	}
	for _, l := range lists {
		refs := []ref{}
		if err := w.call(ctx, http.MethodGet, l.path, nil, nil, &refs); err != nil {
			return nil, err
		}
		out[l.key] = refs
	}
	return out, nil
}

// --- Outils communs ---------------------------------------------------------------------

type listInput struct {
	Search   string `json:"search,omitempty" jsonschema:"text to look for in titles and descriptions (max 100 characters)"`
	Page     int    `json:"page,omitempty" jsonschema:"page number, from 1"`
	PageSize int    `json:"page_size,omitempty" jsonschema:"results per page, 1 to 50 (default 20)"`
}

func (l listInput) query() url.Values {
	size := l.PageSize
	if size <= 0 {
		size = 20
	}
	q := url.Values{"page": {strconv.Itoa(max(l.Page, 1))}, "page_size": {strconv.Itoa(min(size, 50))}}
	if l.Search != "" {
		q.Set("search", l.Search)
	}
	return q
}

// set applique un champ facultatif d'une modification.
func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func oneOf(field, value string, allowed ...string) error {
	if value == "" {
		return nil
	}
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return fmt.Errorf("%s: %q is not valid, use one of: %s", field, value, strings.Join(allowed, ", "))
}

func maxLength(field, value string, limit int) error {
	if n := utf8.RuneCountInString(value); n > limit {
		return fmt.Errorf("%s: %d characters, %d at most", field, n, limit)
	}
	return nil
}

func checkCover(cover string) error {
	if cover != "" && !safeMediaURL(cover) {
		return fmt.Errorf("cover_image: use an http(s) image URL or an existing AirBoard /uploads/ path")
	}
	return nil
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func loadZone(name string) (*time.Location, error) {
	loc, err := time.LoadLocation(name)
	if err != nil || name == "" || name == "Local" {
		return nil, fmt.Errorf("timezone: %q is not an IANA time zone (example: Africa/Casablanca)", name)
	}
	return loc, nil
}

// parseWhen lit une date : avec décalage explicite, sinon à l'heure du fuseau donné.
func parseWhen(field, value string, loc *time.Location) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return &t, nil
	}
	if loc != nil {
		for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
			if t, err := time.ParseInLocation(layout, value, loc); err == nil {
				return &t, nil
			}
		}
		return nil, fmt.Errorf("%s: %q is not a date, use 2006-01-02T15:04", field, value)
	}
	return nil, fmt.Errorf("%s: %q needs a UTC offset (2006-01-02T15:04:05+01:00) or the timezone field", field, value)
}

func groupRefs(groups []models.Group) []ref {
	out := make([]ref, len(groups))
	for i, g := range groups {
		out[i] = ref{g.ID, g.Name}
	}
	return out
}

func groupIDs(groups []models.Group) []uint {
	out := make([]uint, len(groups))
	for i, g := range groups {
		out[i] = g.ID
	}
	return out
}

func tagRefs(tags []models.Tag) []ref {
	out := make([]ref, len(tags))
	for i, t := range tags {
		out[i] = ref{t.ID, t.Name}
	}
	return out
}

func tagIDs(tags []models.Tag) []uint {
	out := make([]uint, len(tags))
	for i, t := range tags {
		out[i] = t.ID
	}
	return out
}

func authorName(u models.User) string {
	if name := strings.TrimSpace(u.FirstName + " " + u.LastName); name != "" {
		return name
	}
	return u.Username
}

func audience(groups []models.Group) any {
	if len(groups) == 0 {
		return "everyone"
	}
	return groupRefs(groups)
}
