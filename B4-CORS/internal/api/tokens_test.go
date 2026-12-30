package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testUserID = "test-user-id"

// testJWTSecret is a fake value used only in tests.
var testJWTSecret = []byte(strings.Repeat("t", minJWTSecretLength))

func tokenTestConfig() Config {
	return Config{
		JWTSecret:            testJWTSecret,
		AccessTokenLifetime:  15 * time.Minute,
		RefreshTokenLifetime: 7 * 24 * time.Hour,
	}
}

func issueTestTokenPair(testContext *testing.T, tokenService *TokenService, userID string) TokenPair {
	testContext.Helper()

	tokenPair, issueError := tokenService.issueTokenPair(userID)

	if issueError != nil {
		testContext.Fatalf("issueTokenPair: %v", issueError)
	}

	return tokenPair
}

// readClaims decodes the claims of a token without verifying it.
func readClaims(testContext *testing.T, tokenString string) jwt.MapClaims {
	testContext.Helper()

	claims := jwt.MapClaims{}

	if _, _, parsingError := jwt.NewParser().ParseUnverified(tokenString, claims); parsingError != nil {
		testContext.Fatalf("token cannot be decoded: %v", parsingError)
	}

	return claims
}

// signClaims builds a token from any claims, algorithm and key.
func signClaims(testContext *testing.T, claims jwt.MapClaims, signingMethod jwt.SigningMethod, signingKey any) string {
	testContext.Helper()

	tokenString, signingError := jwt.NewWithClaims(signingMethod, claims).SignedString(signingKey)

	if signingError != nil {
		testContext.Fatalf("signing failed: %v", signingError)
	}

	return tokenString
}

// checkTokenError checks that a token was rejected with the expected error.
func checkTokenError(testContext *testing.T, userID string, actualError, expectedError error) {
	testContext.Helper()

	if !errors.Is(actualError, expectedError) {
		testContext.Errorf("error = %v, want %v", actualError, expectedError)
	}

	if userID != "" {
		testContext.Error("a rejected token returned a user ID")
	}
}

func TestIssueTokenPair(testContext *testing.T) {
	config := tokenTestConfig()
	tokenService := NewTokenService(config)

	timeBefore := time.Now()
	tokenPair := issueTestTokenPair(testContext, tokenService, testUserID)
	timeAfter := time.Now()

	if tokenPair.TokenType != "Bearer" {
		testContext.Errorf("token type = %q, want Bearer", tokenPair.TokenType)
	}

	if tokenPair.ExpiresIn != 900 {
		testContext.Errorf("expires_in = %d, want 900", tokenPair.ExpiresIn)
	}

	testCases := []struct {
		name         string
		tokenString  string
		expectedType string
		lifetime     time.Duration
	}{
		{"access", tokenPair.AccessToken, "access", config.AccessTokenLifetime},
		{"refresh", tokenPair.RefreshToken, "refresh", config.RefreshTokenLifetime},
	}

	seenTokenIDs := make(map[any]bool)

	for _, testCase := range testCases {
		claims := readClaims(testContext, testCase.tokenString)

		if claims["sub"] != testUserID || claims["type"] != testCase.expectedType {
			testContext.Errorf("%s token: sub = %v, type = %v", testCase.name, claims["sub"], claims["type"])
		}

		if claims["jti"] == nil || claims["jti"] == "" || seenTokenIDs[claims["jti"]] {
			testContext.Errorf("%s token: ID is missing or not unique", testCase.name)
		}

		seenTokenIDs[claims["jti"]] = true

		expiresAt, claimError := claims.GetExpirationTime()

		if claimError != nil || expiresAt == nil {
			testContext.Fatalf("%s token has no expiry", testCase.name)
		}

		// Token times have whole-second precision, so allow one second.
		earliest := timeBefore.Add(testCase.lifetime - time.Second)
		latest := timeAfter.Add(testCase.lifetime + time.Second)

		if expiresAt.Before(earliest) || expiresAt.After(latest) {
			testContext.Errorf("%s token expires at %v, want about %v", testCase.name, expiresAt, timeBefore.Add(testCase.lifetime))
		}

		// Anyone holding a JWT can read it, so only these claims are allowed.
		for claimName := range claims {
			if !strings.Contains(" sub type jti iat exp ", " "+claimName+" ") {
				testContext.Errorf("%s token has unexpected claim %q", testCase.name, claimName)
			}
		}
	}

	if userID, tokenError := tokenService.verifyAccessToken(tokenPair.AccessToken); tokenError != nil || userID != testUserID {
		testContext.Errorf("verifyAccessToken = %q, %v", userID, tokenError)
	}

	if userID, tokenError := tokenService.consumeRefreshToken(tokenPair.RefreshToken); tokenError != nil || userID != testUserID {
		testContext.Errorf("consumeRefreshToken = %q, %v", userID, tokenError)
	}
}

