package service

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/steveiliop56/ding"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/test"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

// This file exercises the LDAP login path against an in-process fake LDAP
// directory speaking just enough of the wire protocol (bind + search) for
// the real client in ldap_service.go to run against it. The LDAP service
// internals are not modified; the fake only replaces the server on the
// other end of the connection.

// --- minimal BER encoding helpers ---

func berLength(n int) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}

	var tmp [4]byte
	i := len(tmp)
	for n > 0 {
		i--
		tmp[i] = byte(n)
		n >>= 8
	}

	out := []byte{0x80 | byte(len(tmp)-i)}
	return append(out, tmp[i:]...)
}

func berTLV(tag byte, content ...[]byte) []byte {
	var body []byte
	for _, part := range content {
		body = append(body, part...)
	}

	out := []byte{tag}
	out = append(out, berLength(len(body))...)
	return append(out, body...)
}

func berInt(n int) []byte {
	if n == 0 {
		return berTLV(0x02, []byte{0})
	}

	var tmp [4]byte
	i := len(tmp)
	for n > 0 {
		i--
		tmp[i] = byte(n)
		n >>= 8
	}
	if tmp[i]&0x80 != 0 {
		i--
		tmp[i] = 0
	}

	return berTLV(0x02, tmp[i:])
}

func berEnum(n int) []byte {
	content := berInt(n)
	// Reuse the integer body under the enumerated tag.
	return berTLV(0x0a, content[2:])
}

func berOctet(s string) []byte {
	return berTLV(0x04, []byte(s))
}

func berResult(tag byte, code int) []byte {
	return berTLV(tag, berEnum(code), berOctet(""), berOctet(""))
}

func berMessage(id int, op []byte) []byte {
	return berTLV(0x30, berInt(id), op)
}

// --- minimal BER decoding helpers ---

// berReadTLV reads one TLV from r and returns its tag and content. It only
// supports the single-byte tags LDAP uses for the messages handled here.
func berReadTLV(r *bufio.Reader) (byte, []byte, error) {
	tag, err := r.ReadByte()
	if err != nil {
		return 0, nil, err
	}

	firstLen, err := r.ReadByte()
	if err != nil {
		return 0, nil, err
	}

	length := int(firstLen)
	if firstLen&0x80 != 0 {
		length = 0
		for i := 0; i < int(firstLen&0x7f); i++ {
			b, err := r.ReadByte()
			if err != nil {
				return 0, nil, err
			}
			length = length<<8 | int(b)
		}
	}

	content := make([]byte, length)
	if _, err := io.ReadFull(r, content); err != nil {
		return 0, nil, err
	}

	return tag, content, nil
}

// berParseTLV parses one TLV from the front of b, returning the tag, the
// content and the remainder.
func berParseTLV(b []byte) (byte, []byte, []byte, error) {
	r := bufio.NewReader(bytes.NewReader(b))

	tag, content, err := berReadTLV(r)
	if err != nil {
		return 0, nil, nil, err
	}

	consumed := len(b) - r.Buffered()
	return tag, content, b[consumed:], nil
}

func berDecodeInt(content []byte) int {
	n := 0
	for _, b := range content {
		n = n<<8 | int(b)
	}
	return n
}

// --- the fake directory ---

type fakeLDAPUser struct {
	uid      string
	dn       string
	cn       string
	mail     string
	password string
}

type fakeLDAPGroup struct {
	dn     string
	member string
}

type fakeLDAPServer struct {
	listener net.Listener

	bindDN       string
	bindPassword string

	users  []fakeLDAPUser
	groups []fakeLDAPGroup

	mu    sync.Mutex
	binds []string
}

func newFakeLDAPServer(t *testing.T) *fakeLDAPServer {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	fake := &fakeLDAPServer{
		listener:     listener,
		bindDN:       "cn=admin,dc=example,dc=com",
		bindPassword: "admin-password",
		users: []fakeLDAPUser{
			{
				uid:      "alice",
				dn:       "uid=alice,ou=people,dc=example,dc=com",
				cn:       "Alice Example",
				mail:     "alice@example.com",
				password: "alice-password",
			},
			{
				uid:      "dup",
				dn:       "uid=dup1,ou=people,dc=example,dc=com",
				cn:       "Dup One",
				mail:     "dup1@example.com",
				password: "dup-password",
			},
			{
				uid:      "dup",
				dn:       "uid=dup2,ou=people,dc=example,dc=com",
				cn:       "Dup Two",
				mail:     "dup2@example.com",
				password: "dup-password",
			},
		},
		groups: []fakeLDAPGroup{
			{dn: "cn=admins,ou=groups,dc=example,dc=com", member: "uid=alice,ou=people,dc=example,dc=com"},
			{dn: "cn=dev,ou=groups,dc=example,dc=com", member: "uid=alice,ou=people,dc=example,dc=com"},
		},
	}

	go fake.serve()
	t.Cleanup(func() { _ = fake.listener.Close() })

	return fake
}

