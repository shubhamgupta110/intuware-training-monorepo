package api

import (
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

const testPassword = "correct-password"

// hashTestPassword hashes with the minimum cost to keep the tests fast.
func hashTestPassword(testContext *testing.T, password string) string {
	testContext.Helper()

	passwordHash, hashingError := hashPassword(password, bcrypt.MinCost)

	if hashingError != nil {
		testContext.Fatalf("hashPassword: %v", hashingError)
	}

	return passwordHash
}

func TestHashPassword(testContext *testing.T) {
	// One above the minimum, to prove that the cost argument is used.
	const expectedCost = bcrypt.MinCost + 1

	passwordHash, hashingError := hashPassword(testPassword, expectedCost)

	if hashingError != nil {
		testContext.Fatalf("hashPassword: %v", hashingError)
	}

	if strings.Contains(passwordHash, testPassword) {
		testContext.Error("hash contains the plain password")
	}

	actualCost, costError := bcrypt.Cost([]byte(passwordHash))

	if costError != nil {
		testContext.Fatalf("not a bcrypt hash: %v", costError)
	}

	if actualCost != expectedCost {
		testContext.Errorf("cost = %d, want %d", actualCost, expectedCost)
	}

	if hashTestPassword(testContext, testPassword) == hashTestPassword(testContext, testPassword) {
		testContext.Error("hashing twice gave the same result, want different salts")
	}
}

func TestPasswordMatches(testContext *testing.T) {
	passwordHash := hashTestPassword(testContext, testPassword)

	testCases := []struct {
		name         string
		passwordHash string
		password     string
		expected     bool
	}{
		{"correct password", passwordHash, testPassword, true},
		{"wrong password", passwordHash, "wrong-password", false},
		{"different case", passwordHash, strings.ToUpper(testPassword), false},
		{"surrounding spaces", passwordHash, " " + testPassword + " ", false},
		{"empty password", passwordHash, "", false},
		{"malformed hash", "not-a-hash", testPassword, false},
		{"empty hash", "", testPassword, false},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			if actual := passwordMatches(testCase.passwordHash, testCase.password); actual != testCase.expected {
				testContext.Errorf("passwordMatches = %t, want %t", actual, testCase.expected)
			}
		})
	}
}

func TestValidatePassword(testContext *testing.T) {
	const tooShort = "password must be at least 8 characters"
	const tooLong = "password must be at most 72 bytes"

	testCases := []struct {
		name          string
		password      string
		expectedError string // empty means valid
	}{
		{"empty", "", tooShort},
		{"7 characters", strings.Repeat("a", 7), tooShort},
		{"8 characters", strings.Repeat("a", 8), ""},
		{"72 bytes", strings.Repeat("a", 72), ""},
		{"73 bytes", strings.Repeat("a", 73), tooLong},
		{"7 multi-byte characters", strings.Repeat("é", 7), tooShort},
		{"8 multi-byte characters", strings.Repeat("é", 8), ""},
		{"37 characters but 74 bytes", strings.Repeat("é", 37), tooLong},
		{"spaces count as characters", " abcdef ", ""},
	}

	for _, testCase := range testCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			actualError := ""

			if validationError := validatePassword(testCase.password); validationError != nil {
				actualError = validationError.Error()
			}

			// An exact match also proves the password is not in the message.
			if actualError != testCase.expectedError {
				testContext.Errorf("error = %q, want %q", actualError, testCase.expectedError)
			}
		})
	}
}

// TestLongestPasswordIsHashed checks that the longest password allowed by
// validatePassword is also accepted by bcrypt, and that every byte counts.
func TestLongestPasswordIsHashed(testContext *testing.T) {
	longestPassword := strings.Repeat("a", 72)
	passwordHash := hashTestPassword(testContext, longestPassword)

	if !passwordMatches(passwordHash, longestPassword) {
		testContext.Error("longest password does not match its own hash")
	}

	if passwordMatches(passwordHash, longestPassword[:71]+"b") {
		testContext.Error("a password with a different last byte matches")
	}

	// bcrypt ignores everything after 72 bytes when comparing.
	if passwordMatches(passwordHash, longestPassword+"extra") {
		testContext.Error("the longest password followed by extra text matches")
	}
}

