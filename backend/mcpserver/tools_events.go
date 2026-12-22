package mcpserver

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"airboard/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type eventListInput struct {
	listInput
	From string `json:"from,omitempty" jsonschema:"only events starting on or after this day (YYYY-MM-DD)"`
	To   string `json:"to,omitempty" jsonschema:"only events starting before this day (YYYY-MM-DD)"`
}

type createEventInput struct {
	Title          string `json:"title"`
	StartDate      string `json:"start_date" jsonschema:"start, local time in timezone: 2006-01-02T15:04, or 2006-01-02 for an all-day event"`
	Timezone       string `json:"timezone" jsonschema:"IANA time zone of the dates, for example Africa/Casablanca"`
	Publish        bool   `json:"publish" jsonschema:"true: publish now, the audience may be notified by email. false: save a draft."`
	EndDate        string `json:"end_date,omitempty" jsonschema:"end, same format as start_date"`
	AllDay         bool   `json:"all_day,omitempty"`
	Description    string `json:"description,omitempty" jsonschema:"description in Markdown"`
	Location       string `json:"location,omitempty"`
	Priority       string `json:"priority,omitempty" jsonschema:"low, normal (default), high or urgent"`
	Status         string `json:"status,omitempty" jsonschema:"confirmed (default), tentative or cancelled"`
	CategoryID     *uint  `json:"category_id,omitempty" jsonschema:"id from event_categories"`
	TagIDs         []uint `json:"tag_ids,omitempty" jsonschema:"ids from tags"`
	TargetGroupIDs []uint `json:"target_group_ids,omitempty" jsonschema:"groups allowed to see it; omit for everyone, if the person may publish site-wide"`
	CoverImage     string `json:"cover_image,omitempty" jsonschema:"cover image URL (https) or AirBoard /uploads/ path"`
}

type updateEventInput struct {
	Slug           string  `json:"slug" jsonschema:"event to change"`
	Title          *string `json:"title,omitempty"`
	StartDate      *string `json:"start_date,omitempty" jsonschema:"local time in the event's time zone, or in timezone if given"`
	EndDate        *string `json:"end_date,omitempty" jsonschema:"same format; empty string to remove the end"`
	Timezone       *string `json:"timezone,omitempty" jsonschema:"IANA time zone; changing it alone does not move the event"`
	AllDay         *bool   `json:"all_day,omitempty"`
	Publish        *bool   `json:"publish,omitempty" jsonschema:"true to publish, false to take it back to draft; omit to leave as is"`
	Description    *string `json:"description,omitempty" jsonschema:"new description in Markdown; replaces the whole text"`
	Location       *string `json:"location,omitempty"`
	Priority       *string `json:"priority,omitempty" jsonschema:"low, normal, high or urgent"`
	Status         *string `json:"status,omitempty" jsonschema:"confirmed, tentative or cancelled"`
	CategoryID     *uint   `json:"category_id,omitempty"`
	TagIDs         *[]uint `json:"tag_ids,omitempty" jsonschema:"replaces all tags"`
	TargetGroupIDs *[]uint `json:"target_group_ids,omitempty" jsonschema:"replaces the target groups"`
	CoverImage     *string `json:"cover_image,omitempty"`
}

func (w *caller) addEventTools(server *mcp.Server) {
	add(w, server, readTool("list_events", "List events", "List events the person manages, drafts included, by start date."), w.listEvents)
	add(w, server, readTool("get_event", "Read an event", "Read one event with its description in Markdown."), w.getEvent)
	add(w, server, createTool("create_event", "Create an event", "Add an event to the calendar, published immediately or saved as a draft. Recurring events are not supported."), w.createEvent)
	add(w, server, updateTool("update_event", "Update an event", "Change, publish, unpublish or cancel (status) an event. Only the given fields change; a recurrence set in AirBoard is kept."), w.updateEvent)
}

func (w *caller) eventView(e models.Event, withDescription bool) map[string]any {
	v := map[string]any{
		"slug": e.Slug, "title": e.Title, "start_date": e.StartDate, "end_date": e.EndDate, "all_day": e.IsAllDay,
		"timezone": e.Timezone, "recurring": e.IsRecurring, "location": e.Location, "priority": e.Priority,
		"status": e.Status, "published": e.IsPublished, "author": authorName(e.Author),
		"tags": tagRefs(e.Tags), "audience": audience(e.TargetGroups),
		"url": w.srv.baseURL + "/events/" + url.PathEscape(e.Slug),
	}
	// Heures lues dans le fuseau de l'événement, comme l'assistant les écrit
	if loc, err := loadZone(e.Timezone); err == nil {
		v["start_date"] = e.StartDate.In(loc)
		if e.EndDate != nil {
			v["end_date"] = e.EndDate.In(loc)
		}
	}
	if e.Category != nil {
		v["category"] = ref{e.Category.ID, e.Category.Name}
	}
	if withDescription {
		v["description"] = richTextToMarkdown(e.Description)
		v["cover_image"] = e.CoverImage
	}
	return v
}

