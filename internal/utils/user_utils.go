package utils

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/tinyauthapp/tinyauth/internal/model"
	"golang.org/x/crypto/bcrypt"
)

func ParseUsers(usersStr []string, userAttributes map[string]model.UserAttributes) (*[]model.LocalUser, error) {
	var users []model.LocalUser

	if len(usersStr) == 0 {
		return nil, nil
	}

	for i, entry := range usersStr {
		if strings.TrimSpace(entry) == "" {
			continue
		}

		parsed, err := ParseUserEntry(entry)
		if err != nil {
			return nil, fmt.Errorf("user entry %d: %w", i+1, err)
		}

		for _, user := range parsed {
			if attrs, ok := userAttributes[user.Username]; ok {
				user.Attributes = attrs
			}
			users = append(users, user)
		}
	}

	return &users, nil
}

// ParseUserEntry parses a single users entry, such as one line of the users
// file. An entry normally holds one user, but the pre-v5 format allowed
// several comma-separated users on one line, so that shape is accepted too.
//
// Splitting on commas is ambiguous because a username may itself contain a
// comma. An entry is therefore only split when every comma-separated part
// parses as a user whose password is a complete bcrypt hash. Anything else
// falls back to parsing the entry as one user, and a comma that ends up
// inside the password or TOTP secret of that single user is an error rather
// than silently corrupted credentials.
func ParseUserEntry(entry string) ([]model.LocalUser, error) {
	entry = strings.TrimSpace(entry)

	if strings.Contains(entry, ",") {
		if users, ok := splitUserEntry(entry); ok {
			return users, nil
		}
	}

	user, err := ParseUser(entry)
	if err != nil {
		return nil, err
	}

	if strings.Contains(user.Password, ",") || strings.Contains(user.TOTPSecret, ",") {
		return nil, errors.New("invalid user format, password and TOTP secret must not contain commas")
	}

	return []model.LocalUser{*user}, nil
}

// splitUserEntry splits an entry on commas and parses each part as a user.
// It reports false unless the split is unambiguous: every part must be a
// user with a bcrypt password hash. One trailing comma, as written by the
// pre-v5 format, is tolerated.
func splitUserEntry(entry string) ([]model.LocalUser, bool) {
	parts := strings.Split(entry, ",")

	// A trailing comma leaves one empty final part, drop it before parsing.
	if strings.TrimSpace(parts[len(parts)-1]) == "" {
		parts = parts[:len(parts)-1]
	}

	if len(parts) == 0 {
		return nil, false
	}

	users := make([]model.LocalUser, 0, len(parts))

	for _, part := range parts {
		user, err := ParseUser(strings.TrimSpace(part))
		if err != nil || !isBcryptHash(user.Password) {
			return nil, false
		}
		users = append(users, *user)
	}

	return users, true
}

// isBcryptHash reports whether password is a complete bcrypt hash. The
// length and alphabet are checked in addition to the prefix because
// bcrypt.Cost accepts any string with a well-formed prefix, and a split
// decision based on a partial hash could cut a credential in half.
func isBcryptHash(password string) bool {
	if len(password) != 60 {
		return false
	}

	if _, err := bcrypt.Cost([]byte(password)); err != nil {
		return false
	}

	for _, c := range password[7:] {
		if c != '.' && c != '/' && (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			return false
		}
	}

	return true
}

func GetUsers(usersCfg []string, usersPath string, userAttributes map[string]model.UserAttributes) (*[]model.LocalUser, error) {
	usersStr, err := GetStringList(usersCfg, usersPath)
	if err != nil {
		return nil, err
	}

	return ParseUsers(usersStr, userAttributes)
}

func ParseUser(userStr string) (*model.LocalUser, error) {
	if strings.Contains(userStr, "$$") {
		userStr = strings.ReplaceAll(userStr, "$$", "$")
	}

	parts := strings.SplitN(userStr, ":", 4)

	if len(parts) < 2 || len(parts) > 3 {
		return nil, errors.New("invalid user format")
	}

	for i, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			return nil, errors.New("invalid user format")
		}
		parts[i] = trimmed
	}

	user := model.LocalUser{
		Username: parts[0],
		Password: parts[1],
	}

	if len(parts) == 3 {
		user.TOTPSecret = parts[2]
	}

	return &user, nil
}

func CompileUserEmail(username string, domain string) string {
	_, err := mail.ParseAddress(username)

	if err != nil {
		return fmt.Sprintf("%s@%s", strings.ToLower(username), domain)
	}

	return username
}
