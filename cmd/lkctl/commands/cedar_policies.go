package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	"github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// cedarScope is what the project-policies and warehouse-policies command
// groups differ in: the resource they act on, and the façade methods. id is
// the warehouse id, or "" for a project.
type cedarScope struct {
	resource *cedarResource
	use      string
	example  string
	list     func(ctx context.Context, c *client.Client, id string, opts []client.CallOption) (*managementv1.ScopePoliciesResponse, error)
	get      func(ctx context.Context, c *client.Client, id, name string, opts []client.CallOption) (*managementv1.ScopePolicyEntry, error)
	apply    func(ctx context.Context, c *client.Client, id string, req *managementv1.ApplyScopePoliciesRequest, opts []client.CallOption) (*managementv1.ApplyScopePoliciesResponse, error)
}

var projectCedarScope = &cedarScope{
	resource: cedarProject,
	use:      "project-policies",
	example:  "lkctl cedar project-policies",
	list: func(ctx context.Context, c *client.Client, _ string, opts []client.CallOption) (*managementv1.ScopePoliciesResponse, error) {
		return c.Cedar.ListProjectPolicies(ctx, opts...)
	},
	get: func(ctx context.Context, c *client.Client, _, name string, opts []client.CallOption) (*managementv1.ScopePolicyEntry, error) {
		return c.Cedar.GetProjectPolicy(ctx, name, opts...)
	},
	apply: func(ctx context.Context, c *client.Client, _ string, req *managementv1.ApplyScopePoliciesRequest, opts []client.CallOption) (*managementv1.ApplyScopePoliciesResponse, error) {
		return c.Cedar.ApplyProjectPolicies(ctx, req, opts...)
	},
}

var warehouseCedarScope = &cedarScope{
	resource: cedarWarehouse,
	use:      "warehouse-policies",
	example:  "lkctl cedar warehouse-policies apply 0198618c-5be8-7a82-a0b9-1076c9dd12f0",
	list: func(ctx context.Context, c *client.Client, id string, opts []client.CallOption) (*managementv1.ScopePoliciesResponse, error) {
		return c.Cedar.ListWarehousePolicies(ctx, id, opts...)
	},
	get: func(ctx context.Context, c *client.Client, id, name string, _ []client.CallOption) (*managementv1.ScopePolicyEntry, error) {
		return c.Cedar.GetWarehousePolicy(ctx, id, name)
	},
	apply: func(ctx context.Context, c *client.Client, id string, req *managementv1.ApplyScopePoliciesRequest, opts []client.CallOption) (*managementv1.ApplyScopePoliciesResponse, error) {
		return c.Cedar.ApplyWarehousePolicies(ctx, id, req, opts...)
	},
}

func newCedarScopeCmd(opts *clientOptions, s *cedarScope) *cobra.Command {
	short := lakekeeperPlus("Manage the Cedar policies of a " + s.resource.noun)
	cmd := &cobra.Command{
		Use:   s.use,
		Short: short,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	var project string
	s.resource.addFlags(cmd, &project)

	cmd.AddCommand(newCedarScopeListCmd(opts, s, &project))
	cmd.AddCommand(newCedarScopeGetCmd(opts, s, &project))
	cmd.AddCommand(newCedarScopeApplyCmd(opts, s, &project))
	return cmd
}

func addBreakGlassFlag(cmd *cobra.Command, reason *string) {
	cmd.Flags().StringVar(reason, "break-glass", "",
		"Use emergency access (break-glass), recording this reason; sent as the x-break-glass header")
}

func newCedarScopeListCmd(opts *clientOptions, s *cedarScope, project *string) *cobra.Command {
	var output, breakGlass string

	cmd := &cobra.Command{
		Use:     s.resource.usage("list", ""),
		Aliases: []string{"ls"},
		Short:   lakekeeperPlus("List the Cedar policies stored for a " + s.resource.noun),
		Long: lakekeeperPlus("List the Cedar policies stored for a "+s.resource.noun) + "\n\n" +
			"Text output ends with the scope version and whether you can change the policies.\n" +
			"With --break-glass, \"Can write\" says whether emergency access could change them.",
		Args: s.resource.nArgs(0),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, _ := s.resource.split(args)
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			resp, err := s.list(ctx, c, id, cedarCallOptions(cmd, *project, breakGlass))
			if err != nil {
				return err
			}

			switch output {
			case "json":
				return printJSON(cmd.OutOrStdout(), resp)
			case "text", "wide":
				return printScopePolicies(cmd.OutOrStdout(), output, resp)
			default:
				return fmt.Errorf("unknown output format: %s", output)
			}
		},
	}

	addBreakGlassFlag(cmd, &breakGlass)
	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format. One of: json|text|wide")
	return cmd
}

func newCedarScopeGetCmd(opts *clientOptions, s *cedarScope, project *string) *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   s.resource.usage("get", "NAME"),
		Short: lakekeeperPlus("Get a Cedar policy stored for a " + s.resource.noun + ", by name"),
		Long: lakekeeperPlus("Get a Cedar policy stored for a "+s.resource.noun+", by name") + "\n\n" +
			"JSON output includes the policy itself, as Cedar's JSON policy format.",
		Args: s.resource.nArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, rest := s.resource.split(args)
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			policy, err := s.get(ctx, c, id, rest[0], cedarCallOptions(cmd, *project, ""))
			if err != nil {
				return err
			}

			switch output {
			case "json":
				return printJSON(cmd.OutOrStdout(), policy)
			case "text", "wide":
				return printScopePolicyEntries(cmd.OutOrStdout(), output, *policy)
			default:
				return fmt.Errorf("unknown output format: %s", output)
			}
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format. One of: json|text|wide")
	return cmd
}

