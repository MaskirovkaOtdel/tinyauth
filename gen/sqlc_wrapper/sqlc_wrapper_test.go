package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCoverageDiff(t *testing.T) {
	tests := []struct {
		name           string
		storeMethods   []string
		queriesMethods []string
		missing        []string
		extra          []string
	}{
		{
			name:           "exact match",
			storeMethods:   []string{"CreateUser", "GetUserByUUID"},
			queriesMethods: []string{"GetUserByUUID", "CreateUser"},
		},
		{
			name:           "withtx is not an extra method",
			storeMethods:   []string{"CreateUser"},
			queriesMethods: []string{"CreateUser", "WithTx"},
		},
		{
			name:           "store method missing from queries",
			storeMethods:   []string{"CreateUser", "DeleteUser"},
			queriesMethods: []string{"CreateUser"},
			missing:        []string{"DeleteUser"},
		},
		{
			name:           "queries method not in store interface",
			storeMethods:   []string{"CreateUser"},
			queriesMethods: []string{"CreateUser", "DeleteExpiredSessions"},
			extra:          []string{"DeleteExpiredSessions"},
		},
		{
			name:           "missing and extra at the same time",
			storeMethods:   []string{"CreateUser", "DeleteUser"},
			queriesMethods: []string{"CreateUser", "ListUsers"},
			missing:        []string{"DeleteUser"},
			extra:          []string{"ListUsers"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			missing, extra := coverageDiff(tc.storeMethods, tc.queriesMethods)

			assert.Equal(t, tc.missing, missing)
			assert.Equal(t, tc.extra, extra)
		})
	}
}
