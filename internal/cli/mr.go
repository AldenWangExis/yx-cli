package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/AldenWangExis/yx-cli/internal/app"
	"github.com/AldenWangExis/yx-cli/internal/output"
	"github.com/spf13/cobra"
)

type MergeRequestUseCase interface {
	ListMergeRequests(ctx context.Context, repo string) ([]app.MergeRequestListItem, error)
	GetMergeRequest(ctx context.Context, repo, id string) (app.MergeRequestDetail, error)
	CreateMergeRequest(ctx context.Context, input app.CreateMergeRequestInput) (app.MergeRequestMutationResult, error)
	EditMergeRequest(ctx context.Context, input app.EditMergeRequestInput) (app.MergeRequestMutationResult, error)
	MergeMergeRequest(ctx context.Context, input app.MergeMergeRequestInput) (app.MergeRequestMutationResult, error)
	CloseMergeRequest(ctx context.Context, input app.CloseMergeRequestInput) (app.MergeRequestMutationResult, error)
}

func newMergeRequestCommand(opts Options, use string) *cobra.Command {
	cmd := &cobra.Command{
		Use:     use,
		Short:   "Manage Codeup merge requests",
		Long:    "Manage Codeup merge requests for a repository.",
		Example: fmt.Sprintf("  yx %s list\n  yx %s list --repo <repo>\n  yx %s view <mr-id>\n  yx %s create --source feat/a --target master --title \"Add feature\" --dry-run\n  yx %s edit <mr-id> --description-file body.md --dry-run\n  yx %s merge <mr-id> --yes\n  yx %s close <mr-id> --dry-run", use, use, use, use, use, use, use),
	}
	cmd.AddCommand(newMRListCommand(opts))
	cmd.AddCommand(newMRViewCommand(opts))
	cmd.AddCommand(newMRCreateCommand(opts))
	cmd.AddCommand(newMREditCommand(opts))
	cmd.AddCommand(newMRMergeCommand(opts))
	cmd.AddCommand(newMRCloseCommand(opts))
	return cmd
}

func newMRListCommand(opts Options) *cobra.Command {
	var repo string
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List merge requests",
		Example: "  yx mr list\n  yx mr list --repo 6925595\n  yx --json mr list",
		RunE: func(cmd *cobra.Command, args []string) error {
			repoID, err := resolveRepositoryID(cmd, opts, repo)
			if err != nil {
				return err
			}
			useCase, err := opts.mergeRequestUseCase(ContextFromCommand(cmd))
			if err != nil {
				return err
			}
			mrs, err := useCase.ListMergeRequests(cmd.Context(), repoID)
			if err != nil {
				return err
			}
			renderer := output.NewRenderer(cmd.OutOrStdout())
			if ContextFromCommand(cmd).JSON {
				return renderer.WriteJSON(mrs)
			}
			rows := make([][]string, 0, len(mrs))
			for _, mr := range mrs {
				rows = append(rows, []string{mr.ID, mr.Title, mr.State, mr.SourceBranch, mr.TargetBranch})
			}
			return renderer.WriteTable([]string{"ID", "TITLE", "STATE", "SOURCE", "TARGET"}, rows)
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "repository identifier")
	return cmd
}

func newMRViewCommand(opts Options) *cobra.Command {
	var repo string
	cmd := &cobra.Command{
		Use:     "view <mr-id>",
		Short:   "View a merge request",
		Example: "  yx mr view 1\n  yx mr view 1 --repo 6925595\n  yx --json mr view 1",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoID, err := resolveRepositoryID(cmd, opts, repo)
			if err != nil {
				return err
			}
			useCase, err := opts.mergeRequestUseCase(ContextFromCommand(cmd))
			if err != nil {
				return err
			}
			mr, err := useCase.GetMergeRequest(cmd.Context(), repoID, args[0])
			if err != nil {
				return err
			}
			renderer := output.NewRenderer(cmd.OutOrStdout())
			if ContextFromCommand(cmd).JSON {
				return renderer.WriteJSON(mr)
			}
			return renderer.WriteTable(
				[]string{"ID", "TITLE", "STATE", "SOURCE", "TARGET", "URL"},
				[][]string{{mr.ID, mr.Title, mr.State, mr.SourceBranch, mr.TargetBranch, mr.WebURL}},
			)
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "repository identifier")
	return cmd
}

func newMRCreateCommand(opts Options) *cobra.Command {
	var input app.CreateMergeRequestInput
	var descriptionFile string
	cmd := &cobra.Command{
		Use:     "create",
		Short:   "Create a merge request",
		Example: "  yx mr create --source feat/a --target master --title \"Add feature\" --dry-run\n  yx mr create --repo 6925595 --source feat/a --target master --title \"Add feature\" --description-file body.md --reviewer <user-id> --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if descriptionFile != "" {
				if input.Description != "" {
					return errDescriptionFlags
				}
				description, err := readDescriptionFile(descriptionFile)
				if err != nil {
					return err
				}
				input.Description = description
			}
			repoID, err := resolveRepositoryID(cmd, opts, input.Repo)
			if err != nil {
				return err
			}
			input.Repo = repoID
			useCase, err := opts.mergeRequestUseCase(ContextFromCommand(cmd))
			if err != nil {
				return err
			}
			result, err := useCase.CreateMergeRequest(cmd.Context(), input)
			if err != nil {
				return err
			}
			return renderMutationResult(cmd, result)
		},
	}
	cmd.Flags().StringVar(&input.Repo, "repo", "", "repository identifier")
	cmd.Flags().StringVar(&input.SourceBranch, "source", "", "source branch")
	cmd.Flags().StringVar(&input.TargetBranch, "target", "", "target branch")
	cmd.Flags().StringVar(&input.Title, "title", "", "merge request title")
	cmd.Flags().StringVar(&input.Description, "description", "", "merge request description (markdown)")
	cmd.Flags().StringVar(&descriptionFile, "description-file", "", "read merge request description from a file")
	cmd.Flags().StringSliceVar(&input.Reviewers, "reviewer", nil, "reviewer USER_ID; repeat or comma-separate (see yx member search)")
	cmd.Flags().BoolVar(&input.DryRun, "dry-run", false, "show intended operation without writing")
	cmd.Flags().BoolVar(&input.Yes, "yes", false, "skip confirmation")
	return cmd
}

