package commands

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	"github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// predefinedScope is what the project-predefined-policies and
// warehouse-predefined-policies command groups differ in: the resource they
// act on, what reset returns it to, and the façade methods.
type predefinedScope struct {
	resource *cedarResource
	use      string
	example  string
	// resetTo is what reset returns the predefined policies to.
	resetTo string
	list    func(ctx context.Context, c *client.Client, id string, o *client.PredefinedPoliciesOptions, opts []client.CallOption) (*managementv1.PredefinedPoliciesResponse, error)
	set     func(ctx context.Context, c *client.Client, id string, changes []managementv1.PredefinedPolicyChange, o *client.PredefinedPoliciesOptions, opts []client.CallOption) (*managementv1.PredefinedPoliciesResponse, error)
	reset   func(ctx context.Context, c *client.Client, id string, opts []client.CallOption) error
}

var projectPredefinedScope = &predefinedScope{
	resource: cedarProject,
	use:      "project-predefined-policies",
	example:  "lkctl cedar project-predefined-policies",
	resetTo:  "the provided defaults",
	list: func(ctx context.Context, c *client.Client, _ string, o *client.PredefinedPoliciesOptions, opts []client.CallOption) (*managementv1.PredefinedPoliciesResponse, error) {
		return c.Cedar.ListProjectPredefinedPolicies(ctx, o, opts...)
	},
	set: func(ctx context.Context, c *client.Client, _ string, changes []managementv1.PredefinedPolicyChange, o *client.PredefinedPoliciesOptions, opts []client.CallOption) (*managementv1.PredefinedPoliciesResponse, error) {
		return c.Cedar.SetProjectPredefinedPolicies(ctx, changes, o, opts...)
	},
	reset: func(ctx context.Context, c *client.Client, _ string, opts []client.CallOption) error {
		return c.Cedar.ResetProjectPredefinedPolicies(ctx, opts...)
	},
}

var warehousePredefinedScope = &predefinedScope{
	resource: cedarWarehouse,
	use:      "warehouse-predefined-policies",
	example:  "lkctl cedar warehouse-predefined-policies set 0198618c-5be8-7a82-a0b9-1076c9dd12f0",
	resetTo:  "its project",
	list: func(ctx context.Context, c *client.Client, id string, o *client.PredefinedPoliciesOptions, opts []client.CallOption) (*managementv1.PredefinedPoliciesResponse, error) {
		return c.Cedar.ListWarehousePredefinedPolicies(ctx, id, o, opts...)
	},
	set: func(ctx context.Context, c *client.Client, id string, changes []managementv1.PredefinedPolicyChange, o *client.PredefinedPoliciesOptions, opts []client.CallOption) (*managementv1.PredefinedPoliciesResponse, error) {
		return c.Cedar.SetWarehousePredefinedPolicies(ctx, id, changes, o, opts...)
	},
	reset: func(ctx context.Context, c *client.Client, id string, _ []client.CallOption) error {
		return c.Cedar.ResetWarehousePredefinedPolicies(ctx, id)
	},
}

func newCedarPredefinedCmd(opts *clientOptions, s *predefinedScope) *cobra.Command {
	cmd := &cobra.Command{
		Use:   s.use,
		Short: lakekeeperPlus("Manage the predefined Cedar policies of a " + s.resource.noun),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	var project string
	s.resource.addFlags(cmd, &project)

	cmd.AddCommand(newCedarPredefinedListCmd(opts, s, &project))
	cmd.AddCommand(newCedarPredefinedSetCmd(opts, s, &project))
	cmd.AddCommand(newCedarPredefinedResetCmd(opts, s, &project))
	return cmd
}

func addIncludePolicyFlag(cmd *cobra.Command, include *bool) {
	cmd.Flags().BoolVar(include, "include-policy", false,
		"Include each policy's rule (Cedar's JSON policy format) in JSON output")
}

func newCedarPredefinedListCmd(opts *clientOptions, s *predefinedScope, project *string) *cobra.Command {
	var output, breakGlass string
	var includePolicy bool

	short := "List the predefined Cedar policies of a " + s.resource.noun + " with their enablement"
	cmd := &cobra.Command{
		Use:     s.resource.usage("list", ""),
		Aliases: []string{"ls"},
		Short:   lakekeeperPlus(short),
		Long: lakekeeperPlus(short) + "\n\n" +
			"Text output ends with whether the " + s.resource.noun + " has decided anything itself (curated)\n" +
			"and whether the server evaluates predefined policies at all. With --break-glass,\n" +
			"CAN TOGGLE says whether emergency access could switch each policy.",
		Args: s.resource.nArgs(0),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, _ := s.resource.split(args)
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			resp, err := s.list(ctx, c, id, &client.PredefinedPoliciesOptions{IncludePolicy: includePolicy},
				cedarCallOptions(cmd, *project, breakGlass))
			if err != nil {
				return err
			}
			return printPredefinedPoliciesAs(cmd.OutOrStdout(), output, resp)
		},
	}

	addBreakGlassFlag(cmd, &breakGlass)
	addIncludePolicyFlag(cmd, &includePolicy)
	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format. One of: json|text|wide")
	return cmd
}

