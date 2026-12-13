package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	jwtlib "github.com/golang-jwt/jwt/v5"
)

// The tests build a real core middleware and real signed tokens rather than
// injecting fake claims: the interesting behavior lives in how SlidingToken
// observes what the group-level auth middleware decided (claims present or
// not, 6401 abort), and only a live chain exercises that.
const slidingTestKey = "sliding-token-test-key-0123456789abcdef"

func newSlidingTestMW(t *testing.T, timeout, maxRefresh time.Duration) *jwt.GinJWTMiddleware {
	t.Helper()
	mw, err := jwt.New(&jwt.GinJWTMiddleware{
		Realm:         "test zone",
		Key:           []byte(slidingTestKey),
		Timeout:       timeout,
		MaxRefresh:    maxRefresh,
		TokenLookup:   "header: Authorization",
		TokenHeadName: "Bearer",
	})
	if err != nil {
		t.Fatalf("build jwt middleware: %v", err)
	}
	return mw
}

// signedToken mints a token the way core's TokenGenerator does: unix-second
// exp/orig_iat over the standard login claims shape (see handler.PayloadFunc).
func signedToken(t *testing.T, mw *jwt.GinJWTMiddleware, exp, origIat int64) string {
	t.Helper()
	token := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, jwtlib.MapClaims{
		"identity": float64(7),
		"nice":     "tester",
		"rolekey":  "admin",
		"exp":      exp,
		"orig_iat": origIat,
	})
	signed, err := token.SignedString(mw.Key)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

// slidingTestRouter mirrors InitMiddleware's shape: SlidingToken globally,
// core's auth middleware on the group.
func slidingTestRouter(mw *jwt.GinJWTMiddleware) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SlidingToken(mw))
	r.Group("/api").Use(mw.MiddlewareFunc()).GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": 200})
	})
	return r
}