func TestTokenPairJSON(testContext *testing.T) {
	encodedPair, encodingError := json.Marshal(TokenPair{
		AccessToken:  "a",
		RefreshToken: "r",
		TokenType:    "Bearer",
		ExpiresIn:    900,
	})

	if encodingError != nil {
		testContext.Fatalf("encoding failed: %v", encodingError)
	}

	const expectedJSON = `{"access_token":"a","refresh_token":"r","token_type":"Bearer","expires_in":900}`

	if string(encodedPair) != expectedJSON {
		testContext.Errorf("JSON = %s, want %s", encodedPair, expectedJSON)
	}
}

func TestTokenTypesAreNotInterchangeable(testContext *testing.T) {
	tokenService := NewTokenService(tokenTestConfig())
	tokenPair := issueTestTokenPair(testContext, tokenService, testUserID)

	userID, tokenError := tokenService.verifyAccessToken(tokenPair.RefreshToken)
	checkTokenError(testContext, userID, tokenError, errTokenInvalid)

	userID, tokenError = tokenService.consumeRefreshToken(tokenPair.AccessToken)
	checkTokenError(testContext, userID, tokenError, errTokenInvalid)
}

func TestInvalidTokensAreRejected(testContext *testing.T) {
	tokenService := NewTokenService(tokenTestConfig())
	tokenPair := issueTestTokenPair(testContext, tokenService, testUserID)

	tokenKinds := []struct {
		name        string
		tokenString string
		check       func(string) (string, error)
	}{
		{"access", tokenPair.AccessToken, tokenService.verifyAccessToken},
		{"refresh", tokenPair.RefreshToken, tokenService.consumeRefreshToken},
	}

	for _, tokenKind := range tokenKinds {
		// The forged tokens reuse the claims of a real token. For refresh
		// tokens the ID is therefore on record, so each one is rejected
		// because of its defect and not because its ID is unknown.
		realClaims := readClaims(testContext, tokenKind.tokenString)

		changedClaims := func(claimName string, value any) jwt.MapClaims {
			claims := maps.Clone(realClaims)

			if value == nil {
				delete(claims, claimName)
			} else {
				claims[claimName] = value
			}

			return claims
		}

		// Swap the payload but keep the original signature.
		tamperedPayload, encodingError := json.Marshal(changedClaims("sub", "other-user"))

		if encodingError != nil {
			testContext.Fatalf("encoding failed: %v", encodingError)
		}

		tokenParts := strings.Split(tokenKind.tokenString, ".")
		tokenParts[1] = base64.RawURLEncoding.EncodeToString(tamperedPayload)
		tamperedToken := strings.Join(tokenParts, ".")

		wrongSecret := []byte(strings.Repeat("x", minJWTSecretLength))

		testCases := []struct {
			name        string
			tokenString string
		}{
			{"empty", ""},
			{"malformed", "not-a-token"},
			{"tampered payload", tamperedToken},
			{"wrong secret", signClaims(testContext, realClaims, jwt.SigningMethodHS256, wrongSecret)},
			{"algorithm none", signClaims(testContext, realClaims, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType)},
			{"algorithm HS384", signClaims(testContext, realClaims, jwt.SigningMethodHS384, testJWTSecret)},
			{"missing expiry", signClaims(testContext, changedClaims("exp", nil), jwt.SigningMethodHS256, testJWTSecret)},
			{"missing user ID", signClaims(testContext, changedClaims("sub", nil), jwt.SigningMethodHS256, testJWTSecret)},
			{"missing type", signClaims(testContext, changedClaims("type", nil), jwt.SigningMethodHS256, testJWTSecret)},
		}

		for _, testCase := range testCases {
			testContext.Run(tokenKind.name+" "+testCase.name, func(testContext *testing.T) {
				userID, tokenError := tokenKind.check(testCase.tokenString)
				checkTokenError(testContext, userID, tokenError, errTokenInvalid)
			})
		}

		// Control: the same claims with the right algorithm and secret are
		// accepted. This proves the forged tokens failed only because of their
		// defects, and that they did not use up the real refresh token.
		testContext.Run(tokenKind.name+" control", func(testContext *testing.T) {
			validToken := signClaims(testContext, realClaims, jwt.SigningMethodHS256, testJWTSecret)

			if userID, tokenError := tokenKind.check(validToken); tokenError != nil || userID != testUserID {
				testContext.Errorf("valid token = %q, %v", userID, tokenError)
			}
		})
	}
}