func (f *fakeLDAPServer) addr() string {
	return "ldap://" + f.listener.Addr().String()
}

func (f *fakeLDAPServer) serve() {
	for {
		conn, err := f.listener.Accept()
		if err != nil {
			return
		}
		go f.handle(conn)
	}
}

func (f *fakeLDAPServer) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)

	for {
		_, content, err := berReadTLV(r)
		if err != nil {
			return
		}

		// LDAPMessage: messageID, then the protocol op.
		_, idContent, rest, err := berParseTLV(content)
		if err != nil {
			return
		}
		id := berDecodeInt(idContent)

		opTag, opContent, _, err := berParseTLV(rest)
		if err != nil {
			return
		}

		switch opTag {
		case 0x60: // BindRequest
			if !f.handleBind(conn, id, opContent) {
				return
			}
		case 0x63: // SearchRequest
			f.handleSearch(conn, id, string(opContent))
		case 0x42: // UnbindRequest
			return
		default:
			// Anything else (abandon, extended ops) ends the session;
			// the service under test never sends them.
			return
		}
	}
}

func (f *fakeLDAPServer) handleBind(conn net.Conn, id int, content []byte) bool {
	// BindRequest: version, name, authentication ([0] simple password).
	_, _, rest, err := berParseTLV(content)
	if err != nil {
		return false
	}

	_, nameContent, rest, err := berParseTLV(rest)
	if err != nil {
		return false
	}
	name := string(nameContent)

	_, passwordContent, _, err := berParseTLV(rest)
	if err != nil {
		return false
	}
	password := string(passwordContent)

	f.mu.Lock()
	f.binds = append(f.binds, name)
	f.mu.Unlock()

	code := 49 // invalidCredentials
	if name == "" {
		code = 0 // anonymous bind
	} else if name == f.bindDN && password == f.bindPassword {
		code = 0
	} else {
		for _, user := range f.users {
			if user.dn == name && user.password == password {
				code = 0
				break
			}
		}
	}

	_, err = conn.Write(berMessage(id, berResult(0x61, code)))
	return err == nil
}

func (f *fakeLDAPServer) handleSearch(conn net.Conn, id int, raw string) {
	entry := func(dn string, attrs map[string][]string) []byte {
		var attrSeqs []byte
		for name, values := range attrs {
			var vals []byte
			for _, value := range values {
				vals = append(vals, berOctet(value)...)
			}
			attrSeqs = append(attrSeqs, berTLV(0x30, berOctet(name), berTLV(0x31, vals))...)
		}
		return berMessage(id, berTLV(0x64, berOctet(dn), berTLV(0x30, attrSeqs)))
	}

	writeDone := func() {
		_, _ = conn.Write(berMessage(id, berResult(0x65, 0)))
	}

	// Filters arrive BER-encoded as descriptor/value pairs, not as the
	// textual filter string, so matching works on the encoded assertion
	// values: a value appears as a complete octet string TLV.
	assertsValue := func(value string) bool {
		return strings.Contains(raw, string(berOctet(value)))
	}

	switch {
	case strings.Contains(raw, "uniquemember"):
		// Group search: the assertion value is the user DN.
		for _, group := range f.groups {
			if assertsValue(group.member) {
				_, _ = conn.Write(entry(group.dn, map[string][]string{}))
			}
		}
	case strings.Contains(raw, "uid"):
		// User search: the assertion value is the username.
		for _, user := range f.users {
			if assertsValue(user.uid) {
				_, _ = conn.Write(entry(user.dn, map[string][]string{
					"cn":   {user.cn},
					"mail": {user.mail},
				}))
			}
		}
	case assertsValue("person"):
		// User count search: (objectClass=person) matches everyone.
		for _, user := range f.users {
			_, _ = conn.Write(entry(user.dn, map[string][]string{}))
		}
	}

	writeDone()
}

func (f *fakeLDAPServer) config(t *testing.T) (model.Config, model.RuntimeConfig) {
	t.Helper()

	cfg, runtime := test.CreateTestConfigs(t)
	cfg.LDAP.Address = f.addr()
	cfg.LDAP.BindDN = f.bindDN
	cfg.LDAP.BindPassword = f.bindPassword
	cfg.LDAP.BaseDN = "dc=example,dc=com"
	cfg.LDAP.SearchFilter = "(uid=%s)"
	cfg.LDAP.GroupSearchFilter = "(&(objectclass=groupOfUniqueNames)(uniquemember=%s))"
	cfg.LDAP.GroupCacheTTL = 900

	return cfg, runtime
}