func newCedarScopeApplyCmd(opts *clientOptions, s *cedarScope, project *string) *cobra.Command {
	var file, output, breakGlass string

	cmd := &cobra.Command{
		Use:   s.resource.usage("apply", "-f FILE"),
		Short: lakekeeperPlus("Create, update and delete the Cedar policies of a " + s.resource.noun),
		Long: lakekeeperPlus("Create, update and delete the Cedar policies of a "+s.resource.noun) + "\n\n" +
			"Reads an apply request (JSON) from a file, or from stdin with -f -, and applies it\n" +
			"in one transaction. The request has the fields of the Management API's apply\n" +
			"request: writes (policies in Cedar's JSON policy format), deletes, replace,\n" +
			"dry-run and if-scope-version.",
		Example: fmt.Sprintf(`  # From a file
  %[1]s apply -f policies.json

  # From stdin, previewing the changes
  jq '.["dry-run"] = true' policies.json | %[1]s apply -f -`, s.example),
		Args: s.resource.nArgs(0),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, _ := s.resource.split(args)
			req, err := readApplyScopePoliciesRequest(cmd, file)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			resp, err := s.apply(ctx, c, id, req, cedarCallOptions(cmd, *project, breakGlass))
			if err != nil {
				return err
			}

			switch output {
			case "json":
				return printJSON(cmd.OutOrStdout(), resp)
			case "text":
				return printScopePolicyChanges(cmd.OutOrStdout(), resp)
			default:
				return fmt.Errorf("unknown output format: %s", output)
			}
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "Apply request file (JSON), or '-' for stdin")
	if err := cmd.MarkFlagRequired("file"); err != nil {
		panic(err) // unreachable: the flag was just registered.
	}
	addBreakGlassFlag(cmd, &breakGlass)
	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format. One of: json|text")
	return cmd
}

func readApplyScopePoliciesRequest(cmd *cobra.Command, file string) (*managementv1.ApplyScopePoliciesRequest, error) {
	var reader io.Reader
	if file == "-" {
		reader = cmd.InOrStdin()
	} else {
		f, err := os.Open(file)
		if err != nil {
			return nil, fmt.Errorf("open apply request: %w", err)
		}
		defer f.Close()
		reader = f
	}
	var req managementv1.ApplyScopePoliciesRequest
	if err := json.NewDecoder(reader).Decode(&req); err != nil {
		return nil, fmt.Errorf("decode apply request: %w", err)
	}
	return &req, nil
}

func newCedarBreakGlassStatusCmd(opts *clientOptions) *cobra.Command {
	var project, output string

	cmd := &cobra.Command{
		Use:   "break-glass-status",
		Short: lakekeeperPlus("Report whether break-glass is available to you for a project"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			status, err := c.Cedar.BreakGlassStatus(ctx, projectFlagOptions(cmd, project)...)
			if err != nil {
				return err
			}

			switch output {
			case "json":
				return printJSON(cmd.OutOrStdout(), status)
			case "text":
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "Break-glass available: %t\n", status.GetBreakGlassAvailable())
				return err
			default:
				return fmt.Errorf("unknown output format: %s", output)
			}
		},
	}

	addProjectFlag(cmd, &project)
	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format. One of: json|text")
	return cmd
}

// printScopePolicies prints the policies as a table (or "No Cedar policies"),
// then the scope versions and whether the caller can change them.
func printScopePolicies(w io.Writer, output string, resp *managementv1.ScopePoliciesResponse) error {
	if len(resp.GetPolicies()) == 0 {
		fmt.Fprintln(w, "No Cedar policies")
	} else if err := printScopePolicyEntries(w, output, resp.GetPolicies()...); err != nil {
		return err
	}
	fmt.Fprintf(w, "\nScope version: %d\n", resp.GetScopeVersion())
	if v, ok := resp.GetProjectScopeVersionOk(); ok && v != nil {
		fmt.Fprintf(w, "Project scope version: %d\n", *v)
	}
	_, err := fmt.Fprintf(w, "Can write: %t\n", resp.GetCanWrite())
	return err
}

func printScopePolicyEntries(w io.Writer, output string, entries ...managementv1.ScopePolicyEntry) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if output == "wide" {
		fmt.Fprintln(tw, "ID\tNAME\tCREATED AT\tUPDATED AT\tDESCRIPTION")
	} else {
		fmt.Fprintln(tw, "ID\tNAME\tCREATED AT\tUPDATED AT")
	}
	for i := range entries {
		e := &entries[i]
		updatedAt, _ := e.GetUpdatedAtOk()
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s", e.GetId(), e.GetName(),
			e.GetCreatedAt().Format(time.RFC3339), formatTimePtr(updatedAt))
		if output == "wide" {
			description, _ := e.GetDescriptionOk()
			fmt.Fprintf(tw, "\t%s", formatStringPtr(description))
		}
		fmt.Fprintln(tw)
	}
	return tw.Flush()
}

// printScopePolicyChanges prints the changes as a table (or "No changes"),
// then the scope version after the apply.
func printScopePolicyChanges(w io.Writer, resp *managementv1.ApplyScopePoliciesResponse) error {
	if len(resp.GetChanged()) == 0 {
		fmt.Fprintln(w, "No changes")
	} else {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "OP\tNAME\tID")
		for _, ch := range resp.GetChanged() {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", ch.GetOp(), ch.GetName(), ch.GetId())
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "\nScope version: %d\n", resp.GetScopeVersion())
	return err
}
