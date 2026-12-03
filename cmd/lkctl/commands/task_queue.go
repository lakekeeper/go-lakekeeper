package commands

import (
	"context"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	"github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// heartbeatField is the field every queue's configuration has next to its
// queue-config.
const heartbeatField = "max-seconds-since-last-heartbeat"

// flagKind is how the `set` flag of a queue-config field of type V is
// defined, and its value read back.
type flagKind[V any] struct {
	define func(cmd *cobra.Command, name, usage string)
	read   func(cmd *cobra.Command, name string) (V, error)
}

var (
	boolFlag = flagKind[bool]{
		define: func(cmd *cobra.Command, name, usage string) { cmd.Flags().Bool(name, false, usage) },
		read:   func(cmd *cobra.Command, name string) (bool, error) { return cmd.Flags().GetBool(name) },
	}
	int64Flag = flagKind[int64]{
		define: func(cmd *cobra.Command, name, usage string) { cmd.Flags().Int64(name, 0, usage) },
		read:   func(cmd *cobra.Command, name string) (int64, error) { return cmd.Flags().GetInt64(name) },
	}
	// int32Flag is an int64 flag, like the flags of the other integer
	// fields, for an int32 field; a value outside int32 fails, worded like
	// the flag's own parse errors.
	int32Flag = flagKind[int32]{
		define: func(cmd *cobra.Command, name, usage string) { cmd.Flags().Int64(name, 0, usage) },
		read: func(cmd *cobra.Command, name string) (int32, error) {
			v, err := cmd.Flags().GetInt64(name)
			if err != nil {
				return 0, err
			}
			if v < math.MinInt32 || v > math.MaxInt32 {
				return 0, fmt.Errorf("invalid argument \"%d\" for \"--%s\" flag: value out of range for int32", v, name)
			}
			return int32(v), nil
		},
	}
	stringFlag = flagKind[string]{
		define: func(cmd *cobra.Command, name, usage string) { cmd.Flags().String(name, "", usage) },
		read:   func(cmd *cobra.Command, name string) (string, error) { return cmd.Flags().GetString(name) },
	}
)

// queueField is one field of the queue-config Q: its `set` flag, named after
// the field's JSON name, bound to the field's generated accessors.
// queueFieldOf builds it.
type queueField[Q any] struct {
	name   string
	define func(cmd *cobra.Command)
	// set sets the field in cfg to the value of its flag.
	set func(cmd *cobra.Command, cfg *Q) error
	// value is the field's value in cfg as text output prints it.
	value func(cfg *Q) string
}

// queueFieldOf builds the field name of the queue-config Q, with a flag of
// kind, from the field's generated setter and Get…Ok accessor.
func queueFieldOf[Q, V any](kind flagKind[V], name, usage string, set func(*Q, V), get func(*Q) (*V, bool)) queueField[Q] {
	return queueField[Q]{
		name:   name,
		define: func(cmd *cobra.Command) { kind.define(cmd, name, usage) },
		set: func(cmd *cobra.Command, cfg *Q) error {
			v, err := kind.read(cmd, name)
			if err != nil {
				return err
			}
			set(cfg, v)
			return nil
		},
		value: func(cfg *Q) string {
			v, _ := get(cfg)
			return queueValue(v)
		},
	}
}

// queueValue is a configuration value as text output prints it: "unset"
// for one left unset, which inherits the server default.
func queueValue[V any](v *V) string {
	if v == nil {
		return "unset"
	}
	return fmt.Sprint(*v)
}

// queueTarget is what a queue command acts on: the client, and the
// warehouse of a warehouse queue or the call options (-p) of a project
// queue.
type queueTarget struct {
	c           *client.Client
	warehouseID string
	callOpts    []client.CallOption
}

// queueScope is what a queue is configured per: a warehouse, named by the
// argument of get and set, or a project, chosen with -p. warehouseQueue and
// projectQueue are its two values.
type queueScope struct {
	argUse string               // usage of the argument of get and set
	args   cobra.PositionalArgs // accepts it
	// addFlags adds the flags of get and set: -p for a project. A
	// warehouse names its project, so it adds none.
	addFlags func(cmd *cobra.Command, project *string)
	// setFor is how set's message names what it set the configuration for.
	setFor func(args []string) string
}

var (
	warehouseQueue = &queueScope{
		argUse:   " <warehouse-id>",
		args:     cobra.ExactArgs(1),
		addFlags: func(*cobra.Command, *string) {},
		setFor:   func(args []string) string { return " for warehouse " + args[0] },
	}
	projectQueue = &queueScope{
		args:     cobra.NoArgs,
		addFlags: addProjectFlag,
		setFor:   func([]string) string { return "" },
	}
)

// taskQueue describes one task queue for the `task-queue` commands.
type taskQueue struct {
	use    string       // command name
	queue  client.Queue // the server's name for the queue
	short  string
	plus   bool // a Lakekeeper+ queue
	scope  *queueScope
	config queueConfig
	// scheduler schedules tasks on the queue; nil for a queue without
	// scheduling.
	scheduler *queueScheduler
}

// queueSchedule is what `schedule` sends: the entity, and optionally when
// the task runs and which optimize steps it runs.
type queueSchedule struct {
	entity       managementv1.WarehouseTaskEntityId
	scheduledFor *time.Time
	steps        []managementv1.OptimizeStep
}

var taskQueues = []taskQueue{
	{
		use: "tabular-purge", queue: client.QueueTabularPurge, scope: warehouseQueue,
		short: "Configure the tabular_purge queue of a warehouse",
		config: newQueueConfig(map[string]any{},
			warehouseGet((*client.TaskQueues).TabularPurgeConfig),
			warehouseSet((*client.TaskQueues).SetTabularPurgeConfig)),
	},
	{
		use: "soft-deletion", queue: client.QueueSoftDeletion, scope: warehouseQueue,
		short: "Configure the soft_deletion queue of a warehouse",
		config: newQueueConfig(map[string]any{},
			warehouseGet((*client.TaskQueues).SoftDeletionConfig),
			warehouseSet((*client.TaskQueues).SetSoftDeletionConfig)),
	},
	{
		use: "task-log-cleanup", queue: client.QueueTaskLogCleanup, scope: projectQueue,
		short: "Configure the task_log_cleanup queue of a project",
		config: newQueueConfig(managementv1.TaskLogCleanupConfig{},
			projectGet((*client.TaskQueues).TaskLogCleanupConfig),
			projectSet((*client.TaskQueues).SetTaskLogCleanupConfig),
			queueFieldOf(stringFlag, "cleanup-period", "How often the cleanup runs, as an ISO 8601 duration (e.g. P1D)",
				(*managementv1.TaskLogCleanupConfig).SetCleanupPeriod,
				(*managementv1.TaskLogCleanupConfig).GetCleanupPeriodOk),
			queueFieldOf(stringFlag, "retention-period", "How long task logs are kept, as an ISO 8601 duration (e.g. P90D)",
				(*managementv1.TaskLogCleanupConfig).SetRetentionPeriod,
				(*managementv1.TaskLogCleanupConfig).GetRetentionPeriodOk),
		),
	},
	{
		use: "expire-snapshots", queue: client.QueueExpireSnapshots, scope: warehouseQueue, plus: true,
		short: "Configure the expire_snapshots queue of a warehouse",
		config: newQueueConfig(managementv1.ExpireSnapshotsQueueConfig{},
			warehouseGet((*client.TaskQueues).ExpireSnapshotsConfig),
			warehouseSet((*client.TaskQueues).SetExpireSnapshotsConfig),
			queueFieldOf(boolFlag, "enable-expire-snapshots", "Expire snapshots of all tables in the warehouse",
				(*managementv1.ExpireSnapshotsQueueConfig).SetEnableExpireSnapshots,
				(*managementv1.ExpireSnapshotsQueueConfig).GetEnableExpireSnapshotsOk),
			queueFieldOf(int64Flag, "max-snapshot-age-ms", "Maximum age of a snapshot before it expires, in milliseconds",
				(*managementv1.ExpireSnapshotsQueueConfig).SetMaxSnapshotAgeMs,
				(*managementv1.ExpireSnapshotsQueueConfig).GetMaxSnapshotAgeMsOk),
			queueFieldOf(int64Flag, "max-ref-age-ms", "Maximum age of a snapshot reference other than main, in milliseconds",
				(*managementv1.ExpireSnapshotsQueueConfig).SetMaxRefAgeMs,
				(*managementv1.ExpireSnapshotsQueueConfig).GetMaxRefAgeMsOk),
			queueFieldOf(int32Flag, "min-snapshots-to-expire", "Minimum number of expirable snapshots before a run starts",
				(*managementv1.ExpireSnapshotsQueueConfig).SetMinSnapshotsToExpire,
				(*managementv1.ExpireSnapshotsQueueConfig).GetMinSnapshotsToExpireOk),
			queueFieldOf(int32Flag, "min-snapshots-to-keep", "Minimum number of snapshots to keep per table and branch",
				(*managementv1.ExpireSnapshotsQueueConfig).SetMinSnapshotsToKeep,
				(*managementv1.ExpireSnapshotsQueueConfig).GetMinSnapshotsToKeepOk),
			queueFieldOf(boolFlag, "disable-min-age-check", "Allow ages below 24 hours",
				(*managementv1.ExpireSnapshotsQueueConfig).SetDisableMinAgeCheck,
				(*managementv1.ExpireSnapshotsQueueConfig).GetDisableMinAgeCheckOk),
		),
		scheduler: newQueueScheduler(managementv1.NewScheduleExpireSnapshotsTaskRequest,
			(*client.TaskQueues).ScheduleExpireSnapshots, nil),
	},
	{
		use: "optimize", queue: client.QueueOptimize, scope: warehouseQueue, plus: true,
		short: "Configure the optimize queue of a warehouse",
		config: newQueueConfig(managementv1.OptimizeQueueConfig{},
			warehouseGet((*client.TaskQueues).OptimizeConfig),
			warehouseSet((*client.TaskQueues).SetOptimizeConfig),
			queueFieldOf(boolFlag, "enable-optimize", "Optimize all tables in the warehouse",
				(*managementv1.OptimizeQueueConfig).SetEnableOptimize,
				(*managementv1.OptimizeQueueConfig).GetEnableOptimizeOk),
			queueFieldOf(boolFlag, "enable-compaction", "Compact data files; unset follows enable-optimize",
				(*managementv1.OptimizeQueueConfig).SetEnableCompaction,
				(*managementv1.OptimizeQueueConfig).GetEnableCompactionOk),
			queueFieldOf(boolFlag, "enable-rewrite-manifests", "Rewrite manifests; unset follows enable-optimize",
				(*managementv1.OptimizeQueueConfig).SetEnableRewriteManifests,
				(*managementv1.OptimizeQueueConfig).GetEnableRewriteManifestsOk),
			queueFieldOf(int64Flag, "target-file-size-bytes", "Size of the data and delete files written",
				(*managementv1.OptimizeQueueConfig).SetTargetFileSizeBytes,
				(*managementv1.OptimizeQueueConfig).GetTargetFileSizeBytesOk),
			queueFieldOf(int64Flag, "target-manifest-size-bytes", "Size of the manifests written",
				(*managementv1.OptimizeQueueConfig).SetTargetManifestSizeBytes,
				(*managementv1.OptimizeQueueConfig).GetTargetManifestSizeBytesOk),
		),
		scheduler: newQueueScheduler(managementv1.NewScheduleOptimizeTaskRequest,
			(*client.TaskQueues).ScheduleOptimize, setOptimizeSteps),
	},
	{
		use: "remove-orphan-files", queue: client.QueueRemoveOrphanFiles, scope: warehouseQueue, plus: true,
		short: "Configure the remove_orphan_files queue of a warehouse",
		config: newQueueConfig(managementv1.RemoveOrphanFilesQueueConfig{},
			warehouseGet((*client.TaskQueues).RemoveOrphanFilesConfig),
			warehouseSet((*client.TaskQueues).SetRemoveOrphanFilesConfig),
			queueFieldOf(boolFlag, "enable-remove-orphan-files", "Schedule orphan-file removal for all tables in the warehouse",
				(*managementv1.RemoveOrphanFilesQueueConfig).SetEnableRemoveOrphanFiles,
				(*managementv1.RemoveOrphanFilesQueueConfig).GetEnableRemoveOrphanFilesOk),
			queueFieldOf(int64Flag, "default-older-than-ms", "Remove only files older than this, in milliseconds",
				(*managementv1.RemoveOrphanFilesQueueConfig).SetDefaultOlderThanMs,
				(*managementv1.RemoveOrphanFilesQueueConfig).GetDefaultOlderThanMsOk),
			queueFieldOf(boolFlag, "disable-min-older-than-check", "Allow default-older-than-ms below 24 hours",
				(*managementv1.RemoveOrphanFilesQueueConfig).SetDisableMinOlderThanCheck,
				(*managementv1.RemoveOrphanFilesQueueConfig).GetDisableMinOlderThanCheckOk),
			queueFieldOf(boolFlag, "dry-run", "Find orphan files without deleting them",
				(*managementv1.RemoveOrphanFilesQueueConfig).SetDryRun,
				(*managementv1.RemoveOrphanFilesQueueConfig).GetDryRunOk),
			queueFieldOf(int64Flag, "max-run-time-seconds", "Maximum duration of one task attempt, in seconds",
				(*managementv1.RemoveOrphanFilesQueueConfig).SetMaxRunTimeSeconds,
				(*managementv1.RemoveOrphanFilesQueueConfig).GetMaxRunTimeSecondsOk),
			queueFieldOf(int64Flag, "maximum-interval-seconds", "Upper bound on the interval between runs, in seconds",
				(*managementv1.RemoveOrphanFilesQueueConfig).SetMaximumIntervalSeconds,
				(*managementv1.RemoveOrphanFilesQueueConfig).GetMaximumIntervalSecondsOk),
			queueFieldOf(int64Flag, "target-reclaim-bytes", "Orphan bytes a run should find; sets the interval between runs",
				(*managementv1.RemoveOrphanFilesQueueConfig).SetTargetReclaimBytes,
				(*managementv1.RemoveOrphanFilesQueueConfig).GetTargetReclaimBytesOk),
		),
		scheduler: newQueueScheduler(managementv1.NewScheduleRemoveOrphanFilesTaskRequest,
			(*client.TaskQueues).ScheduleRemoveOrphanFiles, nil),
	},
}

// queueConfigResponse is what every generated Get… queue-config response
// has; Q is its queue-config.
type queueConfigResponse[Q any] interface {
	GetMaxSecondsSinceLastHeartbeatOk() (*int64, bool)
	GetQueueConfig() Q
}

// queueConfigRequest is what every generated Set… queue-config request has:
// it is a *S, and Q is its queue-config.
type queueConfigRequest[S, Q any] interface {
	*S
	SetMaxSecondsSinceLastHeartbeat(v int64)
	SetQueueConfig(v Q)
}

// queueConfig makes a queue's get and set commands. newQueueConfig binds
// them to the generated models of the queue's configuration.
type queueConfig struct {
	newGetCmd func(opts *clientOptions, q taskQueue) *cobra.Command
	newSetCmd func(opts *clientOptions, q taskQueue) *cobra.Command
}

// newQueueConfig binds a queue's get and set to the generated models of its
// configuration: get reads the response R, set sends the request PS, and
// fields are the fields of their queue-config Q. empty is the queue-config
// with every field unset; a free-form map has no fields, so set sends it as
// it is.
func newQueueConfig[Q, S any, R queueConfigResponse[Q], PS queueConfigRequest[S, Q]](
	empty Q,
	get func(context.Context, queueTarget) (R, error),
	set func(context.Context, queueTarget, PS) error,
	fields ...queueField[Q],
) queueConfig {
	// Text output prints the fields in name order.
	slices.SortFunc(fields, func(a, b queueField[Q]) int { return strings.Compare(a.name, b.name) })
	return queueConfig{
		newGetCmd: func(opts *clientOptions, q taskQueue) *cobra.Command {
			return newQueueGetCmd(opts, q, get, fields)
		},
		newSetCmd: func(opts *clientOptions, q taskQueue) *cobra.Command {
			return newQueueSetCmd(opts, q, empty, set, fields)
		},
	}
}

// warehouseGet adapts the read of a warehouse queue's configuration.
func warehouseGet[R any](get func(*client.TaskQueues, context.Context, string) (R, error)) func(context.Context, queueTarget) (R, error) {
	return func(ctx context.Context, t queueTarget) (R, error) {
		return get(t.c.TaskQueues, ctx, t.warehouseID)
	}
}

// projectGet adapts the read of a project queue's configuration.
func projectGet[R any](get func(*client.TaskQueues, context.Context, ...client.CallOption) (R, error)) func(context.Context, queueTarget) (R, error) {
	return func(ctx context.Context, t queueTarget) (R, error) {
		return get(t.c.TaskQueues, ctx, t.callOpts...)
	}
}

// warehouseSet adapts the set of a warehouse queue's configuration.
func warehouseSet[PS any](set func(*client.TaskQueues, context.Context, string, PS) error) func(context.Context, queueTarget, PS) error {
	return func(ctx context.Context, t queueTarget, req PS) error {
		return set(t.c.TaskQueues, ctx, t.warehouseID, req)
	}
}

// projectSet adapts the set of a project queue's configuration.
func projectSet[PS any](set func(*client.TaskQueues, context.Context, PS, ...client.CallOption) error) func(context.Context, queueTarget, PS) error {
	return func(ctx context.Context, t queueTarget, req PS) error {
		return set(t.c.TaskQueues, ctx, req, t.callOpts...)
	}
}

// scheduleRequest is what every Schedule…TaskRequest has.
type scheduleRequest interface {
	SetScheduledFor(v time.Time)
}

// queueScheduler schedules tasks on a Lakekeeper+ queue of a warehouse.
// newQueueScheduler builds it.
type queueScheduler struct {
	schedule func(ctx context.Context, t queueTarget, s queueSchedule) (*managementv1.ScheduleTaskResponse, error)
	// steps: the tasks take optimize steps, so schedule has --step.
	steps bool
}

// newQueueScheduler adapts scheduling a task on a Lakekeeper+ queue: it
// builds the request with newRequest and sets --scheduled-for. setSteps sets
// the --step values on the request of a queue whose tasks take optimize
// steps; it is nil for the others, whose schedule has no --step.
func newQueueScheduler[R scheduleRequest](
	newRequest func(managementv1.WarehouseTaskEntityId) R,
	schedule func(*client.TaskQueues, context.Context, string, R) (*managementv1.ScheduleTaskResponse, error),
	setSteps func(R, []managementv1.OptimizeStep),
) *queueScheduler {
	return &queueScheduler{
		steps: setSteps != nil,
		schedule: func(ctx context.Context, t queueTarget, s queueSchedule) (*managementv1.ScheduleTaskResponse, error) {
			req := newRequest(s.entity)
			if s.scheduledFor != nil {
				req.SetScheduledFor(*s.scheduledFor)
			}
			// Only --step gives steps, and only a setSteps adds --step.
			if len(s.steps) > 0 {
				setSteps(req, s.steps)
			}
			return schedule(t.c.TaskQueues, ctx, t.warehouseID, req)
		},
	}
}

// setOptimizeSteps sets the steps an optimize task runs.
func setOptimizeSteps(req *managementv1.ScheduleOptimizeTaskRequest, steps []managementv1.OptimizeStep) {
	payload := managementv1.NewScheduleOptimizeTaskRequestPayload()
	payload.SetSteps(steps)
	req.SetPayload(*payload)
}

func newTaskQueueCmd(opts *clientOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "task-queue",
		Aliases: []string{"tq"},
		Short:   "Manage task queues",
		Long: "Manage task queues.\n\n" +
			"Each queue has get and set; the Lakekeeper+ queues also have schedule. " +
			"Queues marked (Lakekeeper+) need a Lakekeeper+ server running the queue.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	for _, q := range taskQueues {
		cmd.AddCommand(newQueueCmd(opts, q))
	}
	return cmd
}