func (w *caller) listEvents(ctx context.Context, in eventListInput) (any, error) {
	q := in.query()
	for key, day := range map[string]string{"start_date": in.From, "end_date": in.To} {
		if day == "" {
			continue
		}
		if len(day) != len("2006-01-02") {
			return nil, oneOf(key, day, "YYYY-MM-DD")
		}
		q.Set(key, day)
	}
	var res models.EventListResponse
	if err := w.call(ctx, http.MethodGet, "/group-admin/events", q, nil, &res); err != nil {
		return nil, err
	}
	items := make([]map[string]any, len(res.Events))
	for i, e := range res.Events {
		items[i] = w.eventView(e, false)
	}
	return map[string]any{"events": items, "total": res.Total, "page": res.Page, "total_pages": res.TotalPages}, nil
}

func (w *caller) loadEvent(ctx context.Context, slug string) (e models.Event, err error) {
	err = w.call(ctx, http.MethodGet, "/events/"+url.PathEscape(slug), nil, nil, &e)
	return e, err
}

func (w *caller) getEvent(ctx context.Context, in slugInput) (any, error) {
	e, err := w.loadEvent(ctx, in.Slug)
	if err != nil {
		return nil, err
	}
	return w.eventView(e, true), nil
}

func checkEvent(req models.EventRequest) error {
	return firstError(
		maxLength("title", req.Title, 255), maxLength("location", req.Location, 500),
		maxLength("cover_image", req.CoverImage, 500), checkCover(req.CoverImage),
		oneOf("priority", req.Priority, "low", "normal", "high", "urgent"),
		oneOf("status", req.Status, "confirmed", "tentative", "cancelled"))
}

func (w *caller) createEvent(ctx context.Context, in createEventInput) (any, error) {
	loc, err := loadZone(in.Timezone)
	if err != nil {
		return nil, err
	}
	start, err := parseWhen("start_date", in.StartDate, loc)
	if err != nil {
		return nil, err
	}
	end, err := parseWhen("end_date", in.EndDate, loc)
	if err != nil {
		return nil, err
	}
	description, err := markdownToRichText(in.Description)
	if err != nil {
		return nil, err
	}
	req := models.EventRequest{
		Title: in.Title, Description: description, EndDate: end, IsAllDay: in.AllDay, Timezone: in.Timezone,
		Location: in.Location, Priority: in.Priority, Status: in.Status, CoverImage: in.CoverImage,
		IsPublished: in.Publish, CategoryID: in.CategoryID, TagIDs: in.TagIDs, TargetGroupIDs: in.TargetGroupIDs,
	}
	if start != nil {
		req.StartDate = *start
	}
	if err := checkEvent(req); err != nil {
		return nil, err
	}
	var created models.Event
	if err := w.call(ctx, http.MethodPost, w.managePrefix(models.PermEventsManage)+"/events", nil, req, &created); err != nil {
		return nil, err
	}
	return w.eventView(created, false), nil
}

func (w *caller) updateEvent(ctx context.Context, in updateEventInput) (any, error) {
	e, err := w.loadEvent(ctx, in.Slug)
	if err != nil {
		return nil, err
	}
	// La route remplace tous les champs, tags et groupes compris : on repart de l'existant
	req := models.EventRequest{
		Title: e.Title, Description: e.Description, StartDate: e.StartDate, EndDate: e.EndDate, IsAllDay: e.IsAllDay,
		Timezone: e.Timezone, IsRecurring: e.IsRecurring, RecurrenceRule: e.RecurrenceRule, RecurrenceEnd: e.RecurrenceEnd,
		RecurrenceExceptions: e.RecurrenceExceptions, Location: e.Location, ExternalLinks: e.ExternalLinks, Color: e.Color,
		Priority: e.Priority, Status: e.Status, CoverImage: e.CoverImage, IsPublished: e.IsPublished, PublishedAt: e.PublishedAt,
		CategoryID: e.CategoryID, TagIDs: tagIDs(e.Tags), TargetGroupIDs: groupIDs(e.TargetGroups),
	}
	set(&req.Title, in.Title)
	set(&req.Timezone, in.Timezone)
	set(&req.IsAllDay, in.AllDay)
	set(&req.IsPublished, in.Publish)
	set(&req.Location, in.Location)
	set(&req.Priority, in.Priority)
	set(&req.Status, in.Status)
	set(&req.TagIDs, in.TagIDs)
	set(&req.TargetGroupIDs, in.TargetGroupIDs)
	set(&req.CoverImage, in.CoverImage)
	if in.CategoryID != nil {
		req.CategoryID = in.CategoryID
	}
	if in.Timezone != nil || in.StartDate != nil || in.EndDate != nil {
		loc, err := loadZone(req.Timezone)
		if err != nil {
			return nil, err
		}
		if in.StartDate != nil {
			start, err := parseWhen("start_date", *in.StartDate, loc)
			if err != nil {
				return nil, err
			}
			if start != nil {
				req.StartDate = *start
			}
		}
		if in.EndDate != nil {
			if req.EndDate, err = parseWhen("end_date", *in.EndDate, loc); err != nil {
				return nil, err
			}
		}
	}
	if in.Description != nil {
		if req.Description, err = markdownToRichText(*in.Description); err != nil {
			return nil, err
		}
	}
	if err := checkEvent(req); err != nil {
		return nil, err
	}
	var updated models.Event
	if err := w.call(ctx, http.MethodPut, w.managePrefix(models.PermEventsManage)+"/events/"+strconv.FormatUint(uint64(e.ID), 10), nil, req, &updated); err != nil {
		return nil, err
	}
	return w.eventView(updated, false), nil
}
