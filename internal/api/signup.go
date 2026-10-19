package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"math/bits"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// Registration is held back from scripts by a proof of work, a least time
// to fill the form in, a field people do not see, limits per address and
// network, and refusing throwaway mail addresses. Each is off in a zero
// SignupConfig.

// challengeTTL is how long a challenge can be registered with.
const challengeTTL = 20 * time.Minute

type challengeClaims struct {
	Nonce  string `json:"n"`
	Issued int64  `json:"t"`
	Bits   int    `json:"b"`
}

// signupKey signs challenges, so that the server keeps none of them: the
// same for every instance, kept with the site's settings.
func (s *Server) signupKey(ctx context.Context) ([]byte, error) {
	s.signupMu.Lock()
	defer s.signupMu.Unlock()
	if s.signupSecret == nil {
		secret, err := s.store.SecretSetting(ctx, "signup_secret")
		if err != nil {
			return nil, err
		}
		s.signupSecret = []byte(secret)
	}
	return s.signupSecret, nil
}

func (s *Server) challengeRequired(ctx context.Context) bool {
	limits := s.signupLimits(ctx)
	return limits.ProofBits > 0 || limits.MinFill > 0
}

func (s *Server) newChallenge(ctx context.Context) (string, error) {
	key, err := s.signupKey(ctx)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	claims, _ := json.Marshal(challengeClaims{Nonce: hex.EncodeToString(nonce), Issued: time.Now().UnixMilli(), Bits: s.signupLimits(ctx).ProofBits})
	payload := base64.RawURLEncoding.EncodeToString(claims)
	return payload + "." + base64.RawURLEncoding.EncodeToString(sign(key, payload)), nil
}

func sign(key []byte, payload string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

// leadingZeroBits counts the zero bits a hash starts with.
func leadingZeroBits(sum []byte) int {
	n := 0
	for _, b := range sum {
		if b != 0 {
			return n + bits.LeadingZeros8(b)
		}
		n += 8
	}
	return n
}

var errBadChallenge = newError(http.StatusUnprocessableEntity, "invalid_challenge", "the challenge is not one this server gave, or its solution is wrong")

// checkChallenge accepts a challenge this server signed, solved, neither
// too fresh nor too old, and not registered with already. It returns the
// key that marks it used once the registration succeeds.
func (s *Server) checkChallenge(ctx context.Context, challenge, solution string) (string, error) {
	if !s.challengeRequired(ctx) {
		return "", nil
	}
	if challenge == "" {
		return "", newError(http.StatusUnprocessableEntity, "challenge_required", "get a challenge from POST /api/v1/auth/challenge and send it with its solution")
	}
	payload, mac, ok := strings.Cut(challenge, ".")
	got, err := base64.RawURLEncoding.DecodeString(mac)
	if !ok || err != nil {
		return "", errBadChallenge
	}
	key, err := s.signupKey(ctx)
	if err != nil {
		return "", storeError(ctx, err, "site")
	}
	var claims challengeClaims
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if !hmac.Equal(got, sign(key, payload)) || err != nil || json.Unmarshal(raw, &claims) != nil {
		return "", errBadChallenge
	}
	age := time.Since(time.UnixMilli(claims.Issued))
	if age > challengeTTL {
		return "", newError(http.StatusUnprocessableEntity, "challenge_expired", "the challenge is more than 20 minutes old; get a new one")
	}
	if minFill := s.signupLimits(ctx).MinFill; age < minFill {
		return "", newError(http.StatusUnprocessableEntity, "too_fast",
			"registered "+strconv.Itoa(int(age.Seconds()))+"s after the challenge; wait at least "+minFill.String())
	}
	sum := sha256.Sum256([]byte(challenge + ":" + solution))
	if leadingZeroBits(sum[:]) < claims.Bits {
		return "", errBadChallenge
	}
	used := "signup:used:" + claims.Nonce
	if _, found, err := s.cache.Get(ctx, used); err != nil {
		slog.WarnContext(ctx, "signup: look up challenge", "err", err)
	} else if found {
		return "", errBadChallenge
	}
	return used, nil
}

// spendChallenge keeps a challenge from being registered with again.
func (s *Server) spendChallenge(ctx context.Context, used string) {
	if used == "" {
		return
	}
	if err := s.cache.Set(ctx, used, []byte{1}, challengeTTL); err != nil {
		slog.WarnContext(ctx, "signup: spend challenge", "err", err)
	}
}

// checkSignupRate limits registrations from the caller's address and its
// network.
func (s *Server) checkSignupRate(ctx context.Context) error {
	ip := net.ParseIP(requestIP(ctx))
	if ip == nil {
		return nil
	}
	full, network := 128, 64
	if ip.To4() != nil {
		full, network = 32, 24
	}
	now := time.Now()
	set := s.signupLimits(ctx)
	limits := []struct {
		bits  int
		since time.Time
		limit int
		what  string
	}{
		{full, now.Add(-time.Hour), set.PerIPHour, "from this address in the last hour"},
		{full, now.Add(-24 * time.Hour), set.PerIPDay, "from this address in the last day"},
		{network, now.Add(-24 * time.Hour), set.PerNetDay, "from this network in the last day"},
	}
	for _, l := range limits {
		if l.limit <= 0 {
			continue
		}
		n, err := s.store.SignupsSince(ctx, ip.String(), l.bits, l.since)
		if err != nil {
			return storeError(ctx, err, "user")
		}
		if n >= l.limit {
			return newError(http.StatusTooManyRequests, "signup_rate_limited", strconv.Itoa(n)+" accounts were registered "+l.what+"; try again later")
		}
	}
	return nil
}

//go:embed disposable_domains.txt
var disposableList string

var disposableDomains = sync.OnceValue(func() map[string]bool {
	domains := map[string]bool{}
	for line := range strings.Lines(disposableList) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			domains[line] = true
		}
	}
	return domains
})