var errDescriptionFlags = fmt.Errorf("use either --description or --description-file, not both")

func readDescriptionFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read description file: %w", err)
	}
	return string(data), nil
}

func newMREditCommand(opts Options) *cobra.Command {
	var input app.EditMergeRequestInput
	var title, description, descriptionFile string
	cmd := &cobra.Command{
		Use:     "edit <mr-id>",
		Short:   "Edit a merge request title or description",
		Example: "  yx mr edit 1 --description-file body.md --dry-run\n  yx pr edit 1 --repo 6925595 --title \"New title\" --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input.ID = args[0]
			flags := cmd.Flags()
			if flags.Changed("title") {
				input.Title = &title
			}
			switch {
			case flags.Changed("description") && descriptionFile != "":
				return errDescriptionFlags
			case flags.Changed("description"):
				input.Description = &description
			case descriptionFile != "":
				text, err := readDescriptionFile(descriptionFile)
				if err != nil {
					return err
				}
				input.Description = &text
			}
			repoID, err := resolveRepositoryID(cmd, opts, input.Repo)
			if err != nil {
				return err
			}
			input.Repo = repoID
			useCase, err := opts.mergeRequestUseCase(ContextFromCommand(cmd))
			if err != nil {
				return err
			}
			result, err := useCase.EditMergeRequest(cmd.Context(), input)
			if err != nil {
				return err
			}
			return renderMutationResult(cmd, result)
		},
	}
	cmd.Flags().StringVar(&input.Repo, "repo", "", "repository identifier")
	cmd.Flags().StringVar(&title, "title", "", "new merge request title")
	cmd.Flags().StringVar(&description, "description", "", "new merge request description (markdown); replaces the old one")
	cmd.Flags().StringVar(&descriptionFile, "description-file", "", "read the new description from a file; replaces the old one")
	cmd.Flags().BoolVar(&input.DryRun, "dry-run", false, "show intended operation without writing")
	cmd.Flags().BoolVar(&input.Yes, "yes", false, "skip confirmation")
	return cmd
}

func newMRMergeCommand(opts Options) *cobra.Command {
	var input app.MergeMergeRequestInput
	cmd := &cobra.Command{
		Use:     "merge <mr-id>",
		Short:   "Merge a merge request",
		Example: "  yx mr merge 1 --dry-run\n  yx mr merge 1 --repo 6925595 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input.ID = args[0]
			repoID, err := resolveRepositoryID(cmd, opts, input.Repo)
			if err != nil {
				return err
			}
			input.Repo = repoID
			useCase, err := opts.mergeRequestUseCase(ContextFromCommand(cmd))
			if err != nil {
				return err
			}
			result, err := useCase.MergeMergeRequest(cmd.Context(), input)
			if err != nil {
				return err
			}
			return renderMutationResult(cmd, result)
		},
	}
	cmd.Flags().StringVar(&input.Repo, "repo", "", "repository identifier")
	cmd.Flags().BoolVar(&input.DryRun, "dry-run", false, "show intended operation without writing")
	cmd.Flags().BoolVar(&input.Yes, "yes", false, "skip confirmation")
	return cmd
}

func newMRCloseCommand(opts Options) *cobra.Command {
	var input app.CloseMergeRequestInput
	cmd := &cobra.Command{
		Use:     "close <mr-id>",
		Short:   "Close a merge request",
		Example: "  yx mr close 1 --dry-run\n  yx pr close 1 --repo 6925595 --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input.ID = args[0]
			repoID, err := resolveRepositoryID(cmd, opts, input.Repo)
			if err != nil {
				return err
			}
			input.Repo = repoID
			useCase, err := opts.mergeRequestUseCase(ContextFromCommand(cmd))
			if err != nil {
				return err
			}
			result, err := useCase.CloseMergeRequest(cmd.Context(), input)
			if err != nil {
				return err
			}
			return renderMutationResult(cmd, result)
		},
	}
	cmd.Flags().StringVar(&input.Repo, "repo", "", "repository identifier")
	cmd.Flags().BoolVar(&input.DryRun, "dry-run", false, "show intended operation without writing")
	cmd.Flags().BoolVar(&input.Yes, "yes", false, "skip confirmation")
	return cmd
}

func renderMutationResult(cmd *cobra.Command, result app.MergeRequestMutationResult) error {
	renderer := output.NewRenderer(cmd.OutOrStdout())
	if ContextFromCommand(cmd).JSON {
		return renderer.WriteJSON(result)
	}
	if result.DryRun {
		fmt.Fprintf(cmd.OutOrStdout(), "dry-run: %s\n", result.Summary)
		return nil
	}
	mr := result.MergeRequest
	return renderer.WriteTable(
		[]string{"ID", "TITLE", "STATE", "URL"},
		[][]string{{mr.ID, mr.Title, mr.State, mr.WebURL}},
	)
}

func (o Options) mergeRequestUseCase(ctx Context) (MergeRequestUseCase, error) {
	if o.MergeRequestUseCase != nil {
		return o.MergeRequestUseCase, nil
	}
	services, err := o.resolveRuntimeServices(ctx)
	if err != nil {
		return nil, err
	}
	return services.mergeRequestUseCase(), nil
}
