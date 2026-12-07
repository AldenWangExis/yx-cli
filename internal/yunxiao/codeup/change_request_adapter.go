package codeup

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/AldenWangExis/yx-cli/internal/app"
	"github.com/AldenWangExis/yx-cli/internal/yunxiao"
)

type ChangeRequestAdapter struct {
	client *yunxiao.Client
}

func NewChangeRequestAdapter(config yunxiao.ClientConfig) *ChangeRequestAdapter {
	return &ChangeRequestAdapter{client: yunxiao.NewClient(config)}
}

func (a *ChangeRequestAdapter) ListMergeRequests(ctx context.Context, repo string) ([]app.MergeRequestListItem, error) {
	projectID, err := a.projectID(ctx, repo)
	if err != nil {
		return nil, err
	}
	// The organization-level list only filters by projectIds; any other key is
	// ignored and returns change requests from every repository.
	query := url.Values{}
	query.Set("projectIds", strconv.FormatInt(projectID, 10))
	paths := newCodeupPaths(a.client)
	data, err := a.client.DoJSON(ctx, http.MethodGet, paths.organizationChangeRequestsPath(), query, nil)
	if err != nil {
		return nil, err
	}
	return decodeChangeRequests(data)
}

// projectID returns the numeric repository ID Codeup needs in query and body
// fields. Path-style identifiers are resolved through the repository API.
func (a *ChangeRequestAdapter) projectID(ctx context.Context, repo string) (int64, error) {
	if id, err := strconv.ParseInt(repo, 10, 64); err == nil {
		return id, nil
	}
	paths := newCodeupPaths(a.client)
	data, err := a.client.DoJSON(ctx, http.MethodGet, paths.repositoryPath(repo), nil, nil)
	if err != nil {
		return 0, fmt.Errorf("resolve repository %s: %w", repo, err)
	}
	detail, err := decodeRepository(data)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(detail.ID, 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("resolve repository %s: missing numeric id", repo)
	}
	return id, nil
}

func (a *ChangeRequestAdapter) GetMergeRequest(ctx context.Context, repo, id string) (app.MergeRequestDetail, error) {
	paths := newCodeupPaths(a.client)
	data, err := a.client.DoJSON(ctx, http.MethodGet, paths.changeRequestPath(repo, id), nil, nil)
	if err != nil {
		return app.MergeRequestDetail{}, err
	}
	return decodeChangeRequest(data)
}

func (a *ChangeRequestAdapter) CreateMergeRequest(ctx context.Context, input app.CreateMergeRequestInput) (app.MergeRequestDetail, error) {
	projectID, err := a.projectID(ctx, input.Repo)
	if err != nil {
		return app.MergeRequestDetail{}, err
	}
	body, err := json.Marshal(changeRequestCreateRequest{
		Title:           input.Title,
		Description:     input.Description,
		SourceBranch:    input.SourceBranch,
		SourceProjectID: projectID,
		TargetBranch:    input.TargetBranch,
		TargetProjectID: projectID,
		ReviewerUserIDs: input.Reviewers,
		CreateFrom:      "WEB",
	})
	if err != nil {
		return app.MergeRequestDetail{}, fmt.Errorf("encode change request: %w", err)
	}
	paths := newCodeupPaths(a.client)
	data, err := a.client.DoJSON(ctx, http.MethodPost, paths.changeRequestsPath(input.Repo), nil, body)
	if err != nil {
		return app.MergeRequestDetail{}, err
	}
	return decodeChangeRequest(data)
}

// EditMergeRequest updates title/description with PUT, then reads the MR back:
// the PUT response does not carry the change request fields.
func (a *ChangeRequestAdapter) EditMergeRequest(ctx context.Context, input app.EditMergeRequestInput) (app.MergeRequestDetail, error) {
	body, err := json.Marshal(changeRequestUpdateRequest{Title: input.Title, Description: input.Description})
	if err != nil {
		return app.MergeRequestDetail{}, fmt.Errorf("encode change request update: %w", err)
	}
	paths := newCodeupPaths(a.client)
	if _, err := a.client.DoJSON(ctx, http.MethodPut, paths.changeRequestPath(input.Repo, input.ID), nil, body); err != nil {
		return app.MergeRequestDetail{}, err
	}
	return a.GetMergeRequest(ctx, input.Repo, input.ID)
}

func (a *ChangeRequestAdapter) MergeMergeRequest(ctx context.Context, repo, id string) (app.MergeRequestDetail, error) {
	paths := newCodeupPaths(a.client)
	data, err := a.client.DoJSON(ctx, http.MethodPost, paths.changeRequestMergePath(repo, id), nil, []byte(`{}`))
	if err != nil {
		return app.MergeRequestDetail{}, err
	}
	return decodeChangeRequest(data)
}

func (a *ChangeRequestAdapter) CloseMergeRequest(ctx context.Context, repo, id string) (app.MergeRequestDetail, error) {
	paths := newCodeupPaths(a.client)
	data, err := a.client.DoJSON(ctx, http.MethodPost, paths.changeRequestClosePath(repo, id), nil, []byte(`{}`))
	if err != nil {
		return app.MergeRequestDetail{}, err
	}
	if len(data) == 0 {
		return app.MergeRequestDetail{ID: id, State: "closed"}, nil
	}
	return decodeChangeRequest(data)
}
