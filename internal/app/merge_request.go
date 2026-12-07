package app

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/AldenWangExis/yx-cli/internal/safety"
)

type MergeRequestListItem struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	State        string `json:"state"`
	SourceBranch string `json:"sourceBranch,omitempty"`
	TargetBranch string `json:"targetBranch,omitempty"`
	WebURL       string `json:"webUrl,omitempty"`
}

type MergeRequestDetail struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	State        string `json:"state"`
	SourceBranch string `json:"sourceBranch"`
	TargetBranch string `json:"targetBranch"`
	WebURL       string `json:"webUrl,omitempty"`
	Description  string `json:"description,omitempty"`
}

type CreateMergeRequestInput struct {
	Repo         string
	SourceBranch string
	TargetBranch string
	Title        string
	Description  string
	// Reviewers are Yunxiao USER_ID values.
	Reviewers []string
	DryRun    bool
	Yes       bool
}

// EditMergeRequestInput changes only the fields that are set (nil = keep).
type EditMergeRequestInput struct {
	Repo        string
	ID          string
	Title       *string
	Description *string
	DryRun      bool
	Yes         bool
}

type MergeMergeRequestInput struct {
	Repo   string
	ID     string
	DryRun bool
	Yes    bool
}

type CloseMergeRequestInput struct {
	Repo   string
	ID     string
	DryRun bool
	Yes    bool
}

type MergeRequestMutationResult struct {
	DryRun       bool               `json:"dryRun"`
	Summary      string             `json:"summary,omitempty"`
	MergeRequest MergeRequestDetail `json:"mergeRequest,omitempty"`
}

type MergeRequestService interface {
	ListMergeRequests(ctx context.Context, repo string) ([]MergeRequestListItem, error)
	GetMergeRequest(ctx context.Context, repo, id string) (MergeRequestDetail, error)
	CreateMergeRequest(ctx context.Context, input CreateMergeRequestInput) (MergeRequestDetail, error)
	EditMergeRequest(ctx context.Context, input EditMergeRequestInput) (MergeRequestDetail, error)
	MergeMergeRequest(ctx context.Context, repo, id string) (MergeRequestDetail, error)
	CloseMergeRequest(ctx context.Context, repo, id string) (MergeRequestDetail, error)
}

type MergeRequestUseCase struct {
	service MergeRequestService
	safety  safety.Environment
}

func NewMergeRequestUseCase(service MergeRequestService, safetyEnv safety.Environment) *MergeRequestUseCase {
	return &MergeRequestUseCase{service: service, safety: safetyEnv}
}

func (u *MergeRequestUseCase) ListMergeRequests(ctx context.Context, repo string) ([]MergeRequestListItem, error) {
	return u.service.ListMergeRequests(ctx, repo)
}

func (u *MergeRequestUseCase) GetMergeRequest(ctx context.Context, repo, id string) (MergeRequestDetail, error) {
	return u.service.GetMergeRequest(ctx, repo, id)
}

func (u *MergeRequestUseCase) CreateMergeRequest(ctx context.Context, input CreateMergeRequestInput) (MergeRequestMutationResult, error) {
	if input.Repo == "" || input.SourceBranch == "" || input.TargetBranch == "" || input.Title == "" {
		return MergeRequestMutationResult{}, fmt.Errorf("repo, source branch, target branch, and title are required")
	}
	summary := fmt.Sprintf("create merge request %q from %s to %s in %s", input.Title, input.SourceBranch, input.TargetBranch, input.Repo)
	if len(input.Reviewers) > 0 {
		summary += fmt.Sprintf(" with reviewers %s", strings.Join(input.Reviewers, ","))
	}
	if input.Description != "" {
		summary += fmt.Sprintf(" (description %d chars)", utf8.RuneCountInString(input.Description))
	}
	decision, err := safety.Decide(safety.Request{Summary: summary, DryRun: input.DryRun, Yes: input.Yes}, u.safety)
	if err != nil {
		return MergeRequestMutationResult{}, err
	}
	if decision.DryRun {
		return MergeRequestMutationResult{DryRun: true, Summary: summary}, nil
	}
	detail, err := u.service.CreateMergeRequest(ctx, input)
	if err != nil {
		return MergeRequestMutationResult{}, err
	}
	return MergeRequestMutationResult{MergeRequest: detail}, nil
}

