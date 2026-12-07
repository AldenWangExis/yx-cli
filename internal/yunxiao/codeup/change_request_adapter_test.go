package codeup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AldenWangExis/yx-cli/internal/app"
	"github.com/AldenWangExis/yx-cli/internal/yunxiao"
)

func TestChangeRequestAdapterListGetCreateMerge(t *testing.T) {
	var createBody string
	var mergeCalls int
	var closeCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-yunxiao-token") != "token-1" {
			t.Fatalf("missing token header")
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		// Shapes below mirror real Codeup responses: list/detail carry localId (no id), detailUrl is the MR page, webUrl is the repo page.
		case r.Method == http.MethodGet && r.URL.Path == "/oapi/v1/codeup/organizations/org-1/changeRequests" && r.URL.Query().Get("projectIds") == "101":
			_, _ = w.Write([]byte(`[{"localId":11,"projectId":101,"title":"Add feature","state":"UNDER_REVIEW","sourceBranch":"feat","targetBranch":"main","detailUrl":"https://example.com/repo/change/11","webUrl":"https://example.com/repo"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/oapi/v1/codeup/organizations/org-1/repositories/101/changeRequests/11":
			// Detail responses name the field status; list responses name it state.
			_, _ = w.Write([]byte(`{"localId":11,"projectId":101,"title":"Add feature","status":"UNDER_REVIEW","sourceBranch":"feat","targetBranch":"main","detailUrl":"https://example.com/repo/change/11","description":"why"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/oapi/v1/codeup/organizations/org-1/repositories/101/changeRequests":
			body := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(body)
			createBody = string(body)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"localId":12,"projectId":101,"title":"Add feature","state":"UNDER_REVIEW","sourceBranch":"feat","targetBranch":"main","detailUrl":"https://example.com/repo/change/12"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/oapi/v1/codeup/organizations/org-1/repositories/101/changeRequests/11/merge":
			mergeCalls++
			_, _ = w.Write([]byte(`{"localId":11,"title":"Add feature","state":"MERGED","sourceBranch":"feat","targetBranch":"main"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/oapi/v1/codeup/organizations/org-1/repositories/101/changeRequests/11/close":
			closeCalls++
			_, _ = w.Write([]byte(`{"localId":11,"title":"Add feature","state":"CLOSED","sourceBranch":"feat","targetBranch":"main"}`))
		default:
			t.Fatalf("unexpected request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
	}))
	defer server.Close()

	adapter := NewChangeRequestAdapter(yunxiao.ClientConfig{
		BaseURL:        server.URL,
		Token:          "token-1",
		OrganizationID: "org-1",
		Region:         "center",
	})

	listed, err := adapter.ListMergeRequests(context.Background(), "101")
	if err != nil {
		t.Fatalf("expected list to succeed, got: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != "11" || listed[0].WebURL != "https://example.com/repo/change/11" {
		t.Fatalf("unexpected listed MRs: %+v", listed)
	}

	detail, err := adapter.GetMergeRequest(context.Background(), "101", "11")
	if err != nil {
		t.Fatalf("expected get to succeed, got: %v", err)
	}
	if detail.ID != "11" || detail.State != "UNDER_REVIEW" || detail.Description != "why" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if detail.WebURL != "https://example.com/repo/change/11" {
		t.Fatalf("unexpected web URL: %q", detail.WebURL)
	}

	created, err := adapter.CreateMergeRequest(context.Background(), app.CreateMergeRequestInput{
		Repo:         "101",
		SourceBranch: "feat",
		TargetBranch: "main",
		Title:        "Add feature",
		Description:  "why",
		Reviewers:    []string{"user-a", "user-b"},
	})
	if err != nil {
		t.Fatalf("expected create to succeed, got: %v", err)
	}
	if created.ID != "12" || created.WebURL != "https://example.com/repo/change/12" {
		t.Fatalf("unexpected created MR: %+v", created)
	}
	for _, want := range []string{
		`"sourceBranch":"feat"`, `"targetBranch":"main"`,
		`"sourceProjectId":101`, `"targetProjectId":101`,
		`"description":"why"`, `"reviewerUserIds":["user-a","user-b"]`,
		`"createFrom":"WEB"`,
	} {
		if !strings.Contains(createBody, want) {
			t.Fatalf("create body missing %s: %s", want, createBody)
		}
	}

	merged, err := adapter.MergeMergeRequest(context.Background(), "101", "11")
	if err != nil {
		t.Fatalf("expected merge to succeed, got: %v", err)
	}
	if merged.State != "MERGED" || merged.ID != "11" {
		t.Fatalf("unexpected merged MR: %+v", merged)
	}
	if mergeCalls != 1 {
		t.Fatalf("expected one merge POST, got %d", mergeCalls)
	}

	closed, err := adapter.CloseMergeRequest(context.Background(), "101", "11")
	if err != nil {
		t.Fatalf("expected close to succeed, got: %v", err)
	}
	if closed.State != "CLOSED" {
		t.Fatalf("expected closed state, got %q", closed.State)
	}
	if closeCalls != 1 {
		t.Fatalf("expected one close POST, got %d", closeCalls)
	}
}

func TestChangeRequestAdapterCreateResolvesRepositoryPathToProjectID(t *testing.T) {
	var createBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.EscapedPath() == "/oapi/v1/codeup/organizations/org-1/repositories/org-1%2Fdemo":
			_, _ = w.Write([]byte(`{"id":101,"name":"demo","pathWithNamespace":"org-1/demo"}`))
		case r.Method == http.MethodPost && r.URL.EscapedPath() == "/oapi/v1/codeup/organizations/org-1/repositories/org-1%2Fdemo/changeRequests":
			body := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(body)
			createBody = string(body)
			_, _ = w.Write([]byte(`{"localId":12,"title":"Add feature","state":"UNDER_REVIEW"}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.EscapedPath())
		}
	}))
	defer server.Close()

	adapter := NewChangeRequestAdapter(yunxiao.ClientConfig{BaseURL: server.URL, Token: "t", OrganizationID: "org-1", Region: "center"})
	_, err := adapter.CreateMergeRequest(context.Background(), app.CreateMergeRequestInput{
		Repo: "org-1/demo", SourceBranch: "feat", TargetBranch: "main", Title: "Add feature",
	})
	if err != nil {
		t.Fatalf("expected create to succeed, got: %v", err)
	}
	if !strings.Contains(createBody, `"sourceProjectId":101`) || !strings.Contains(createBody, `"targetProjectId":101`) {
		t.Fatalf("expected resolved project IDs, got: %s", createBody)
	}
	if strings.Contains(createBody, `"description"`) || strings.Contains(createBody, `"reviewerUserIds"`) {
		t.Fatalf("optional fields should be omitted when empty: %s", createBody)
	}
}

