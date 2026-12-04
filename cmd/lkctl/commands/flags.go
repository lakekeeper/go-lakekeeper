package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// listOpts captures the standard pagination flags shared by `list` subcommands.
type listOpts struct {
	limit int64
	token string
	name  string
}

// accessOpts captures the principal-filter flags shared by `access` subcommands.
type accessOpts struct {
	user string
	role string
}

// assignmentsOpts captures the relations filter flag shared by `assignments`
// subcommands.
type assignmentsOpts struct {
	relations []string
}

// addProjectFlag registers the persistent -p/--project flag of a resource
// command. It has no default: when omitted, no project is sent and the server
// applies its default project. Turn the value into façade call options with
// projectFlagOptions.
func addProjectFlag(cmd *cobra.Command, project *string) {
	cmd.PersistentFlags().StringVarP(project, "project", "p", "",
		"Project ID; when omitted, the server's default project is used")
}

// projectFlagOptions maps the -p/--project flag to façade call options. An
// omitted -p gives none, so the server applies its default project. A given
// -p, even an empty one, becomes WithProject, so `-p "$UNSET"` fails with
// client.ErrEmptyProjectID instead of silently targeting the default project.
func projectFlagOptions(cmd *cobra.Command, project string) []client.CallOption {
	if !cmd.Flags().Changed("project") {
		return nil
	}
	return []client.CallOption{client.WithProject(project)}
}

// decodeFileFlag decodes the JSON input a -f flag names: the file, or the
// command's stdin for "-". what names the input in errors: "open <what>: …",
// "decode <what>: …".
func decodeFileFlag[T any](cmd *cobra.Command, file, what string) (*T, error) {
	r := cmd.InOrStdin()
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", what, err)
		}
		defer f.Close()
		r = f
	}
	var v T
	if err := json.NewDecoder(r).Decode(&v); err != nil {
		return nil, fmt.Errorf("decode %s: %w", what, err)
	}
	return &v, nil
}

func addListFlags(cmd *cobra.Command, opts *listOpts) {
	cmd.Flags().Int64Var(&opts.limit, "limit", 100, "Upper bound on the number of results returned to the client")
	cmd.Flags().StringVar(&opts.token, "token", "", "Pagination token")
	cmd.Flags().StringVar(&opts.name, "name", "", "Filter by name")
}

func addAccessFlags(cmd *cobra.Command, opts *accessOpts) {
	cmd.Flags().StringVar(&opts.user, "user", "", "Filter by user")
	cmd.Flags().StringVar(&opts.role, "role", "", "Filter by role")
}

func addAssignmentsFlags(cmd *cobra.Command, opts *assignmentsOpts) {
	cmd.Flags().StringSliceVar(&opts.relations, "relations", nil, "Filter by relations (repeat for multiple, also accepts comma-separated values)")
}

// toEnums converts string flag values (e.g. --relations, --status) into a
// generated string enum type. Empty input gives nil, so a façade option
// built from it sends nothing.
func toEnums[E ~string](values []string) []E {
	if len(values) == 0 {
		return nil
	}
	out := make([]E, 0, len(values))
	for _, v := range values {
		out = append(out, E(v))
	}
	return out
}