func (u *MergeRequestUseCase) EditMergeRequest(ctx context.Context, input EditMergeRequestInput) (MergeRequestMutationResult, error) {
	if input.Repo == "" || input.ID == "" {
		return MergeRequestMutationResult{}, fmt.Errorf("repo and merge request id are required")
	}
	var changes []string
	if input.Title != nil {
		if *input.Title == "" {
			return MergeRequestMutationResult{}, fmt.Errorf("title cannot be empty")
		}
		changes = append(changes, fmt.Sprintf("title %q", *input.Title))
	}
	if input.Description != nil {
		changes = append(changes, fmt.Sprintf("description (%d chars)", utf8.RuneCountInString(*input.Description)))
	}
	if len(changes) == 0 {
		return MergeRequestMutationResult{}, fmt.Errorf("nothing to edit: pass --title, --description, or --description-file")
	}
	summary := fmt.Sprintf("edit merge request %s in %s: %s", input.ID, input.Repo, strings.Join(changes, ", "))
	decision, err := safety.Decide(safety.Request{Summary: summary, DryRun: input.DryRun, Yes: input.Yes}, u.safety)
	if err != nil {
		return MergeRequestMutationResult{}, err
	}
	if decision.DryRun {
		return MergeRequestMutationResult{DryRun: true, Summary: summary}, nil
	}
	detail, err := u.service.EditMergeRequest(ctx, input)
	if err != nil {
		return MergeRequestMutationResult{}, err
	}
	return MergeRequestMutationResult{MergeRequest: detail}, nil
}

func (u *MergeRequestUseCase) MergeMergeRequest(ctx context.Context, input MergeMergeRequestInput) (MergeRequestMutationResult, error) {
	if input.Repo == "" || input.ID == "" {
		return MergeRequestMutationResult{}, fmt.Errorf("repo and merge request id are required")
	}
	summary := fmt.Sprintf("merge merge request %s in %s", input.ID, input.Repo)
	decision, err := safety.Decide(safety.Request{Summary: summary, DryRun: input.DryRun, Yes: input.Yes}, u.safety)
	if err != nil {
		return MergeRequestMutationResult{}, err
	}
	if decision.DryRun {
		return MergeRequestMutationResult{DryRun: true, Summary: summary}, nil
	}
	detail, err := u.service.MergeMergeRequest(ctx, input.Repo, input.ID)
	if err != nil {
		return MergeRequestMutationResult{}, err
	}
	return MergeRequestMutationResult{MergeRequest: detail}, nil
}

func (u *MergeRequestUseCase) CloseMergeRequest(ctx context.Context, input CloseMergeRequestInput) (MergeRequestMutationResult, error) {
	if input.Repo == "" || input.ID == "" {
		return MergeRequestMutationResult{}, fmt.Errorf("repo and merge request id are required")
	}
	summary := fmt.Sprintf("close merge request %s in %s", input.ID, input.Repo)
	decision, err := safety.Decide(safety.Request{Summary: summary, DryRun: input.DryRun, Yes: input.Yes}, u.safety)
	if err != nil {
		return MergeRequestMutationResult{}, err
	}
	if decision.DryRun {
		return MergeRequestMutationResult{DryRun: true, Summary: summary}, nil
	}
	detail, err := u.service.CloseMergeRequest(ctx, input.Repo, input.ID)
	if err != nil {
		return MergeRequestMutationResult{}, err
	}
	return MergeRequestMutationResult{MergeRequest: detail}, nil
}
