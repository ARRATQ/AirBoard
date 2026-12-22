package mcpserver

import (
	"context"
	"fmt"
	"net/http"

	"airboard/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type pollListInput struct {
	listInput
	Status string `json:"status,omitempty" jsonschema:"active or closed; omit for both"`
}

type idInput struct {
	ID uint `json:"id" jsonschema:"id returned by the list or create tool"`
}

type createPollInput struct {
	Question       string   `json:"question"`
	Options        []string `json:"options" jsonschema:"2 to 10 answers, 200 characters at most each"`
	Open           bool     `json:"open" jsonschema:"true: open the poll now, its audience is notified. false: keep it closed until someone opens it in AirBoard."`
	Description    string   `json:"description,omitempty" jsonschema:"plain text"`
	MultipleChoice bool     `json:"multiple_choice,omitempty"`
	Anonymous      bool     `json:"anonymous,omitempty" jsonschema:"hide who voted for what"`
	ShowResults    string   `json:"show_results,omitempty" jsonschema:"always, after (once the person has voted, default) or closed (once the poll is closed)"`
	EndDate        string   `json:"end_date,omitempty" jsonschema:"when voting ends, with UTC offset or in timezone"`
	Timezone       string   `json:"timezone,omitempty" jsonschema:"IANA time zone of end_date if it has no UTC offset"`
	TargetGroupIDs []uint   `json:"target_group_ids,omitempty" jsonschema:"groups allowed to vote; omit for everyone, if the person may publish site-wide"`
}

func (w *caller) addPollTools(server *mcp.Server) {
	add(w, server, readTool("list_polls", "List polls", "List polls the person manages, newest first."), w.listPolls)
	add(w, server, readTool("get_poll_results", "Read poll results", "Read a poll's vote counts. Voters are never named."), w.pollResults)
	add(w, server, createTool("create_poll", "Create a poll", "Create a poll, opened immediately or kept closed."), w.createPoll)
	add(w, server, updateTool("close_poll", "Close a poll", "Stop voting on a poll. Votes are kept."), w.closePoll)
}

func (w *caller) pollView(p models.Poll) map[string]any {
	options := make([]string, len(p.Options))
	for i, o := range p.Options {
		options[i] = o.Text
	}
	return map[string]any{
		"id": p.ID, "question": p.Title, "description": p.Description, "options": options,
		"multiple_choice": p.PollType == "multiple", "anonymous": p.IsAnonymous, "open": p.IsActive,
		"show_results": p.ShowResults, "end_date": p.EndDate, "author": authorName(p.Author),
		"audience": audience(p.TargetGroups), "url": fmt.Sprintf("%s/polls/%d", w.srv.baseURL, p.ID),
	}
}

func (w *caller) listPolls(ctx context.Context, in pollListInput) (any, error) {
	if err := oneOf("status", in.Status, "active", "closed"); err != nil {
		return nil, err
	}
	q := in.query()
	if in.Status != "" {
		q.Set("status", in.Status)
	}
	var res models.PollListResponse
	if err := w.call(ctx, http.MethodGet, "/group-admin/polls", q, nil, &res); err != nil {
		return nil, err
	}
	items := make([]map[string]any, len(res.Polls))
	for i, p := range res.Polls {
		items[i] = w.pollView(p)
	}
	return map[string]any{"polls": items, "total": res.Total, "page": res.Page, "total_pages": res.TotalPages}, nil
}

func (w *caller) pollResults(ctx context.Context, in idInput) (any, error) {
	var res models.PollResultsResponse
	if err := w.call(ctx, http.MethodGet, fmt.Sprintf("/polls/%d/results", in.ID), nil, nil, &res); err != nil {
		return nil, err
	}
	type option struct {
		Text       string  `json:"text"`
		Votes      int64   `json:"votes"`
		Percentage float64 `json:"percentage"`
	}
	options := make([]option, len(res.Options))
	for i, o := range res.Options {
		options[i] = option{o.PollOption.Text, o.VoteCount, o.Percentage}
	}
	return map[string]any{"question": res.Poll.Title, "open": res.Poll.IsActive, "voters": res.UniqueVoters, "options": options}, nil
}

func (w *caller) createPoll(ctx context.Context, in createPollInput) (any, error) {
	req := models.PollRequest{
		Title: in.Question, Description: in.Description, PollType: "single", IsAnonymous: in.Anonymous,
		IsActive: in.Open, ShowResults: in.ShowResults, TargetGroupIDs: in.TargetGroupIDs,
	}
	if in.MultipleChoice {
		req.PollType = "multiple"
	}
	if req.ShowResults == "" {
		req.ShowResults = "after"
	}
	if err := firstError(oneOf("show_results", req.ShowResults, "always", "after", "closed"), maxLength("question", in.Question, 255)); err != nil {
		return nil, err
	}
	end, err := parseOptionalZone("end_date", in.EndDate, in.Timezone)
	if err != nil {
		return nil, err
	}
	req.EndDate = end
	for i, text := range in.Options {
		if err := maxLength("options", text, 200); err != nil {
			return nil, err
		}
		req.Options = append(req.Options, models.PollOptionRequest{Text: text, Order: i})
	}
	var created models.Poll
	if err := w.call(ctx, http.MethodPost, w.managePrefix(models.PermPollsManage)+"/polls", nil, req, &created); err != nil {
		return nil, err
	}
	return w.pollView(created), nil
}

func (w *caller) closePoll(ctx context.Context, in idInput) (any, error) {
	if err := w.call(ctx, http.MethodPost, fmt.Sprintf("/group-admin/polls/%d/close", in.ID), nil, nil, nil); err != nil {
		return nil, err
	}
	return map[string]any{"id": in.ID, "open": false}, nil
}
