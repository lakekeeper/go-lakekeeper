package commands

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// lakekeeperPlus marks a command's short help as needing Lakekeeper+.
// Lakekeeper+ commands are always registered; this marking is how help
// tells them apart, without contacting a server.
func lakekeeperPlus(short string) string {
	return short + " (Lakekeeper+)"
}

// cedarResource is what a Cedar scope command group acts on, a project or a
// warehouse: its noun, the arguments naming it, its flags, and how a message
// names it. The policies and the predefined-policies groups each hold one;
// cedarProject and cedarWarehouse are its two values.
type cedarResource struct {
	noun string // "project" or "warehouse"
	// idArgs are the positional arguments naming the resource: WAREHOUSEID,
	// or none for a project, which -p chooses.
	idArgs []string
	// addFlags adds the group's flags: -p for a project. A warehouse names
	// its project, so it adds none.
	addFlags func(cmd *cobra.Command, project *string)
	// name names the resource a command acted on, from its id or the value
	// of -p.
	name func(cmd *cobra.Command, id, project string) string
}

var (
	cedarProject = &cedarResource{
		noun:     "project",
		addFlags: addProjectFlag,
		name: func(cmd *cobra.Command, _, project string) string {
			if cmd.Flags().Changed("project") {
				return "project " + project
			}
			return "the project" // the server's default
		},
	}
	cedarWarehouse = &cedarResource{
		noun:     "warehouse",
		idArgs:   []string{"WAREHOUSEID"},
		addFlags: func(*cobra.Command, *string) {},
		name: func(_ *cobra.Command, id, _ string) string {
			return "warehouse " + id
		},
	}
)

// usage is a command's usage line: the verb, the arguments naming the
// resource, then rest.
func (r *cedarResource) usage(verb, rest string) string {
	return strings.Join(slices.Concat([]string{verb}, r.idArgs, strings.Fields(rest)), " ")
}

// nArgs accepts the arguments naming the resource, followed by rest more.
func (r *cedarResource) nArgs(rest int) cobra.PositionalArgs {
	return cobra.ExactArgs(len(r.idArgs) + rest)
}

// split splits the positional arguments into the resource's id ("" for a
// project) and the rest.
func (r *cedarResource) split(args []string) (string, []string) {
	n := len(r.idArgs)
	return firstArg(args[:n]), args[n:]
}

// cedarCallOptions maps -p (registered for a project only) and --break-glass
// (where registered) to façade call options. A given --break-glass, even an
// empty one, becomes WithBreakGlass, so an empty reason fails in the façade
// instead of being dropped.
func cedarCallOptions(cmd *cobra.Command, project, breakGlass string) []client.CallOption {
	opts := projectFlagOptions(cmd, project)
	if f := cmd.Flags().Lookup("break-glass"); f != nil && f.Changed {
		opts = append(opts, client.WithBreakGlass(breakGlass))
	}
	return opts
}

func newCedarCmd(opts *clientOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cedar",
		Short: lakekeeperPlus("Manage Cedar policies"),
		Long: lakekeeperPlus("Manage Cedar policies") + "\n\n" +
			"Needs Lakekeeper+ with the Cedar authorization backend.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(newCedarSchemaCmd(opts))
	cmd.AddCommand(newCedarScopeCmd(opts, projectCedarScope))
	cmd.AddCommand(newCedarScopeCmd(opts, warehouseCedarScope))
	cmd.AddCommand(newCedarBreakGlassStatusCmd(opts))
	cmd.AddCommand(newCedarPredefinedCmd(opts, projectPredefinedScope))
	cmd.AddCommand(newCedarPredefinedCmd(opts, warehousePredefinedScope))
	cmd.AddCommand(newCedarPolicySourcesCmd(opts))
	cmd.AddCommand(newCedarEntitySourcesCmd(opts))
	cmd.AddCommand(newCedarServerPoliciesCmd(opts))
	cmd.AddCommand(newCedarResolveEntitiesCmd(opts))

	return cmd
}

func newCedarSchemaCmd(opts *clientOptions) *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "schema",
		Short: lakekeeperPlus("Print the active Cedar schema"),
		Long: lakekeeperPlus("Print the active Cedar schema") + "\n\n" +
			"Text output prints each schema fragment under a comment naming its file.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			schema, err := c.Cedar.Schema(ctx)
			if err != nil {
				return err
			}

			switch output {
			case "json":
				return printJSON(cmd.OutOrStdout(), schema)
			case "text":
				return printCedarSchema(cmd.OutOrStdout(), schema.GetSchemaFragments())
			default:
				return fmt.Errorf("unknown output format: %s", output)
			}
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format. One of: json|text")
	return cmd
}

// printCedarSchema prints the fragments in path order, each under a "// <path>"
// line (a Cedar comment), separated by blank lines.
func printCedarSchema(w io.Writer, fragments map[string]string) error {
	for i, p := range slices.Sorted(maps.Keys(fragments)) {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "// %s\n%s\n", p, strings.TrimRight(fragments[p], "\n"))
	}
	return nil
}