// disposableEmail reports whether an address is at a throwaway mail
// service, or at a name under one.
func disposableEmail(email string) bool {
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return false
	}
	domain := strings.TrimSuffix(strings.ToLower(email[at+1:]), ".")
	for domain != "" {
		if disposableDomains()[domain] {
			return true
		}
		_, domain, _ = strings.Cut(domain, ".")
	}
	return false
}

// checkSignup runs the checks a registration passes before it is looked at
// further, and returns the challenge to spend if it succeeds.
func (s *Server) checkSignup(ctx context.Context, in *registerInput) (string, error) {
	if in.Body.Website != "" {
		return "", newError(http.StatusUnprocessableEntity, "registration_refused", "registration refused")
	}
	used, err := s.checkChallenge(ctx, in.Body.Challenge, in.Body.Solution)
	if err != nil {
		return "", err
	}
	if s.signupLimits(ctx).BlockDisposable && disposableEmail(in.Body.Email) {
		return "", newError(http.StatusUnprocessableEntity, "disposable_email", "addresses at throwaway mail services are not accepted")
	}
	return used, s.checkSignupRate(ctx)
}

type challengeOutput struct {
	Body struct {
		Challenge string    `json:"challenge" doc:"Send back as challenge when registering."`
		Bits      int       `json:"bits" doc:"Find a solution: a decimal number such that SHA-256 of challenge + \":\" + solution starts with this many zero bits. 0 needs none."`
		Wait      float64   `json:"wait_seconds" doc:"Registering with the challenge sooner than this many seconds from now is refused."`
		ExpiresAt time.Time `json:"expires_at"`
	}
}

func (s *Server) registerSignup(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "signup-challenge",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/challenge",
		Summary:     "Get a challenge to register with",
		Description: "Registering needs a challenge from here, solved: a proof of work that costs a person nothing and a script a lot of accounts. " +
			"Try solutions 0, 1, 2, … until SHA-256 of challenge + \":\" + solution (the number in decimal) starts with bits zero bits, " +
			"then send challenge and solution with the registration.",
		Tags: []string{"auth"},
	}, func(ctx context.Context, _ *struct{}) (*challengeOutput, error) {
		challenge, err := s.newChallenge(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "site")
		}
		out := &challengeOutput{}
		now := time.Now()
		limits := s.signupLimits(ctx)
		out.Body.Challenge, out.Body.Bits = challenge, limits.ProofBits
		out.Body.Wait, out.Body.ExpiresAt = limits.MinFill.Seconds(), now.Add(challengeTTL)
		return out, nil
	})
}
