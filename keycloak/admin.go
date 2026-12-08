package keycloak

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Admin is Keycloak's Admin API, signed in as an administrator of the
// master realm (admin-cli).
type Admin struct {
	URL      string // Keycloak's address
	User     string
	Password string
	Client   *http.Client // nil — http.DefaultClient

	token string
}

func (k *Admin) client() *http.Client {
	if k.Client != nil {
		return k.Client
	}
	return http.DefaultClient
}

func (k *Admin) base() string { return strings.TrimSuffix(k.URL, "/") }

// signIn gets the administrator's token.
func (k *Admin) signIn(ctx context.Context) error {
	form := url.Values{"grant_type": {"password"}, "client_id": {"admin-cli"}, "username": {k.User}, "password": {k.Password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, k.base()+"/realms/master/protocol/openid-connect/token", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := k.client().Do(req)
	if err != nil {
		return fmt.Errorf("keycloak: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("keycloak: the administrator's sign-in: HTTP %d %s", resp.StatusCode, body)
	}
	var t struct {
		Access string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &t); err != nil {
		return err
	}
	k.token = t.Access
	return nil
}

// do calls the Admin API: a 2xx answer is decoded into out (if any).
func (k *Admin) do(ctx context.Context, method, path string, in, out any) (int, error) {
	if k.token == "" {
		if err := k.signIn(ctx); err != nil {
			return 0, err
		}
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, k.base()+"/admin/realms"+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+k.token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := k.client().Do(req)
	if err != nil {
		return 0, fmt.Errorf("keycloak: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return resp.StatusCode, fmt.Errorf("keycloak: %s %s: HTTP %d %s", method, path, resp.StatusCode, bytes.TrimSpace(data))
	}
	if out != nil && len(data) > 0 {
		return resp.StatusCode, json.Unmarshal(data, out)
	}
	return resp.StatusCode, nil
}

// Apply creates the realm, or brings an existing one to r: its settings,
// and its roles and clients overwritten by r's (partial import). Users
// and anything r does not name stay. Then the user profile (profile).
func (k *Admin) Apply(ctx context.Context, r *Realm) (created bool, err error) {
	code, err := k.do(ctx, http.MethodGet, "/"+url.PathEscape(r.Realm), nil, nil)
	switch {
	case code == http.StatusNotFound:
		if _, err = k.do(ctx, http.MethodPost, "", r, nil); err != nil {
			return false, err
		}
		created = true
	case err != nil:
		return false, err
	default:
		settings := *r
		settings.Roles, settings.Clients, settings.Users = nil, nil, nil
		if _, err := k.do(ctx, http.MethodPut, "/"+url.PathEscape(r.Realm), settings, nil); err != nil {
			return false, err
		}
		if _, err = k.do(ctx, http.MethodPost, "/"+url.PathEscape(r.Realm)+"/partialImport",
			map[string]any{"ifResourceExists": "OVERWRITE", "roles": r.Roles, "clients": r.Clients}, nil); err != nil {
			return false, err
		}
	}
	return created, k.profile(ctx, r.Realm)
}

// profile sets the realm's user profile: a person may have only a phone
// (riders and drivers sign in by it), so email and names are not required
// and Keycloak never stops a sign-in to ask for them; attributes the
// profile does not declare (phone_number) are kept, for administrators.
func (k *Admin) profile(ctx context.Context, realm string) error {
	var up map[string]any
	path := "/" + url.PathEscape(realm) + "/users/profile"
	if _, err := k.do(ctx, http.MethodGet, path, nil, &up); err != nil {
		return err
	}
	attrs, _ := up["attributes"].([]any)
	for _, a := range attrs {
		if m, ok := a.(map[string]any); ok && m["name"] != "username" {
			delete(m, "required")
		}
	}
	up["unmanagedAttributePolicy"] = "ADMIN_EDIT"
	_, err := k.do(ctx, http.MethodPut, path, up, nil)
	return err
}

// AddUsers adds users with their ids; users already there stay as they are.
func (k *Admin) AddUsers(ctx context.Context, realm string, users []User) (added int, err error) {
	var res struct {
		Added int `json:"added"`
	}
	_, err = k.do(ctx, http.MethodPost, "/"+url.PathEscape(realm)+"/partialImport",
		map[string]any{"ifResourceExists": "SKIP", "users": users}, &res)
	return res.Added, err
}

// Delete deletes a realm: an ephemeral tenant of a test.
func (k *Admin) Delete(ctx context.Context, realm string) error {
	code, err := k.do(ctx, http.MethodDelete, "/"+url.PathEscape(realm), nil, nil)
	if code == http.StatusNotFound {
		return nil
	}
	return err
}

// Clients lists the realm's client ids.
func (k *Admin) Clients(ctx context.Context, realm string) ([]string, error) {
	var cs []struct {
		ClientID string `json:"clientId"`
	}
	if _, err := k.do(ctx, http.MethodGet, "/"+url.PathEscape(realm)+"/clients", nil, &cs); err != nil {
		return nil, err
	}
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.ClientID
	}
	return out, nil
}