func TestExpiredTokens(testContext *testing.T) {
	config := tokenTestConfig()
	config.AccessTokenLifetime = -time.Minute
	config.RefreshTokenLifetime = -time.Minute

	tokenService := NewTokenService(config)
	tokenPair := issueTestTokenPair(testContext, tokenService, testUserID)

	userID, tokenError := tokenService.verifyAccessToken(tokenPair.AccessToken)
	checkTokenError(testContext, userID, tokenError, errTokenExpired)

	userID, tokenError = tokenService.consumeRefreshToken(tokenPair.RefreshToken)
	checkTokenError(testContext, userID, tokenError, errTokenExpired)

	// Only a correctly signed token of the right type may be called expired.
	userID, tokenError = tokenService.verifyAccessToken(tokenPair.RefreshToken)
	checkTokenError(testContext, userID, tokenError, errTokenInvalid)

	wrongSecret := []byte(strings.Repeat("x", minJWTSecretLength))
	forgedToken := signClaims(testContext, readClaims(testContext, tokenPair.AccessToken), jwt.SigningMethodHS256, wrongSecret)

	userID, tokenError = tokenService.verifyAccessToken(forgedToken)
	checkTokenError(testContext, userID, tokenError, errTokenInvalid)
}

func TestRefreshTokenWorksOnce(testContext *testing.T) {
	tokenService := NewTokenService(tokenTestConfig())

	firstPair := issueTestTokenPair(testContext, tokenService, testUserID)
	secondPair := issueTestTokenPair(testContext, tokenService, testUserID)

	if userID, tokenError := tokenService.consumeRefreshToken(firstPair.RefreshToken); tokenError != nil || userID != testUserID {
		testContext.Fatalf("first use = %q, %v", userID, tokenError)
	}

	userID, tokenError := tokenService.consumeRefreshToken(firstPair.RefreshToken)
	checkTokenError(testContext, userID, tokenError, errTokenInvalid)

	// The same user's other refresh token still works.
	if userID, tokenError := tokenService.consumeRefreshToken(secondPair.RefreshToken); tokenError != nil || userID != testUserID {
		testContext.Errorf("other token = %q, %v", userID, tokenError)
	}
}

func TestUnrecordedRefreshTokenIsRejected(testContext *testing.T) {
	// Two services with the same secret stand in for a server restart:
	// the signature is valid, but the record of active tokens is empty.
	tokenPair := issueTestTokenPair(testContext, NewTokenService(tokenTestConfig()), testUserID)
	restartedService := NewTokenService(tokenTestConfig())

	userID, tokenError := restartedService.consumeRefreshToken(tokenPair.RefreshToken)
	checkTokenError(testContext, userID, tokenError, errTokenInvalid)
}

func TestConcurrentRefreshTokenUse(testContext *testing.T) {
	const workerCount = 50

	tokenService := NewTokenService(tokenTestConfig())
	tokenPair := issueTestTokenPair(testContext, tokenService, testUserID)

	var successCount, invalidCount atomic.Int32
	var waitGroup sync.WaitGroup

	startSignal := make(chan struct{})

	for range workerCount {
		waitGroup.Go(func() {
			<-startSignal // release all workers together

			_, tokenError := tokenService.consumeRefreshToken(tokenPair.RefreshToken)

			if tokenError == nil {
				successCount.Add(1)
			} else if errors.Is(tokenError, errTokenInvalid) {
				invalidCount.Add(1)
			}
		})
	}

	close(startSignal)
	waitGroup.Wait()

	if successCount.Load() != 1 || invalidCount.Load() != workerCount-1 {
		testContext.Errorf(
			"%d successes and %d invalid, want 1 and %d",
			successCount.Load(),
			invalidCount.Load(),
			workerCount-1,
		)
	}
}

func TestExpiredRefreshTokensArePruned(testContext *testing.T) {
	tokenService := NewTokenService(tokenTestConfig())
	activePair := issueTestTokenPair(testContext, tokenService, testUserID)

	// Record one token that is already expired.
	tokenService.refreshTokenLifetime = -time.Minute
	expiredPair := issueTestTokenPair(testContext, tokenService, testUserID)
	expiredTokenID := readClaims(testContext, expiredPair.RefreshToken)["jti"].(string)

	if _, recorded := tokenService.activeRefreshTokens[expiredTokenID]; !recorded {
		testContext.Fatal("the refresh token was not recorded")
	}

	tokenService.refreshTokenLifetime = tokenTestConfig().RefreshTokenLifetime
	issueTestTokenPair(testContext, tokenService, testUserID)

	if _, recorded := tokenService.activeRefreshTokens[expiredTokenID]; recorded {
		testContext.Error("the expired refresh token is still recorded")
	}

	if recordCount := len(tokenService.activeRefreshTokens); recordCount != 2 {
		testContext.Errorf("%d tokens on record, want 2", recordCount)
	}

	if _, tokenError := tokenService.consumeRefreshToken(activePair.RefreshToken); tokenError != nil {
		testContext.Errorf("an active refresh token was removed: %v", tokenError)
	}
}
