package jwttest_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/lakekeeper/go-lakekeeper/pkg/testutil/jwttest"
)

// RFC 7519 allows a single audience as a string, or several as an array.
func TestAudience(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		aud  any
		want []string
	}{
		"string": {aud: "lakekeeper", want: []string{"lakekeeper"}},
		"array":  {aud: []string{"lakekeeper", "account"}, want: []string{"lakekeeper", "account"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			token := jwttest.Unsigned(t, map[string]any{"aud": tc.aud})

			assert.Equal(t, tc.want, jwttest.Audience(t, token))
		})
	}
}
