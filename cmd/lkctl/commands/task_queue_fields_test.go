package commands

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	"github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

// The `set` flags of each queue are kept by hand, for their usage text, and
// bound to the generated setters of the queue-config, so the compiler checks
// that a flag's type fits its field. It does not check their names: every
// field of the generated queue-config needs a flag named after its JSON name
// that sets that field, and only that field.
func TestTaskQueueFields_MatchTheGeneratedQueueConfig(t *testing.T) {
	t.Parallel()
	requests := map[client.Queue]any{
		client.QueueTabularPurge:      managementv1.SetPurgeQueueConfig{},
		client.QueueSoftDeletion:      managementv1.SetSoftDeletionQueueConfig{},
		client.QueueTaskLogCleanup:    managementv1.SetTaskLogCleanupConfig{},
		client.QueueExpireSnapshots:   managementv1.SetExpireSnapshotsQueueConfig{},
		client.QueueOptimize:          managementv1.SetOptimizeQueueConfig{},
		client.QueueRemoveOrphanFiles: managementv1.SetRemoveOrphanFilesQueueConfig{},
	}
	assert.Len(t, taskQueues, len(requests))

	for _, q := range taskQueues {
		request, ok := requests[q.queue]
		if !assert.True(t, ok, "no generated request for %s", q.queue) {
			continue
		}
		config, ok := reflect.TypeOf(request).FieldByName("QueueConfig")
		if !assert.True(t, ok, q.queue) {
			continue
		}
		for _, name := range generatedFieldNames(config.Type) {
			t.Run(string(q.queue)+"/"+name, func(t *testing.T) {
				t.Parallel()
				assertFlagSetsField(t, q, name)
			})
		}
	}
}

// generatedFieldNames returns the JSON names of a queue-config struct's
// fields; a free-form map has none.
func generatedFieldNames(config reflect.Type) []string {
	if config.Kind() != reflect.Struct {
		return nil
	}
	var names []string
	for i := range config.NumField() {
		name, _, _ := strings.Cut(config.Field(i).Tag.Get("json"), ",")
		if name == "" || name == "-" || name == "queue-name" {
			continue
		}
		names = append(names, name)
	}
	return names
}

// queueFlagValues maps a flag type to an argument for the flag, which is
// also the JSON of the value it sends.
var queueFlagValues = map[string]string{
	"bool":   "true",
	"int64":  "7",
	"string": `"P7D"`,
}

// assertFlagSetsField runs q's set with only the flag of the queue-config
// field name, and asserts that the request sets that field, and only that.
func assertFlagSetsField(t *testing.T, q taskQueue, name string) {
	t.Helper()
	set, _, err := NewCommand().Find([]string{"task-queue", q.use, "set"})
	require.NoError(t, err)
	flag := set.Flags().Lookup(name)
	require.NotNil(t, flag, "%s set has no --%s", q.use, name)
	value, ok := queueFlagValues[flag.Value.Type()]
	require.True(t, ok, "no value for a %s flag", flag.Value.Type())

	mux, baseURL := testutil.NewServer(t)
	args := []string{"task-queue", q.use, "set", "--" + name + "=" + strings.Trim(value, `"`)}
	path := "/management/v1/project/task-queue/"
	if q.scope == warehouseQueue {
		args = append(args, "wh-1")
		path = whQueue
	}
	sets := testutil.Respond(t, mux, "POST "+path+string(q.queue)+"/config", http.StatusNoContent, nil)

	_, err = runLkctl(t, baseURL, args...)

	require.NoError(t, err)
	assert.JSONEq(t, fmt.Sprintf(`{"queue-config":{%q:%s}}`, name, value), string(sets.Last(t).Body))
}
