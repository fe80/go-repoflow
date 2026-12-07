package cli

import (
	"errors"
	"fmt"
	"slices"

	"github.com/spf13/cobra"

	"github.com/fe80/go-repoflow/internal/factory"
	"github.com/fe80/go-repoflow/pkg/repoflow"
)

var (
	visibilities     = []string{"public", "private"}
	permissionLevels = []string{"canView", "canDeploy", "canManage"}

	errNothingToUpdate = errors.New("nothing to update: set at least one flag")
)

// updateCmd builds the "repository update" command and its remote/virtual sub-commands.
// Only the flags explicitly set are sent, other settings are left unchanged.
func (m *RepositoryManager) updateCmd() *cobra.Command {
	updateCmd := &cobra.Command{
		Use:   "update",
		Short: "Update a repository settings",
	}
	updateCmd.AddCommand(m.updateRemoteCmd(), m.updateVirtualCmd())
	return updateCmd
}

func (m *RepositoryManager) updateRemoteCmd() *cobra.Command {
	var (
		newName, url, username, password string
		cache                            bool
		fileTTR, metadataTTR             int
	)

	cmd := &cobra.Command{
		Use:          "remote [name]",
		Short:        "Update a remote repository (ID or name)",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			var opts repoflow.RepositoryRemoteUpdateOptions
			changed := false

			if f.Changed("name") {
				opts.Name, changed = &newName, true
			}
			if f.Changed("remote-url") {
				opts.RemoteRepositoryUrl, changed = &url, true
			}
			if f.Changed("remote-username") {
				opts.RemoteRepositoryUsername, changed = &username, true
			}
			if f.Changed("remote-password") {
				opts.RemoteRepositoryPassword, changed = &password, true
			}
			if f.Changed("cache") {
				opts.IsRemoteCacheEnabled, changed = &cache, true
			}
			if f.Changed("file-cache-ttr") {
				if fileTTR < 0 {
					return fmt.Errorf("--file-cache-ttr must be >= 0, got %d", fileTTR)
				}
				opts.FileCacheTimeTillRevalidation, changed = &fileTTR, true
			}
			if f.Changed("metadata-cache-ttr") {
				if metadataTTR < 0 {
					return fmt.Errorf("--metadata-cache-ttr must be >= 0, got %d", metadataTTR)
				}
				opts.MetadataCacheTimeTillRevalidation, changed = &metadataTTR, true
			}
			if !changed {
				return errNothingToUpdate
			}

			data, err := m.GetAPIClient().UpdateRemoteRepository(m.workspace, args[0], opts)
			if err != nil {
				return err
			}
			return m.printUpdated(args[0], data)
		},
	}

	cmd.Flags().StringVar(&newName, "name", "", "New name of the repository.")
	cmd.Flags().StringVarP(&url, "remote-url", "r", "", "URL of the remote repository.")
	cmd.Flags().StringVarP(&username, "remote-username", "u", "", "Username of the remote repository.")
	cmd.Flags().StringVarP(&password, "remote-password", "p", "", "Password for the remote repository.")
	cmd.Flags().BoolVarP(&cache, "cache", "c", false, "Whether caching is enabled (--cache=false to disable).")
	cmd.Flags().IntVar(&fileTTR, "file-cache-ttr", 0, "Milliseconds before cached files require revalidation.")
	cmd.Flags().IntVar(&metadataTTR, "metadata-cache-ttr", 0, "Milliseconds before cached metadata requires revalidation.")

	return cmd
}

func (m *RepositoryManager) updateVirtualCmd() *cobra.Command {
	var (
		newName, localRepository string
		children                 []string
	)

	cmd := &cobra.Command{
		Use:          "virtual [name]",
		Short:        "Update a virtual repository (ID or name)",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			var opts repoflow.RepositoryVirtualUpdateOptions
			changed := false

			if f.Changed("name") {
				opts.Name, changed = &newName, true
			}
			if f.Changed("child-repository") {
				opts.ChildRepositoryIds, changed = children, true
			}
			if f.Changed("local-repository") {
				opts.UploadLocalRepositoryId, changed = &localRepository, true
			}
			if !changed {
				return errNothingToUpdate
			}

			data, err := m.GetAPIClient().UpdateVirtualRepository(m.workspace, args[0], opts)
			if err != nil {
				return err
			}
			return m.printUpdated(args[0], data)
		},
	}

	cmd.Flags().StringVar(&newName, "name", "", "New name of the repository.")
	cmd.Flags().StringSliceVarP(
		&children, "child-repository", "r", nil,
		"IDs of repositories included in the virtual repository (replaces the current list).",
	)
	cmd.Flags().StringVar(
		&localRepository, "local-repository", "",
		"ID of a local repository where uploads will be stored (must also be a child repository).",
	)

	return cmd
}

// visibilityCmd builds the "repository visibility" command.
func (m *RepositoryManager) visibilityCmd() *cobra.Command {
	var permission string

	cmd := &cobra.Command{
		Use:   "visibility [name] [public|private]",
		Short: "Set a repository public or private (ID or name)",
		Long: "Set a repository public or private.\n\n" +
			"When public, --permission sets what anonymous users can do: " +
			"canView (API default), canDeploy or canManage.",
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 1 {
				return visibilities, cobra.ShellCompDirectiveNoFileComp
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name, visibility := args[0], args[1]

			if !slices.Contains(visibilities, visibility) {
				return fmt.Errorf("invalid visibility %q: must be one of %v", visibility, visibilities)
			}
			if permission != "" {
				if visibility != "public" {
					return errors.New("--permission can only be used with public visibility")
				}
				if !slices.Contains(permissionLevels, permission) {
					return fmt.Errorf("invalid permission %q: must be one of %v", permission, permissionLevels)
				}
			}

			data, err := m.GetAPIClient().SetRepositoryVisibility(m.workspace, name, repoflow.RepositoryVisibilityOptions{
				Visibility:                visibility,
				RepositoryPermissionLevel: permission,
			})
			if err != nil {
				return err
			}

			if m.Output == "text" || m.Output == "" {
				fmt.Printf("Repository '%s' on workspace '%s' is now %s.\n", name, m.workspace, visibility)
				return nil
			}
			return factory.HandleOutput(m.Utils, data)
		},
	}

	cmd.Flags().StringVar(
		&permission, "permission", "",
		"Anonymous user permission when public (canView, canDeploy, canManage).",
	)
	cmd.RegisterFlagCompletionFunc("permission", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return permissionLevels, cobra.ShellCompDirectiveNoFileComp
	})

	return cmd
}

func (m *RepositoryManager) printUpdated(name string, data *repoflow.Repository) error {
	if m.Output == "text" || m.Output == "" {
		fmt.Printf("Successfully updated repository '%s' on workspace '%s'.\n", name, m.workspace)
		return nil
	}
	return factory.HandleOutput(m.Utils, data)
}