func slidingGet(r *gin.Engine, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// parseNewToken validates the header token's signature and returns its claims.
func parseNewToken(t *testing.T, mw *jwt.GinJWTMiddleware, token string) jwtlib.MapClaims {
	t.Helper()
	parsed, err := jwtlib.Parse(token, func(t *jwtlib.Token) (interface{}, error) {
		return mw.Key, nil
	})
	if err != nil {
		t.Fatalf("New-Token does not parse: %v", err)
	}
	return parsed.Claims.(jwtlib.MapClaims)
}

func bodyCode(t *testing.T, w *httptest.ResponseRecorder) float64 {
	t.Helper()
	var body struct {
		Code float64 `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", w.Body.String(), err)
	}
	return body.Code
}

func TestSlidingTokenReissuesPastHalfLife(t *testing.T) {
	mw := newSlidingTestMW(t, 120*time.Second, 7*24*time.Hour)
	r := slidingTestRouter(mw)
	now := time.Now().Unix()

	w := slidingGet(r, signedToken(t, mw, now+30, now-3600)) // 30s left, half-life is 60s
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	newToken := w.Header().Get(NewTokenHeader)
	if newToken == "" {
		t.Fatal("no New-Token header past half-life")
	}

	claims := parseNewToken(t, mw, newToken)
	if got := claims["identity"]; got != float64(7) {
		t.Errorf("identity = %v, want 7 (claims must survive verbatim)", got)
	}
	if got, _ := claims["orig_iat"].(float64); got != float64(now-3600) {
		t.Errorf("orig_iat = %v, want %d (renewal must not move the cap)", got, now-3600)
	}
	newExp, ok := claims["exp"].(float64)
	if !ok || newExp < float64(now+119) || newExp > float64(now+121) {
		t.Errorf("exp = %v, want ~%d (now + full Timeout)", newExp, now+120)
	}
}

func TestSlidingTokenKeepsFreshTokenSilent(t *testing.T) {
	mw := newSlidingTestMW(t, 120*time.Second, 7*24*time.Hour)
	r := slidingTestRouter(mw)
	now := time.Now().Unix()

	w := slidingGet(r, signedToken(t, mw, now+120, now-10)) // full lifetime left
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if got := w.Header().Get(NewTokenHeader); got != "" {
		t.Errorf("New-Token = %q inside first half-life, want none", got)
	}
}

func TestSlidingTokenClampsRenewalAtLoginDeadline(t *testing.T) {
	mw := newSlidingTestMW(t, 2*time.Hour, 24*time.Hour)
	now := time.Now().Truncate(time.Second)
	mw.TimeFunc = func() time.Time { return now }
	r := slidingTestRouter(mw)
	issued := now.Add(-23 * time.Hour)
	w := slidingGet(r, signedToken(t, mw, now.Add(time.Minute).Unix(), issued.Unix()))
	token := w.Header().Get(NewTokenHeader)
	claims := parseNewToken(t, mw, token)
	if claims["exp"] != float64(issued.Add(24*time.Hour).Unix()) || claims["orig_iat"] != float64(issued.Unix()) {
		t.Fatalf("renewed claims did not preserve login deadline: %v", claims)
	}
	if got := slidingGet(r, token).Header().Get(NewTokenHeader); got != "" {
		t.Fatal("token at its absolute limit was renewed again")
	}
}

func TestLoginSessionExpiresOneDayFromSignIn(t *testing.T) {
	oldMode, oldJWT := config.ApplicationConfig.Mode, *config.JwtConfig
	t.Cleanup(func() { config.ApplicationConfig.Mode, *config.JwtConfig = oldMode, oldJWT })
	t.Setenv(JwtSecretEnv, slidingTestKey)
	config.JwtConfig.Timeout, config.JwtConfig.MaxRefresh = 86400, 86400
	for _, mode := range []string{"prod", "dev"} {
		t.Run(mode, func(t *testing.T) {
			config.ApplicationConfig.Mode = mode
			mw, err := AuthInit()
			if err != nil {
				t.Fatal(err)
			}
			login := time.Now().UTC().Truncate(time.Second)
			now := login
			mw.TimeFunc = func() time.Time { return now }
			r := slidingTestRouter(mw)
			token, expiry, err := mw.TokenGenerator(map[string]any{})
			if err != nil || !expiry.Equal(login.Add(24*time.Hour)) {
				t.Fatalf("login expiry = %v, err = %v", expiry, err)
			}
			// Older releases could sign a token with expiry beyond its login deadline.
			legacy := signedToken(t, mw, login.Add(48*time.Hour).Unix(), login.Unix())
			for _, age := range []time.Duration{0, 13 * time.Hour, 24*time.Hour - time.Second, 24 * time.Hour, 25 * time.Hour} {
				now = login.Add(age)
				for _, value := range []string{token, legacy} {
					w := slidingGet(r, value)
					want := float64(200)
					if age >= 24*time.Hour {
						want = 6401
					}
					if code := bodyCode(t, w); code != want {
						t.Errorf("at age %v, body code = %v, want %v", age, code, want)
					}
					if w.Header().Get(NewTokenHeader) != "" {
						t.Errorf("unexpected renewal at age %v", age)
					}
				}
			}
		})
	}
}

func TestSlidingTokenSkipsUnauthenticated(t *testing.T) {
	mw := newSlidingTestMW(t, 120*time.Second, 7*24*time.Hour)
	r := slidingTestRouter(mw)

	// No token: core answers 401 through the default Unauthorized; sliding
	// must stay silent on routes it cannot authenticate.
	w := slidingGet(r, "")
	if code := bodyCode(t, w); code != 401 {
		t.Fatalf("body code = %v, want 401", code)
	}
	if got := w.Header().Get(NewTokenHeader); got != "" {
		t.Errorf("New-Token = %q on unauthenticated request, want none", got)
	}
}

func TestSlidingTokenSkipsExpiredToken(t *testing.T) {
	mw := newSlidingTestMW(t, 120*time.Second, 7*24*time.Hour)
	r := slidingTestRouter(mw)
	now := time.Now().Unix()

	// Expired: golang-jwt v5 rejects it at parse time, so core answers with
	// the generic body code 401 (its explicit 6401 branch is only reachable
	// on the exp==now boundary) — either way the SPA's promptRelogin covers
	// both codes, and the sliding layer must neither re-sign nor disturb it.
	w := slidingGet(r, signedToken(t, mw, now-1, now-3600))
	if code := bodyCode(t, w); code != 401 {
		t.Fatalf("body code = %v, want 401", code)
	}
	if got := w.Header().Get(NewTokenHeader); got != "" {
		t.Errorf("New-Token = %q on expired token, want none", got)
	}
}
