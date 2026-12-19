package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLDAPFilter(t *testing.T) {
	tests := []struct {
		name     string
		template string
		value    string
		expected string
	}{
		{
			name:     "substitutes every placeholder in a multi placeholder filter",
			template: "(|(uid=%s)(mail=%s))",
			value:    "alice",
			expected: "(|(uid=alice)(mail=alice))",
		},
		{
			name:     "substitutes the single placeholder of the default user filter",
			template: "(uid=%s)",
			value:    "alice",
			expected: "(uid=alice)",
		},
		{
			name:     "substitutes the single placeholder of the default group filter",
			template: "(&(objectclass=groupOfUniqueNames)(uniquemember=%s))",
			value:    "uid=alice,ou=users,dc=example,dc=com",
			expected: "(&(objectclass=groupOfUniqueNames)(uniquemember=uid=alice,ou=users,dc=example,dc=com))",
		},
		{
			name:     "escapes special characters in every substitution",
			template: "(|(uid=%s)(mail=%s))",
			value:    "a*b(c)d\\e",
			expected: "(|(uid=a\\2ab\\28c\\29d\\5ce)(mail=a\\2ab\\28c\\29d\\5ce))",
		},
		{
			name:     "leaves a filter without a placeholder unchanged",
			template: "(objectclass=person)",
			value:    "alice",
			expected: "(objectclass=person)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, ldapFilter(tt.template, tt.value))
		})
	}
}
