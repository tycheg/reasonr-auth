package identity

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Server is an integration service of Identity alone, by the engine's
// contract (RFC §18): POST /requests/Identity/{request} with the engine's
// JWT (ES256, checked by the engine's JWKS; aud Identity, the tenant and
// the request key). Keycloak's calls are quick: the request runs before
// the reply, so one that failed gets 502 and the engine's queue retries
// it; a repeat of a request that ran is not run again. An answer goes to
// the engine's API from role identity, in the background.
type Server struct {
	Service *Service
	// Engine is the engine's API address, as the service reaches it.
	Engine string
	// Token signs an answer to the engine in the tenant: a token with role
	// identity (a Keycloak service account), or the test scheme.
	Token func(ctx context.Context, tenant string) (string, error)
	Log   *slog.Logger

	once   sync.Once
	client *http.Client
	mu     sync.Mutex
	keys   map[string]*ecdsa.PublicKey
	seen   map[string]bool
}

// TestToken answers the engine in test mode (reasonrd dev): the test scheme with role identity.
func TestToken(_ context.Context, tenant string) (string, error) {
	return "Test role=identity, tenant=" + tenant, nil
}

// SecretToken answers the engine as an external system does (RFC §18):
// a short HS256 token for every tenant (tid "*") with role identity,
// signed with the secret the engine's jwt authentication shares
// (secret_env, tenant: { claim: tid, any: "*" }); the tenant goes in
// X-Reasonr-Tenant.
func SecretToken(secret []byte) func(context.Context, string) (string, error) {
	return func(context.Context, string) (string, error) {
		now := time.Now()
		h, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
		c, _ := json.Marshal(map[string]any{"tid": "*", "roles": []string{"identity"}, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()})
		signed := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c)
		mac := hmac.New(sha256.New, secret)
		mac.Write([]byte(signed))
		return "Bearer " + signed + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
	}
}

func (s *Server) init() {
	s.once.Do(func() {
		s.client = &http.Client{Timeout: 10 * time.Second}
		s.seen = map[string]bool{}
		if s.Log == nil {
			s.Log = slog.Default()
		}
	})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.init()
	request, ok := strings.CutPrefix(r.URL.Path, "/requests/Identity/")
	if r.Method != http.MethodPost || !ok {
		if r.URL.Path == "/healthz" {
			return
		}
		http.NotFound(w, r)
		return
	}
	tenant, key := r.Header.Get("X-Reasonr-Tenant"), r.Header.Get("Idempotency-Key")
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	claims, err := s.verify(r.Context(), token)
	if err == nil && (claims["tenant"] != tenant || claims["jti"] != key || key == "") {
		err = errors.New("the tenant and the key do not match the engine's token")
	}
	if err != nil {
		s.Log.Warn("an engine request is refused", "request", request, "err", err)
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	done := s.seen[key]
	s.mu.Unlock()
	if done {
		w.WriteHeader(http.StatusOK)
		return
	}
	a, err := s.Service.Handle(r.Context(), tenant, request, body)
	if err != nil {
		s.Log.Error("the request did not run", "request", request, "tenant", tenant, "err", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.mu.Lock()
	s.seen[key] = true
	s.mu.Unlock()
	s.Log.Info("the request ran", "request", request, "tenant", tenant)
	w.WriteHeader(http.StatusOK)
	if a != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if err := s.answer(ctx, tenant, a); err != nil {
				s.Log.Error("the answer is not delivered", "path", a.Path, "err", err)
			}
		}()
	}
}

// Answer sends a command to the model, from role identity; a fault is
// retried.
func (s *Server) Answer(ctx context.Context, tenant string, a *Answer) error {
	s.init()
	return s.answer(ctx, tenant, a)
}

// answer sends a command to the engine; a fault is retried.
func (s *Server) answer(ctx context.Context, tenant string, a *Answer) error {
	body, _ := json.Marshal(a.Args)
	for attempt := 1; ; attempt++ {
		auth, err := s.Token(ctx, tenant)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(s.Engine, "/")+a.Path, bytes.NewReader(body))
		if err != nil {
			return err
		}
		if !strings.Contains(auth, " ") {
			auth = "Bearer " + auth
		}
		req.Header.Set("Authorization", auth)
		req.Header.Set("X-Reasonr-Tenant", tenant)
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.client.Do(req)
		if err == nil {
			out, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			switch {
			case resp.StatusCode == http.StatusOK:
				return nil
			case resp.StatusCode < 500:
				return fmt.Errorf("the model refused the answer: HTTP %d %s", resp.StatusCode, out)
			}
			err = fmt.Errorf("HTTP %d %s", resp.StatusCode, out)
		}
		if attempt == 5 || ctx.Err() != nil {
			return err
		}
		time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
	}
}

// verify checks the engine's JWT: ES256 by the engine's JWKS, unexpired,
// for system Identity.
func (s *Server) verify(ctx context.Context, token string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("not a JWT")
	}
	var h struct{ Alg, Kid string }
	if err := segment(parts[0], &h); err != nil || h.Alg != "ES256" {
		return nil, errors.New("not the engine's ES256 token")
	}
	key, err := s.key(ctx, h.Kid)
	if err != nil {
		return nil, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return nil, errors.New("a malformed signature")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(key, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return nil, errors.New("a wrong signature")
	}
	var claims map[string]any
	if err := segment(parts[1], &claims); err != nil {
		return nil, err
	}
	if exp, _ := claims["exp"].(float64); time.Now().After(time.Unix(int64(exp), 0)) {
		return nil, errors.New("the token has expired")
	}
	if claims["aud"] != "Identity" {
		return nil, errors.New("the token is not for Identity")
	}
	return claims, nil
}

func segment(s string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// key is the engine's public key by kid; an unknown one rereads the JWKS.
func (s *Server) key(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.keys[kid]; k != nil {
		return k, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(s.Engine, "/")+"/.well-known/jwks.json", nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var set struct {
		Keys []struct{ Kty, Crv, Kid, X, Y string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return nil, fmt.Errorf("the engine's JWKS: %w", err)
	}
	s.keys = map[string]*ecdsa.PublicKey{}
	for _, j := range set.Keys {
		x, errX := base64.RawURLEncoding.DecodeString(j.X)
		y, errY := base64.RawURLEncoding.DecodeString(j.Y)
		if j.Kty != "EC" || j.Crv != "P-256" || errX != nil || errY != nil || len(x) > 32 || len(y) > 32 {
			continue
		}
		point := make([]byte, 65)
		point[0] = 4
		copy(point[33-len(x):33], x)
		copy(point[65-len(y):], y)
		if k, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point); err == nil {
			s.keys[j.Kid] = k
		}
	}
	if k := s.keys[kid]; k != nil {
		return k, nil
	}
	return nil, fmt.Errorf("no key %q in the engine's JWKS", kid)
}