func TestChangeRequestAdapterEditSendsOnlyGivenFieldsThenReadsBack(t *testing.T) {
	var putBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/oapi/v1/codeup/organizations/org-1/repositories/101/changeRequests/11":
			body := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(body)
			putBody = string(body)
			_, _ = w.Write([]byte(`{"result":true}`))
		case r.Method == http.MethodGet && r.URL.Path == "/oapi/v1/codeup/organizations/org-1/repositories/101/changeRequests/11":
			_, _ = w.Write([]byte(`{"localId":11,"title":"Add feature","status":"UNDER_REVIEW","description":"new body","detailUrl":"https://example.com/repo/change/11"}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	adapter := NewChangeRequestAdapter(yunxiao.ClientConfig{BaseURL: server.URL, Token: "t", OrganizationID: "org-1", Region: "center"})
	description := "new body"
	detail, err := adapter.EditMergeRequest(context.Background(), app.EditMergeRequestInput{Repo: "101", ID: "11", Description: &description})
	if err != nil {
		t.Fatalf("expected edit to succeed, got: %v", err)
	}
	if putBody != `{"description":"new body"}` {
		t.Fatalf("expected only description in PUT body, got: %s", putBody)
	}
	if detail.ID != "11" || detail.Description != "new body" || detail.WebURL != "https://example.com/repo/change/11" {
		t.Fatalf("unexpected detail after edit: %+v", detail)
	}
}

func TestChangeRequestAdapterDoesNotRetryNonIdempotentPost(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "temporary failure", http.StatusInternalServerError)
	}))
	defer server.Close()

	adapter := NewChangeRequestAdapter(yunxiao.ClientConfig{
		BaseURL:        server.URL,
		Token:          "token-1",
		OrganizationID: "org-1",
		Region:         "center",
	})

	_, err := adapter.CreateMergeRequest(context.Background(), app.CreateMergeRequestInput{
		Repo:         "101",
		SourceBranch: "feat",
		TargetBranch: "main",
		Title:        "Add feature",
	})
	if err == nil {
		t.Fatal("expected create to fail")
	}
	if calls != 1 {
		t.Fatalf("expected no retry for non-idempotent POST, got %d calls", calls)
	}
}

func TestChangeRequestAdapterErrorsDoNotLeakToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-request-id", "req-1")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"bad secret-token"}`))
	}))
	defer server.Close()

	adapter := NewChangeRequestAdapter(yunxiao.ClientConfig{
		BaseURL:        server.URL,
		Token:          "secret-token",
		OrganizationID: "org-1",
		Region:         "center",
	})

	_, err := adapter.ListMergeRequests(context.Background(), "101")
	if err == nil {
		t.Fatal("expected API error")
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error leaked token: %v", err)
	}
}