func newQueueCmd(opts *clientOptions, q taskQueue) *cobra.Command {
	short := q.short
	if q.plus {
		short = lakekeeperPlus(short)
	}
	cmd := &cobra.Command{
		Use:     q.use,
		Aliases: []string{string(q.queue)},
		Short:   short,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(q.config.newGetCmd(opts, q))
	cmd.AddCommand(q.config.newSetCmd(opts, q))
	if q.scheduler != nil {
		cmd.AddCommand(newQueueScheduleCmd(opts, q))
	}
	return cmd
}

func newQueueGetCmd[Q any, R queueConfigResponse[Q]](
	opts *clientOptions, q taskQueue, get func(context.Context, queueTarget) (R, error), fields []queueField[Q],
) *cobra.Command {
	var (
		output  string
		project string
	)
	short := "Print the " + string(q.queue) + " queue configuration"
	if q.plus {
		short = lakekeeperPlus(short)
	}

	cmd := &cobra.Command{
		Use:   "get" + q.scope.argUse,
		Short: short,
		Long: short + "\n\n" +
			"Text output prints every field; a field shown as unset inherits the server default.",
		Args: q.scope.args,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			resp, err := get(ctx, queueTarget{c, firstArg(args), projectFlagOptions(cmd, project)})
			if err != nil {
				return err
			}

			switch output {
			case "json":
				return printJSON(cmd.OutOrStdout(), resp)
			case "text":
				printQueueConfig(cmd.OutOrStdout(), resp, fields)
				return nil
			default:
				return fmt.Errorf("unknown output format: %s", output)
			}
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format. One of: json|text")
	q.scope.addFlags(cmd, &project)
	return cmd
}

func newQueueSetCmd[Q, S any, PS queueConfigRequest[S, Q]](
	opts *clientOptions, q taskQueue, empty Q, set func(context.Context, queueTarget, PS) error, fields []queueField[Q],
) *cobra.Command {
	var project string
	short := "Set the " + string(q.queue) + " queue configuration"
	if q.plus {
		short = lakekeeperPlus(short)
	}

	cmd := &cobra.Command{
		Use:   "set" + q.scope.argUse,
		Short: short,
		Long: short + "\n\n" +
			"Only the flags given are sent; every other field is left unset and inherits the server default. " +
			"The configuration replaces the stored one.",
		Args: q.scope.args,
		RunE: func(cmd *cobra.Command, args []string) error {
			req, err := queueSetRequest[Q, S, PS](cmd, empty, fields)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			if err := set(ctx, queueTarget{c, firstArg(args), projectFlagOptions(cmd, project)}, req); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Task queue %s configuration set%s\n", q.queue, q.scope.setFor(args))
			return nil
		},
	}

	cmd.Flags().Int64(heartbeatField, 0,
		"Seconds without a heartbeat after which a running task counts as lost")
	for _, f := range fields {
		f.define(cmd)
	}
	q.scope.addFlags(cmd, &project)
	return cmd
}

func newQueueScheduleCmd(opts *clientOptions, q taskQueue) *cobra.Command {
	var (
		output       string
		scheduledFor string
		steps        []string
	)
	short := lakekeeperPlus("Schedule a " + string(q.queue) + " task for a table")

	cmd := &cobra.Command{
		Use:   "schedule <warehouse-id> <table-id>",
		Short: short,
		Long: short + "\n\n" +
			"The task runs on the next worker poll, or at --scheduled-for (RFC 3339, within about a year). " +
			"The warehouse and table configuration still apply; the server rejects the task when they disable it.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			s := queueSchedule{
				entity: managementv1.WarehouseTaskEntityIdTableAsWarehouseTaskEntityId(
					managementv1.NewWarehouseTaskEntityIdTable(args[1], "table")),
			}
			if scheduledFor != "" {
				at, err := time.Parse(time.RFC3339, scheduledFor)
				if err != nil {
					return fmt.Errorf("invalid --scheduled-for %q: want RFC 3339, e.g. 2030-01-02T03:04:05Z", scheduledFor)
				}
				s.scheduledFor = &at
			}
			for _, name := range steps {
				step, err := managementv1.NewOptimizeStepFromValue(name)
				if err != nil {
					return fmt.Errorf("invalid --step %q: want one of %s", name, optimizeStepNames())
				}
				s.steps = append(s.steps, *step)
			}
			if output != "json" && output != "text" {
				return fmt.Errorf("unknown output format: %s", output)
			}

			ctx := cmd.Context()
			c, err := newClient(ctx, opts)
			if err != nil {
				return err
			}
			resp, err := q.scheduler.schedule(ctx, queueTarget{c: c, warehouseID: args[0]}, s)
			if err != nil {
				return err
			}
			if output == "json" {
				return printJSON(cmd.OutOrStdout(), resp)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Task %s scheduled on queue %s for table %s\n", resp.GetTaskId(), q.queue, args[1])
			return nil
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format. One of: json|text")
	cmd.Flags().StringVar(&scheduledFor, "scheduled-for", "", "When the task runs, in RFC 3339; default: the next worker poll")
	if q.scheduler.steps {
		cmd.Long += "\n\nWithout --step the server runs its default steps. Steps: " + optimizeStepNames() + "."
		cmd.Flags().StringArrayVar(&steps, "step", nil, "Optimize step to run; repeat for several. One of: "+optimizeStepNames())
	}
	return cmd
}

func optimizeStepNames() string {
	names := make([]string, 0, len(managementv1.AllowedOptimizeStepEnumValues))
	for _, s := range managementv1.AllowedOptimizeStepEnumValues {
		names = append(names, string(s))
	}
	return strings.Join(names, ", ")
}

// queueSetRequest builds a queue's Set… request from the flags given, and
// only those: a field whose flag is not given stays unset, and inherits the
// server default.
func queueSetRequest[Q, S any, PS queueConfigRequest[S, Q]](cmd *cobra.Command, empty Q, fields []queueField[Q]) (PS, error) {
	cfg := empty
	for _, f := range fields {
		if !cmd.Flags().Changed(f.name) {
			continue
		}
		if err := f.set(cmd, &cfg); err != nil {
			return nil, err
		}
	}
	req := PS(new(S))
	req.SetQueueConfig(cfg)
	if cmd.Flags().Changed(heartbeatField) {
		v, err := cmd.Flags().GetInt64(heartbeatField)
		if err != nil {
			return nil, err
		}
		req.SetMaxSecondsSinceLastHeartbeat(v)
	}
	return req, nil
}

// printQueueConfig prints the heartbeat setting, then every field of the
// queue-config in name order, as "<name>: <value>", with "unset" for a field
// the configuration leaves unset.
func printQueueConfig[Q any](w io.Writer, resp queueConfigResponse[Q], fields []queueField[Q]) {
	heartbeat, _ := resp.GetMaxSecondsSinceLastHeartbeatOk()
	fmt.Fprintf(w, "%s: %s\n", heartbeatField, queueValue(heartbeat))
	cfg := resp.GetQueueConfig()
	for _, f := range fields {
		fmt.Fprintf(w, "%s: %s\n", f.name, f.value(&cfg))
	}
}

func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}