func newCedarPredefinedSetCmd(opts *clientOptions, s *predefinedScope, project *string) *cobra.Command {
	var output, breakGlass string
	var enable, disable []string
	var includePolicy bool

	short := "Enable or disable predefined Cedar policies of a " + s.resource.noun
	cmd := &cobra.Command{
		Use:   s.resource.usage("set", "[--enable ID]... [--disable ID]..."),
		Short: lakekeeperPlus(short),
		Long: lakekeeperPlus(short) + "\n\n" +
			"Sends the changes in one request and prints the " + s.resource.noun + "'s listing as of the write.\n" +
			"Policies not named keep their state. The first change curates the " + s.resource.noun + ".",
		Example: fmt.Sprintf(`  # Disable one policy, enable two
  %[1]s set --disable predefined-grants-table-select --enable predefined-a,predefined-b`, s.example),
		Args: s.resource.nArgs(0),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, _ := s.resource.split(args)
			changes := predefinedPolicyChanges(enable, disable)
			if len(changes) == 0 {
				return errors.New("name at least one policy with --enable or --disable")
			}
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			resp, err := s.set(ctx, c, id, changes, &client.PredefinedPoliciesOptions{IncludePolicy: includePolicy},
				cedarCallOptions(cmd, *project, breakGlass))
			if err != nil {
				return err
			}
			return printPredefinedPoliciesAs(cmd.OutOrStdout(), output, resp)
		},
	}

	cmd.Flags().StringSliceVar(&enable, "enable", nil, "Predefined policy ids to enable (repeatable, comma-separated)")
	cmd.Flags().StringSliceVar(&disable, "disable", nil, "Predefined policy ids to disable (repeatable, comma-separated)")
	addBreakGlassFlag(cmd, &breakGlass)
	addIncludePolicyFlag(cmd, &includePolicy)
	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format. One of: json|text|wide")
	return cmd
}

func newCedarPredefinedResetCmd(opts *clientOptions, s *predefinedScope, project *string) *cobra.Command {
	short := "Reset the predefined Cedar policies of a " + s.resource.noun + " to " + s.resetTo

	cmd := &cobra.Command{
		Use:   s.resource.usage("reset", ""),
		Short: lakekeeperPlus(short),
		Long: lakekeeperPlus(short) + "\n\n" +
			"Drops every decision the " + s.resource.noun + " has recorded about predefined policies.",
		Args: s.resource.nArgs(0),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, _ := s.resource.split(args)
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			if err := s.reset(ctx, c, id, cedarCallOptions(cmd, *project, "")); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Predefined policies of %s reset\n", s.resource.name(cmd, id, *project))
			return err
		},
	}
	return cmd
}

// predefinedPolicyChanges turns the --enable and --disable ids into changes,
// enables first, each in the order given.
func predefinedPolicyChanges(enable, disable []string) []managementv1.PredefinedPolicyChange {
	changes := make([]managementv1.PredefinedPolicyChange, 0, len(enable)+len(disable))
	for _, id := range enable {
		changes = append(changes, managementv1.PredefinedPolicyChange{Id: id, Enabled: true})
	}
	for _, id := range disable {
		changes = append(changes, managementv1.PredefinedPolicyChange{Id: id, Enabled: false})
	}
	return changes
}

func printPredefinedPoliciesAs(w io.Writer, output string, resp *managementv1.PredefinedPoliciesResponse) error {
	switch output {
	case "json":
		return printJSON(w, resp)
	case "text", "wide":
		return printPredefinedPolicies(w, output, resp)
	default:
		return fmt.Errorf("unknown output format: %s", output)
	}
}

// printPredefinedPolicies prints the policies as a table (or "No predefined
// policies"), then whether the scope is curated and whether the server
// evaluates predefined policies.
func printPredefinedPolicies(w io.Writer, output string, resp *managementv1.PredefinedPoliciesResponse) error {
	if len(resp.GetPolicies()) == 0 {
		fmt.Fprintln(w, "No predefined policies")
	} else {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		if output == "wide" {
			fmt.Fprintln(tw, "ID\tENABLED\tDISABLED BY\tCAN TOGGLE\tUPDATED AT\tUPDATED BY\tDESCRIPTION")
		} else {
			fmt.Fprintln(tw, "ID\tENABLED\tDISABLED BY\tCAN TOGGLE")
		}
		for _, p := range resp.GetPolicies() {
			fmt.Fprintf(tw, "%s\t%t\t%s\t%t", p.GetId(), p.GetEnabled(), disabledBy(&p), p.GetCanToggle())
			if output == "wide" {
				updatedAt, _ := p.GetUpdatedAtOk()
				updatedBy, _ := p.GetUpdatedByOk()
				fmt.Fprintf(tw, "\t%s\t%s\t%s", formatTimePtr(updatedAt), formatStringPtr(updatedBy), p.GetDescription())
			}
			fmt.Fprintln(tw)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "\nCurated: %t\n", resp.GetCurated())
	_, err := fmt.Fprintf(w, "Predefined policies enabled: %t\n", resp.GetPredefinedPoliciesEnabled())
	return err
}

// disabledBy is why a policy is not in force: "(retired)" for a retired
// row, "-" when it is in force.
func disabledBy(p *managementv1.PredefinedPolicyStatus) string {
	if p.GetRetired() {
		return "(retired)"
	}
	if by, ok := p.GetDisabledByOk(); ok && by != nil {
		return string(*by)
	}
	return "-"
}
