package utils_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/utils"
)

func TestGetSecret(t *testing.T) {
	// Setup
	file, err := os.Create("/tmp/tinyauth_test_secret")
	require.NoError(t, err)

	_, err = file.WriteString("       secret       \n")
	require.NoError(t, err)

	err = file.Close()
	require.NoError(t, err)
	defer os.Remove("/tmp/tinyauth_test_secret")

	// Get from config
	assert.Equal(t, "mysecret", utils.GetSecret("mysecret", ""))

	// Get from file
	assert.Equal(t, "secret", utils.GetSecret("", "/tmp/tinyauth_test_secret"))

	// Get from both (config should take precedence)
	assert.Equal(t, "mysecret", utils.GetSecret("mysecret", "/tmp/tinyauth_test_secret"))

	// Get from none
	assert.Equal(t, "", utils.GetSecret("", ""))

	// Get from non-existing file
	assert.Equal(t, "", utils.GetSecret("", "/tmp/non_existing_file"))
}

func TestParseSecretFile(t *testing.T) {
	// Normal case
	content := "   mysecret   \n"
	assert.Equal(t, "mysecret", utils.ParseSecretFile(content))

	// Multiple lines (should take the first non-empty line)
	content = "\n\n   firstsecret   \nsecondsecret\n"
	assert.Equal(t, "firstsecret", utils.ParseSecretFile(content))

	// All empty lines
	content = "\n   \n  \n"
	assert.Equal(t, "", utils.ParseSecretFile(content))

	// Empty content
	content = ""
	assert.Equal(t, "", utils.ParseSecretFile(content))
}

func TestEncodeBasicAuth(t *testing.T) {
	// Normal case
	username := "user"
	password := "pass"
	expected := "dXNlcjpwYXNz" // base64 of "user:pass"
	assert.Equal(t, expected, utils.EncodeBasicAuth(username, password))

	// Empty username
	username = ""
	password = "pass"
	expected = "OnBhc3M=" // base64 of ":pass"
	assert.Equal(t, expected, utils.EncodeBasicAuth(username, password))

	// Empty password
	username = "user"
	password = ""
	expected = "dXNlcjo=" // base64 of "user:"
	assert.Equal(t, expected, utils.EncodeBasicAuth(username, password))
}

func TestCheckIPFilter(t *testing.T) {
	// Exact match IPv4
	ok, err := utils.CheckIPFilter("10.10.0.1", "10.10.0.1")
	assert.NoError(t, err)
	assert.Equal(t, true, ok)

	// Non-match IPv4
	ok, err = utils.CheckIPFilter("10.10.0.1", "10.10.0.2")
	assert.NoError(t, err)
	assert.Equal(t, false, ok)

	// CIDR match IPv4
	ok, err = utils.CheckIPFilter("10.10.0.0/24", "10.10.0.2")
	assert.NoError(t, err)
	assert.Equal(t, true, ok)

	// CIDR match IPv4 with '-' instead of '/'
	ok, err = utils.CheckIPFilter("10.10.10.0-24", "10.10.10.5")
	assert.NoError(t, err)
	assert.Equal(t, true, ok)

	// CIDR non-match IPv4
	ok, err = utils.CheckIPFilter("10.10.0.0/24", "10.5.0.1")
	assert.NoError(t, err)
	assert.Equal(t, false, ok)

	// Invalid CIDR
	ok, err = utils.CheckIPFilter("10.10.0.0/222", "10.0.0.1")
	assert.ErrorContains(t, err, "invalid cidr notation: invalid CIDR address: 10.10.0.0/222")
	assert.Equal(t, false, ok)

	// Invalid IP in filter
	ok, err = utils.CheckIPFilter("invalid_ip", "10.5.5.5")
	assert.ErrorContains(t, err, "invalid ip address")
	assert.Equal(t, false, ok)

	// Invalid IP to check
	ok, err = utils.CheckIPFilter("10.10.10.10", "invalid_ip")
	assert.ErrorContains(t, err, "invalid ip address")
	assert.Equal(t, false, ok)
}

