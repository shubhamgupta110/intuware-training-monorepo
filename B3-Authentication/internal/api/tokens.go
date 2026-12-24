package api

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Token types, stored in the "type" claim. They stop a refresh token from
// being used as an access token, and the other way around.
const (
	tokenTypeAccess  = "access"
	tokenTypeRefresh = "refresh"
)

var (
	// errTokenExpired means a genuine token of the right type is too old.
	errTokenExpired = errors.New("token has expired")

	// errTokenInvalid covers every other reason to reject a token.
	errTokenInvalid = errors.New("token is invalid")
)

// TokenPair is the response body for a successful login or refresh.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"` // access token lifetime in seconds
}

// tokenClaims is the content of a token. A JWT is signed but not encrypted,
// so anyone holding it can read it. Never add private data here.
type tokenClaims struct {
	Type string `json:"type"`
	jwt.RegisteredClaims
}

// activeRefreshToken describes a refresh token that has not been used yet.
type activeRefreshToken struct {
	userID    string
	expiresAt time.Time
}

// TokenService issues and verifies tokens. It keeps an in-memory record of
// unused refresh tokens, so each one can be used only once.
type TokenService struct {
	secret               []byte
	accessTokenLifetime  time.Duration
	refreshTokenLifetime time.Duration

	mutex               sync.Mutex
	activeRefreshTokens map[string]activeRefreshToken // by token ID
}

// NewTokenService returns a service with no active refresh tokens.
func NewTokenService(config Config) *TokenService {
	return &TokenService{
		secret:               config.JWTSecret,
		accessTokenLifetime:  config.AccessTokenLifetime,
		refreshTokenLifetime: config.RefreshTokenLifetime,
		activeRefreshTokens:  make(map[string]activeRefreshToken),
	}
}

// issueTokenPair creates an access token and a refresh token for a user.
// It is the only way to create a refresh token, and it always records the
// token as active before returning it.
func (tokenService *TokenService) issueTokenPair(userID string) (TokenPair, error) {
	issuedAt := time.Now()

	accessToken, _, accessError := tokenService.signToken(userID, tokenTypeAccess, issuedAt, tokenService.accessTokenLifetime)

	if accessError != nil {
		return TokenPair{}, accessError
	}

	refreshToken, refreshClaims, refreshError := tokenService.signToken(userID, tokenTypeRefresh, issuedAt, tokenService.refreshTokenLifetime)

	if refreshError != nil {
		return TokenPair{}, refreshError
	}

	tokenService.recordRefreshToken(refreshClaims, issuedAt)

	return TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int(tokenService.accessTokenLifetime.Seconds()),
	}, nil
}

// verifyAccessToken returns the ID of the user the access token belongs to.
func (tokenService *TokenService) verifyAccessToken(tokenString string) (string, error) {
	claims, tokenError := tokenService.verifyToken(tokenString, tokenTypeAccess)

	if tokenError != nil {
		return "", tokenError
	}

	return claims.Subject, nil
}

// consumeRefreshToken uses up a refresh token and returns its user ID.
// Any later use of the same token fails with errTokenInvalid.
func (tokenService *TokenService) consumeRefreshToken(tokenString string) (string, error) {
	claims, tokenError := tokenService.verifyToken(tokenString, tokenTypeRefresh)

	if tokenError != nil {
		return "", tokenError
	}

	// The lookup and the removal must happen under one lock. Otherwise two
	// simultaneous requests could both find the token before it is removed.
	tokenService.mutex.Lock()
	defer tokenService.mutex.Unlock()

	activeToken, isActive := tokenService.activeRefreshTokens[claims.ID]

	if !isActive {
		return "", errTokenInvalid
	}

	delete(tokenService.activeRefreshTokens, claims.ID)

	return activeToken.userID, nil
}

// signToken creates one signed token and returns it with its claims.
func (tokenService *TokenService) signToken(userID, tokenType string, issuedAt time.Time, lifetime time.Duration) (string, tokenClaims, error) {
	claims := tokenClaims{
		Type: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ID:        rand.Text(),
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(issuedAt.Add(lifetime)),
		},
	}

	tokenString, signingError := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(tokenService.secret)

	if signingError != nil {
		return "", tokenClaims{}, fmt.Errorf("sign %s token: %w", tokenType, signingError)
	}

	return tokenString, claims, nil
}

// recordRefreshToken marks a refresh token as active. It also removes
// expired records, so the map does not grow forever.
func (tokenService *TokenService) recordRefreshToken(claims tokenClaims, currentTime time.Time) {
	tokenService.mutex.Lock()
	defer tokenService.mutex.Unlock()

	for tokenID, activeToken := range tokenService.activeRefreshTokens {
		if !currentTime.Before(activeToken.expiresAt) {
			delete(tokenService.activeRefreshTokens, tokenID)
		}
	}

	tokenService.activeRefreshTokens[claims.ID] = activeRefreshToken{
		userID:    claims.Subject,
		expiresAt: claims.ExpiresAt.Time,
	}
}

// verifyToken checks the signature, algorithm, expiry, type and user ID.
// It returns only errTokenExpired or errTokenInvalid, never library errors.
func (tokenService *TokenService) verifyToken(tokenString, expectedType string) (tokenClaims, error) {
	var claims tokenClaims

	// Allowing only HS256 blocks tokens that name another algorithm or "none".
	_, parsingError := jwt.ParseWithClaims(
		tokenString,
		&claims,
		func(*jwt.Token) (any, error) { return tokenService.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)

	// The library checks the signature before the expiry, so an expired
	// token that reaches the checks below is known to be genuine.
	isExpired := errors.Is(parsingError, jwt.ErrTokenExpired)

	if parsingError != nil && !isExpired {
		return tokenClaims{}, errTokenInvalid
	}

	if claims.Type != expectedType || claims.Subject == "" {
		return tokenClaims{}, errTokenInvalid
	}

	if isExpired {
		return tokenClaims{}, errTokenExpired
	}

	return claims, nil
}
