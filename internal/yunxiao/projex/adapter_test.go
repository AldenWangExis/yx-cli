package projex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AldenWangExis/yx-cli/internal/app"
	"github.com/AldenWangExis/yx-cli/internal/yunxiao"
)

func TestAdapterProjectsAndWorkitems(t *testing.T) {
	var projectCreateBody string
	var createBody string
	var updateBody string
	var deleteCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-yunxiao-token") != "token-1" {
			t.Fatalf("missing token header")
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/oapi/v1/projex/organizations/org-1/projects:search":
			_, _ = w.Write([]byte(`[{"id":"p1","name":"Project One"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/oapi/v1/projex/organizations/org-1/projectTemplates":
			_, _ = w.Write([]byte(`[{"id":"tpl-1","name":"Classic"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/oapi/v1/projex/organizations/org-1/projects":
			body := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(body)
			projectCreateBody = string(body)
			_, _ = w.Write([]byte(`{"id":"p2","name":"Project Two","customCode":"ABCD"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/oapi/v1/projex/organizations/org-1/workitems:search":
			body := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(body)
			if !strings.Contains(string(body), `"category":"Task"`) {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[{"id":"w1","subject":"Task One","status":{"name":"todo"},"workitemType":{"name":"task"},"space":{"id":"p1"}}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/oapi/v1/projex/organizations/org-1/projects/p1/workitemTypes":
			if r.URL.Query().Get("category") != "Task" {
				t.Fatalf("unexpected workitem types query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[{"id":"task-type","name":"任务","nameEn":"Task","categoryId":"Task","defaultType":true}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/oapi/v1/projex/organizations/org-1/workitems/w1":
			_, _ = w.Write([]byte(`{"id":"w1","subject":"Task One","status":{"name":"todo"},"workitemType":{"name":"task"},"space":{"id":"p1"},"assignedTo":{"id":"u1"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/oapi/v1/projex/organizations/org-1/workitems/w1/workflow":
			_, _ = w.Write([]byte(`{"defaultStatusId":"100005","statuses":[{"id":"100005","name":"待处理","nameEn":"To Do","displayName":"待处理"},{"id":"156603","name":"设计中","nameEn":"Designing","displayName":"设计中"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/oapi/v1/projex/organizations/org-1/workitems":
			body := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(body)
			createBody = string(body)
			_, _ = w.Write([]byte(`{"id":"w2","subject":"Task Two","status":{"name":"todo"},"workitemType":{"name":"task"},"space":{"id":"p1"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/oapi/v1/projex/organizations/org-1/workitems/w1":
			body := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(body)
			updateBody = string(body)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/oapi/v1/projex/organizations/org-1/workitems/w1":
			deleteCalls++
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	adapter := NewAdapter(yunxiao.ClientConfig{
		BaseURL:        server.URL,
		Token:          "token-1",
		OrganizationID: "org-1",
		Region:         "center",
	})

	projects, err := adapter.ListProjects(context.Background())
	if err != nil {
		t.Fatalf("expected project list, got: %v", err)
	}
	if len(projects) != 1 || projects[0].ID != "p1" {
		t.Fatalf("unexpected projects: %+v", projects)
	}

	templates, err := adapter.ListProjectTemplates(context.Background())
	if err != nil {
		t.Fatalf("expected project templates, got: %v", err)
	}
	if len(templates) != 1 || templates[0].ID != "tpl-1" {
		t.Fatalf("unexpected templates: %+v", templates)
	}

	project, err := adapter.CreateProject(context.Background(), app.CreateProjectInput{
		Name:        "Project Two",
		CustomCode:  "ABCD",
		Scope:       "public",
		TemplateID:  "tpl-1",
		Description: "test",
	})
	if err != nil {
		t.Fatalf("expected project create, got: %v", err)
	}
	if project.ID != "p2" {
		t.Fatalf("unexpected created project: %+v", project)
	}
	if !strings.Contains(projectCreateBody, `"customCode":"ABCD"`) || !strings.Contains(projectCreateBody, `"templateId":"tpl-1"`) {
		t.Fatalf("unexpected project create body: %s", projectCreateBody)
	}

	items, err := adapter.ListWorkitems(context.Background(), "p1")
	if err != nil {
		t.Fatalf("expected workitem list, got: %v", err)
	}
	if len(items) != 1 || items[0].Title != "Task One" || items[0].ProjectID != "p1" {
		t.Fatalf("unexpected workitems: %+v", items)
	}

	itemTypes, err := adapter.ListWorkitemTypes(context.Background(), "p1", "Task")
	if err != nil {
		t.Fatalf("expected workitem types, got: %v", err)
	}
	if len(itemTypes) != 1 || itemTypes[0].ID != "task-type" || itemTypes[0].NameEn != "Task" {
		t.Fatalf("unexpected workitem types: %+v", itemTypes)
	}

	detail, err := adapter.GetWorkitem(context.Background(), "w1")
	if err != nil {
		t.Fatalf("expected workitem detail, got: %v", err)
	}
	if detail.Assignee != "u1" {
		t.Fatalf("expected assignee u1, got %q", detail.Assignee)
	}

	statuses, err := adapter.ListWorkitemStatuses(context.Background(), "w1")
	if err != nil {
		t.Fatalf("expected workitem statuses, got: %v", err)
	}
	if len(statuses) != 2 || statuses[0].ID != "100005" || !statuses[0].Default || statuses[1].DisplayName != "设计中" {
		t.Fatalf("unexpected statuses: %+v", statuses)
	}

	created, err := adapter.CreateWorkitem(context.Background(), app.CreateWorkitemInput{
		ProjectID:         "p1",
		Type:              "task",
		Title:             "Task Two",
		Description:       "Task details",
		DescriptionFormat: "markdown",
		Assignee:          "u1",
	})
	if err != nil {
		t.Fatalf("expected create, got: %v", err)
	}
	if created.ID != "w2" {
		t.Fatalf("unexpected created item: %+v", created)
	}
	if !strings.Contains(createBody, `"spaceId":"p1"`) ||
		!strings.Contains(createBody, `"subject":"Task Two"`) ||
		!strings.Contains(createBody, `"description":"Task details"`) ||
		!strings.Contains(createBody, `"formatType":"MARKDOWN"`) ||
		!strings.Contains(createBody, `"assignedTo":"u1"`) {
		t.Fatalf("unexpected create body: %s", createBody)
	}

	updated, err := adapter.UpdateWorkitem(context.Background(), app.UpdateWorkitemInput{
		ID:                "w1",
		Status:            "done",
		Assignee:          "u2",
		Title:             "P1 Task One",
		Description:       "Updated",
		DescriptionFormat: "markdown",
	})
	if err != nil {
		t.Fatalf("expected update, got: %v", err)
	}
	if updated.ID != "w1" || updated.Status != "done" || updated.Assignee != "u2" {
		t.Fatalf("unexpected updated item: %+v", updated)
	}
	if !strings.Contains(updateBody, `"status":"done"`) ||
		!strings.Contains(updateBody, `"assignedTo":"u2"`) ||
		!strings.Contains(updateBody, `"subject":"P1 Task One"`) ||
		!strings.Contains(updateBody, `"description":"Updated"`) ||
		!strings.Contains(updateBody, `"formatType":"MARKDOWN"`) {
		t.Fatalf("unexpected update body: %s", updateBody)
	}

	deleted, err := adapter.DeleteWorkitem(context.Background(), "w1")
	if err != nil {
		t.Fatalf("expected delete, got: %v", err)
	}
	if deleted.ID != "w1" || deleteCalls != 1 {
		t.Fatalf("unexpected deleted item=%+v calls=%d", deleted, deleteCalls)
	}
}

func TestAdapterDoesNotRetryNonIdempotentWorkitemWrite(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "temporary failure", http.StatusInternalServerError)
	}))
	defer server.Close()

	adapter := NewAdapter(yunxiao.ClientConfig{
		BaseURL:        server.URL,
		Token:          "token-1",
		OrganizationID: "org-1",
		Region:         "center",
	})

	_, err := adapter.CreateWorkitem(context.Background(), app.CreateWorkitemInput{ProjectID: "p1", Type: "task", Title: "Task Two"})
	if err == nil {
		t.Fatal("expected create to fail")
	}
	if calls != 1 {
		t.Fatalf("expected no retry for non-idempotent write, got %d calls", calls)
	}
}

func TestAdapterErrorsDoNotLeakToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-request-id", "req-1")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"bad secret-token"}`))
	}))
	defer server.Close()

	adapter := NewAdapter(yunxiao.ClientConfig{
		BaseURL:        server.URL,
		Token:          "secret-token",
		OrganizationID: "org-1",
		Region:         "center",
	})

	_, err := adapter.ListProjects(context.Background())
	if err == nil {
		t.Fatal("expected API error")
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error leaked token: %v", err)
	}
}