func newLDAPService(t *testing.T, fake *fakeLDAPServer) (*LDAPService, model.Config, model.RuntimeConfig) {
	t.Helper()

	log := logger.NewLogger().WithTestConfig()
	log.Init()

	cfg, runtime := fake.config(t)

	svc, err := NewLDAPService(LDAPServiceInput{
		Log:    log,
		Config: &cfg,
		Ding:   ding.New(context.TODO()),
		Ctx:    context.TODO(),
	})
	require.NoError(t, err)
	require.NotNil(t, svc)

	return svc, cfg, runtime
}

func TestLDAPServiceAgainstFakeDirectory(t *testing.T) {
	fake := newFakeLDAPServer(t)
	svc, _, _ := newLDAPService(t, fake)

	entry, err := svc.LookupUser("alice")
	require.NoError(t, err)
	assert.Equal(t, "uid=alice,ou=people,dc=example,dc=com", entry.DN)
	assert.Equal(t, "Alice Example", entry.CN)
	assert.Equal(t, "alice@example.com", entry.Email)
	assert.Equal(t, []string{"admins", "dev"}, entry.Groups)

	// The second lookup for the same user is served from the cache and
	// returns the same entry.
	cached, err := svc.LookupUser("alice")
	require.NoError(t, err)
	assert.Equal(t, entry, cached)

	_, err = svc.LookupUser("mallory")
	require.ErrorIs(t, err, ErrLDAPNoUsers)

	_, err = svc.LookupUser("dup")
	require.ErrorIs(t, err, ErrLDAPMultipleUsers)

	count, err := svc.GetUserCount()
	require.NoError(t, err)
	assert.Equal(t, 3, count)
}

func TestLDAPServiceEnsureBind(t *testing.T) {
	fake := newFakeLDAPServer(t)
	svc, _, _ := newLDAPService(t, fake)

	require.NoError(t, svc.EnsureBind("uid=alice,ou=people,dc=example,dc=com", "alice-password"))

	err := svc.EnsureBind("uid=alice,ou=people,dc=example,dc=com", "wrong-password")
	require.ErrorIs(t, err, ErrLDAPInvalidCredentials)

	// After the failed bind the service account is rebound, so the
	// service keeps working.
	entry, lookupErr := svc.LookupUser("alice")
	require.NoError(t, lookupErr)
	assert.Equal(t, "alice@example.com", entry.Email)
}

func TestAuthServiceLDAPLoginFlow(t *testing.T) {
	fake := newFakeLDAPServer(t)
	ldapSvc, cfg, runtime := newLDAPService(t, fake)

	log := logger.NewLogger().WithTestConfig()
	log.Init()

	auth, err := NewAuthService(AuthServiceInput{
		Log:     log,
		Config:  &cfg,
		Runtime: &runtime,
		Ding:    ding.New(context.TODO()),
		LDAP:    ldapSvc,
	})
	require.NoError(t, err)

	user, err := auth.Authenticate("alice", "alice-password")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.NotNil(t, user.LDAP)
	assert.Equal(t, model.UserTypeLDAP, user.Type)
	assert.Equal(t, "uid=alice,ou=people,dc=example,dc=com", user.LDAP.DN)
	assert.Equal(t, "Alice Example", user.LDAP.Name)
	assert.Equal(t, "alice@example.com", user.LDAP.Email)
	assert.Equal(t, []string{"admins", "dev"}, user.LDAP.Groups)

	_, err = auth.Authenticate("alice", "wrong-password")
	require.ErrorIs(t, err, ErrUserInvalidPassword)

	_, err = auth.Authenticate("mallory", "whatever")
	require.ErrorIs(t, err, ErrUserNotFound)

	ldapUser, err := auth.GetLDAPUser("alice")
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", ldapUser.Email)

	// Sanity check that the whole flow really went over the wire to the
	// fake directory: the service account bound at connect time.
	fake.mu.Lock()
	defer fake.mu.Unlock()
	assert.Contains(t, fake.binds, fake.bindDN)
	assert.Contains(t, fake.binds, "uid=alice,ou=people,dc=example,dc=com")
}

func TestLDAPServiceNotConfigured(t *testing.T) {
	log := logger.NewLogger().WithTestConfig()
	log.Init()

	cfg, _ := test.CreateTestConfigs(t)
	cfg.LDAP.Address = ""

	svc, err := NewLDAPService(LDAPServiceInput{
		Log:    log,
		Config: &cfg,
		Ding:   ding.New(context.TODO()),
		Ctx:    context.TODO(),
	})
	require.NoError(t, err)
	assert.Nil(t, svc)

	// AuthService without an LDAP service reports the lookup as
	// unavailable instead of panicking on the nil service.
	runtime := model.RuntimeConfig{}
	auth, err := NewAuthService(AuthServiceInput{
		Log:     log,
		Config:  &cfg,
		Runtime: &runtime,
		Ding:    ding.New(context.TODO()),
	})
	require.NoError(t, err)

	_, err = auth.GetLDAPUser("alice")
	require.ErrorContains(t, err, "ldap service not configured")
}