func TestCheckFilter(t *testing.T) {
	// Empty filter
	_, err := utils.CheckFilter("", "anystring")
	assert.ErrorContains(t, err, "filter is empty")

	// Exact match
	ok, err := utils.CheckFilter("hello", "hello")
	assert.NoError(t, err)
	assert.Equal(t, true, ok)

	// Regex match
	ok, err = utils.CheckFilter("/^h.*o$/", "hello")
	assert.NoError(t, err)
	assert.Equal(t, true, ok)

	// Invalid regex
	ok, err = utils.CheckFilter("/[unclosed/", "test")
	assert.ErrorContains(t, err, "invalid regex")
	assert.Equal(t, false, ok)

	// Comma-separated values
	ok, err = utils.CheckFilter("apple, banana, cherry", "banana")
	assert.NoError(t, err)
	assert.Equal(t, true, ok)

	// No match
	ok, err = utils.CheckFilter("apple, banana, cherry", "grape")
	assert.NoError(t, err)
	assert.Equal(t, false, ok)
}

func TestGenerateUUID(t *testing.T) {
	// Consistent output for same input
	id1 := utils.GenerateUUID("teststring")
	id2 := utils.GenerateUUID("teststring")
	assert.Equal(t, id1, id2)

	// Different output for different input
	id3 := utils.GenerateUUID("differentstring")
	assert.NotEqual(t, id2, id3)
}

func TestParseBasicAuth(t *testing.T) {
	tests := []struct {
		name         string
		auth         string
		wantUsername string
		wantPassword string
		wantOk       bool
	}{
		{
			name:         "valid credentials",
			auth:         "Basic " + utils.EncodeBasicAuth("user", "pass"),
			wantUsername: "user",
			wantPassword: "pass",
			wantOk:       true,
		},
		{
			name:         "password with embedded colons keeps everything after the first colon",
			auth:         "Basic " + utils.EncodeBasicAuth("user", "pa:ss:word"),
			wantUsername: "user",
			wantPassword: "pa:ss:word",
			wantOk:       true,
		},
		{
			name:   "missing colon is rejected",
			auth:   "Basic dXNlcg==", // "user" with no colon
			wantOk: false,
		},
		{
			name:         "empty password is allowed",
			auth:         "Basic " + utils.EncodeBasicAuth("user", ""),
			wantUsername: "user",
			wantPassword: "",
			wantOk:       true,
		},
		{
			name:         "empty username is allowed",
			auth:         "Basic " + utils.EncodeBasicAuth("", "pass"),
			wantUsername: "",
			wantPassword: "pass",
			wantOk:       true,
		},
		{
			name:         "empty username and password are allowed",
			auth:         "Basic " + utils.EncodeBasicAuth("", ""),
			wantUsername: "",
			wantPassword: "",
			wantOk:       true,
		},
		{
			name:   "non-Basic scheme is rejected",
			auth:   "Bearer dXNlcjpwYXNz",
			wantOk: false,
		},
		{
			name:         "scheme is case-insensitive (lowercase)",
			auth:         "basic dXNlcjpwYXNz",
			wantUsername: "user",
			wantPassword: "pass",
			wantOk:       true,
		},
		{
			name:         "scheme is case-insensitive (uppercase)",
			auth:         "BASIC dXNlcjpwYXNz",
			wantUsername: "user",
			wantPassword: "pass",
			wantOk:       true,
		},
		{
			name:   "invalid base64 payload is rejected",
			auth:   "Basic !!!not-base64!!!",
			wantOk: false,
		},
		{
			name:   "empty header is rejected",
			auth:   "",
			wantOk: false,
		},
		{
			name:   "scheme with no payload is rejected",
			auth:   "Basic ",
			wantOk: false,
		},
		{
			name:   "scheme with no separating space is rejected",
			auth:   "Basic",
			wantOk: false,
		},
		{
			name:   "double space between scheme and payload is rejected",
			auth:   "Basic  dXNlcjpwYXNz",
			wantOk: false,
		},
		{
			name:   "trailing space after the payload is rejected",
			auth:   "Basic dXNlcjpwYXNz ",
			wantOk: false,
		},
		{
			// ParseBasicAuth does not form-decode: percent-encoded
			// credentials come back verbatim and decoding is left to
			// the caller (see the token endpoint handling for #1246).
			name:         "percent-encoded credentials are returned verbatim",
			auth:         "Basic " + utils.EncodeBasicAuth("user%40example.com", "p%40ss"),
			wantUsername: "user%40example.com",
			wantPassword: "p%40ss",
			wantOk:       true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			username, password, ok := utils.ParseBasicAuth(tc.auth)
			assert.Equal(t, tc.wantOk, ok)
			assert.Equal(t, tc.wantUsername, username)
			assert.Equal(t, tc.wantPassword, password)
		})
	}
}