func TestNormalizeEmail(testContext *testing.T) {
	const domain = "@example.com"

	longestEmail := strings.Repeat("a", 254-len(domain)) + domain

	validCases := []struct {
		name     string
		email    string
		expected string
	}{
		{"unchanged", "user@example.com", "user@example.com"},
		{"trimmed and lowercased", "  User@Example.COM\t", "user@example.com"},
		{"plus tag", "user+tag@example.com", "user+tag@example.com"},
		{"254 bytes", longestEmail, longestEmail},
	}

	for _, testCase := range validCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			actual, emailError := normalizeEmail(testCase.email)

			if emailError != nil {
				testContext.Fatalf("unexpected error: %v", emailError)
			}

			if actual != testCase.expected {
				testContext.Errorf("email = %q, want %q", actual, testCase.expected)
			}
		})
	}

	invalidCases := []struct {
		name  string
		email string
	}{
		{"empty", ""},
		{"blank", "   "},
		{"no at sign", "user.example.com"},
		{"no local part", "@example.com"},
		{"no domain", "user@"},
		{"space inside", "us er@example.com"},
		{"display name", "User <user@example.com>"},
		{"angle brackets", "<user@example.com>"},
		{"comment", "user@example.com (comment)"},
		{"two addresses", "a@example.com, b@example.com"},
		{"line break inside", "user@example.com\r\nx"},
		{"255 bytes", "a" + longestEmail},
	}

	for _, testCase := range invalidCases {
		testContext.Run(testCase.name, func(testContext *testing.T) {
			if actual, emailError := normalizeEmail(testCase.email); emailError == nil {
				testContext.Errorf("email accepted as %q, want an error", actual)
			}
		})
	}
}

func TestUserStore(testContext *testing.T) {
	userStore := NewUserStore()

	firstUser, created := userStore.Create("first@example.com", "first-hash", RoleUser)

	if !created {
		testContext.Fatal("first user was not created")
	}

	if firstUser.ID == "" {
		testContext.Error("user ID is empty")
	}

	expectedUser := User{ID: firstUser.ID, Email: "first@example.com", PasswordHash: "first-hash", Role: RoleUser}

	if firstUser != expectedUser {
		testContext.Error("created user does not have the given values")
	}

	secondUser, created := userStore.Create("second@example.com", "second-hash", RoleAdmin)

	if !created {
		testContext.Fatal("second user was not created")
	}

	if secondUser.ID == firstUser.ID {
		testContext.Error("two users have the same ID")
	}

	if secondUser.Role != RoleAdmin {
		testContext.Errorf("role = %q, want %q", secondUser.Role, RoleAdmin)
	}

	if _, created := userStore.Create("first@example.com", "other-hash", RoleAdmin); created {
		testContext.Error("duplicate email was accepted")
	}

	// Checked after the duplicate attempt, to prove it changed nothing.
	if actualUser, found := userStore.GetByID(firstUser.ID); !found || actualUser != expectedUser {
		testContext.Error("GetByID did not return the original user")
	}

	if actualUser, found := userStore.GetByEmail("first@example.com"); !found || actualUser != expectedUser {
		testContext.Error("GetByEmail did not return the original user")
	}

	if _, found := userStore.GetByID("unknown"); found {
		testContext.Error("GetByID found an unknown user")
	}

	if _, found := userStore.GetByEmail("unknown@example.com"); found {
		testContext.Error("GetByEmail found an unknown user")
	}
}

func TestUserStoreConcurrentDuplicateEmail(testContext *testing.T) {
	const workerCount = 50

	userStore := NewUserStore()

	var createdCount atomic.Int32
	var waitGroup sync.WaitGroup

	for range workerCount {
		waitGroup.Go(func() {
			if _, created := userStore.Create("same@example.com", "hash", RoleUser); created {
				createdCount.Add(1)
			}
		})
	}

	waitGroup.Wait()

	if createdCount.Load() != 1 {
		testContext.Errorf("%d users were created with one email, want 1", createdCount.Load())
	}
}

func TestUserJSONHasNoPassword(testContext *testing.T) {
	encodedUser, encodingError := json.Marshal(User{
		ID:           "user-id",
		Email:        "user@example.com",
		PasswordHash: "secret-hash",
		Role:         RoleUser,
	})

	if encodingError != nil {
		testContext.Fatalf("encoding failed: %v", encodingError)
	}

	const expectedJSON = `{"id":"user-id","email":"user@example.com","role":"user"}`

	if string(encodedUser) != expectedJSON {
		testContext.Errorf("JSON = %s, want %s", encodedUser, expectedJSON)
	}
}
