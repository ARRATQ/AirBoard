package mcpserver

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"airboard/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type createAnnouncementInput struct {
	Title     string `json:"title"`
	Active    bool   `json:"active" jsonschema:"true: show it to everyone (from start_date if given) and notify by email now. false: save it hidden."`
	Content   string `json:"content,omitempty" jsonschema:"short plain text, no Markdown"`
	Type      string `json:"type,omitempty" jsonschema:"info (default), success, warning or error"`
	Priority  int    `json:"priority,omitempty" jsonschema:"higher is shown first (default 0)"`
	StartDate string `json:"start_date,omitempty" jsonschema:"when it starts showing, with UTC offset or in timezone"`
	EndDate   string `json:"end_date,omitempty" jsonschema:"when it stops showing, same format"`
	Timezone  string `json:"timezone,omitempty" jsonschema:"IANA time zone of dates without UTC offset"`
}

type updateAnnouncementInput struct {
	ID        uint    `json:"id"`
	Title     *string `json:"title,omitempty"`
	Active    *bool   `json:"active,omitempty" jsonschema:"true to show, false to hide"`
	Content   *string `json:"content,omitempty" jsonschema:"plain text"`
	Type      *string `json:"type,omitempty" jsonschema:"info, success, warning or error"`
	Priority  *int    `json:"priority,omitempty"`
	StartDate *string `json:"start_date,omitempty" jsonschema:"empty string to remove"`
	EndDate   *string `json:"end_date,omitempty" jsonschema:"empty string to remove"`
	Timezone  string  `json:"timezone,omitempty" jsonschema:"IANA time zone of dates without UTC offset"`
}

func (w *caller) addAnnouncementTools(server *mcp.Server) {
	add(w, server, readTool("list_announcements", "List announcements", "List the announcements shown in the portal's banner, hidden ones included."), w.listAnnouncements)
	add(w, server, createTool("create_announcement", "Create an announcement", "Create a site-wide banner announcement, for short messages everyone must see."), w.createAnnouncement)
	add(w, server, updateTool("update_announcement", "Update an announcement", "Change, show or hide an announcement. Only the given fields change."), w.updateAnnouncement)
}

// parseOptionalZone : le fuseau n'est nécessaire que pour une date sans décalage.
func parseOptionalZone(field, value, zone string) (*time.Time, error) {
	var loc *time.Location
	if zone != "" {
		var err error
		if loc, err = loadZone(zone); err != nil {
			return nil, err
		}
	}
	return parseWhen(field, value, loc)
}

func checkAnnouncement(req models.AnnouncementRequest) error {
	return oneOf("type", req.Type, "info", "success", "warning", "error")
}

func (w *caller) listAnnouncements(ctx context.Context, _ empty) (any, error) {
	var list []models.Announcement
	if err := w.call(ctx, http.MethodGet, "/admin/announcements", nil, nil, &list); err != nil {
		return nil, err
	}
	return map[string]any{"announcements": list}, nil
}

func (w *caller) createAnnouncement(ctx context.Context, in createAnnouncementInput) (any, error) {
	req := models.AnnouncementRequest{Title: in.Title, Content: in.Content, Type: in.Type, Priority: in.Priority, IsActive: in.Active}
	if req.Type == "" {
		req.Type = "info"
	}
	var err error
	if req.StartDate, err = parseOptionalZone("start_date", in.StartDate, in.Timezone); err != nil {
		return nil, err
	}
	if req.EndDate, err = parseOptionalZone("end_date", in.EndDate, in.Timezone); err != nil {
		return nil, err
	}
	if err := checkAnnouncement(req); err != nil {
		return nil, err
	}
	var created models.Announcement
	if err := w.call(ctx, http.MethodPost, "/admin/announcements", nil, req, &created); err != nil {
		return nil, err
	}
	return created, nil
}

func (w *caller) updateAnnouncement(ctx context.Context, in updateAnnouncementInput) (any, error) {
	path := fmt.Sprintf("/admin/announcements/%d", in.ID)
	var a models.Announcement
	if err := w.call(ctx, http.MethodGet, path, nil, nil, &a); err != nil {
		return nil, err
	}
	req := models.AnnouncementRequest{Title: a.Title, Content: a.Content, Type: a.Type, Priority: a.Priority,
		IsActive: a.IsActive, StartDate: a.StartDate, EndDate: a.EndDate}
	set(&req.Title, in.Title)
	set(&req.Content, in.Content)
	set(&req.Type, in.Type)
	set(&req.Priority, in.Priority)
	set(&req.IsActive, in.Active)
	var err error
	if in.StartDate != nil {
		if req.StartDate, err = parseOptionalZone("start_date", *in.StartDate, in.Timezone); err != nil {
			return nil, err
		}
	}
	if in.EndDate != nil {
		if req.EndDate, err = parseOptionalZone("end_date", *in.EndDate, in.Timezone); err != nil {
			return nil, err
		}
	}
	if err := checkAnnouncement(req); err != nil {
		return nil, err
	}
	var updated models.Announcement
	if err := w.call(ctx, http.MethodPut, path, nil, req, &updated); err != nil {
		return nil, err
	}
	return updated, nil
}
