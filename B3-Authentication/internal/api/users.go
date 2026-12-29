package api

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// User roles.
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

const (
	maxEmailLength    = 254 // bytes
	minPasswordLength = 8   // characters
	maxPasswordLength = 72  // bytes; bcrypt cannot use more
)

// User is a registered account. The password itself is never stored,
// and the hash is excluded from JSON so it cannot reach a response.
type User struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
}

// normalizeEmail validates an email address and returns it trimmed and
// in lower case, so that one address cannot be registered twice.
func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	if email == "" {
		return "", errors.New("email is required")
	}

	if len(email) > maxEmailLength {
		return "", fmt.Errorf("email must be at most %d bytes", maxEmailLength)
	}

	// ParseAddress also accepts forms such as "Name <user@example.com>".
	// Comparing its result with the input allows only a bare address.
	parsedAddress, parsingError := mail.ParseAddress(email)

	if parsingError != nil || parsedAddress.Address != email {
		return "", errors.New("email must be a valid email address")
	}

	return email, nil
}

// validatePassword checks the password length. The password is not trimmed
// or changed, and it is never included in the error.
func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordLength {
		return fmt.Errorf("password must be at least %d characters", minPasswordLength)
	}

	if len(password) > maxPasswordLength {
		return fmt.Errorf("password must be at most %d bytes", maxPasswordLength)
	}

	return nil
}

// hashPassword returns the salted bcrypt hash of a password.
func hashPassword(password string, bcryptCost int) (string, error) {
	passwordHash, hashingError := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)

	if hashingError != nil {
		return "", fmt.Errorf("hash password: %w", hashingError)
	}

	return string(passwordHash), nil
}

// passwordMatches reports whether the password belongs to the bcrypt hash.
// The length check is needed because bcrypt ignores everything after 72
// bytes when comparing, so a correct password plus extra text would match.
func passwordMatches(passwordHash, password string) bool {
	return len(password) <= maxPasswordLength &&
		bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) == nil
}

// UserStore is an in-memory, concurrency-safe store of users.
// It stores User values (not pointers), so everything it returns is a copy.
// Emails are assumed to be normalized by the caller.
type UserStore struct {
	mutex         sync.RWMutex
	users         map[string]User   // by user ID
	userIDByEmail map[string]string // enforces unique emails
}

// NewUserStore returns an empty store.
func NewUserStore() *UserStore {
	return &UserStore{
		users:         make(map[string]User),
		userIDByEmail: make(map[string]string),
	}
}

// Create adds a new user and returns it with its assigned ID.
// It reports false if the email is already taken.
//
// IDs are random instead of counting up. The store is emptied on restart,
// so with a counter an old token could match a different, newer user.
func (userStore *UserStore) Create(email, passwordHash, role string) (User, bool) {
	userStore.mutex.Lock()
	defer userStore.mutex.Unlock()

	if _, emailTaken := userStore.userIDByEmail[email]; emailTaken {
		return User{}, false
	}

	user := User{
		ID:           rand.Text(),
		Email:        email,
		PasswordHash: passwordHash,
		Role:         role,
	}

	userStore.users[user.ID] = user
	userStore.userIDByEmail[email] = user.ID

	return user, true
}

// List returns all users ordered by email.
func (userStore *UserStore) List() []User {
	userStore.mutex.RLock()

	users := make([]User, 0, len(userStore.users))

	for _, user := range userStore.users {
		users = append(users, user)
	}

	userStore.mutex.RUnlock()

	sort.Slice(users, func(firstUserIndex, secondUserIndex int) bool {
		return users[firstUserIndex].Email < users[secondUserIndex].Email
	})

	return users
}

// GetByID returns the user with the given ID, if it exists.
func (userStore *UserStore) GetByID(userID string) (User, bool) {
	userStore.mutex.RLock()
	defer userStore.mutex.RUnlock()

	user, userExists := userStore.users[userID]

	return user, userExists
}

// GetByEmail returns the user with the given normalized email, if it exists.
func (userStore *UserStore) GetByEmail(email string) (User, bool) {
	userStore.mutex.RLock()
	defer userStore.mutex.RUnlock()

	// An unknown email gives an empty ID, which no user has.
	user, userExists := userStore.users[userStore.userIDByEmail[email]]

	return user, userExists
}
