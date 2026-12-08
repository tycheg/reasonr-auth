package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// People reads the people a tenant's apps sign in from the engine's
// sign-in portal (test mode or a demo tenant): the actors that sign in as
// an identity actor, each once. They become the realm's users with the
// same ids (Seed), so the demo data signs in through Keycloak too.
func People(ctx context.Context, engine, tenant string, client *http.Client) ([]Person, error) {
	if client == nil {
		client = http.DefaultClient
	}
	var page struct {
		Apps []struct {
			Actors []struct {
				Type, SignInAs string
				New            bool
			} `json:"actors"`
		} `json:"apps"`
	}
	base := strings.TrimSuffix(engine, "/") + "/app/_portal"
	if err := getJSON(ctx, client, base+"?"+url.Values{"tenant": {tenant}}.Encode(), &page); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Person
	for _, app := range page.Apps {
		for _, a := range app.Actors {
			if a.New || a.SignInAs == a.Type || seen[a.Type] {
				continue // the identity itself, or an actor that signs in as itself
			}
			seen[a.Type] = true
			after := ""
			for {
				var people struct {
					Items []Person `json:"items"`
					Next  *string  `json:"next"`
				}
				q := url.Values{"tenant": {tenant}, "type": {a.Type}, "limit": {"200"}, "after": {after}}
				if err := getJSON(ctx, client, base+"/actors?"+q.Encode(), &people); err != nil {
					return nil, err
				}
				out = append(out, people.Items...)
				if people.Next == nil {
					break
				}
				after = *people.Next
			}
		}
	}
	slices.SortStableFunc(out, func(x, y Person) int { return strings.Compare(x.ID, y.ID) })
	return slices.CompactFunc(out, func(x, y Person) bool { return x.ID == y.ID }), nil
}

// Person is a person of the engine's sign-in portal.
type Person struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

func getJSON(ctx context.Context, c *http.Client, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", u, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

var notName = regexp.MustCompile(`[^a-z0-9]+`)

// Seed makes the realm's users of the people: the same id, the password
// given, the phone or the email from the detail. The username is the
// phone or the email, else the name with the id's start: people with one
// name stay apart. Each static role gets a user of that name with it.
func Seed(people []Person, roles []string, password string) []User {
	var out []User
	taken := map[string]bool{}
	for _, p := range people {
		u := User{ID: p.ID, Enabled: true, Credentials: []Credential{{Type: "password", Value: password}}}
		u.FirstName, u.LastName, _ = strings.Cut(p.Label, " ")
		switch {
		case strings.Contains(p.Detail, "@"):
			u.Username, u.Email, u.EmailVerified = strings.ToLower(p.Detail), strings.ToLower(p.Detail), true
		case strings.HasPrefix(p.Detail, "+"):
			u.Username, u.Attributes = p.Detail, map[string][]string{"phone_number": {p.Detail}}
		default:
			u.Username = strings.Trim(notName.ReplaceAllString(strings.ToLower(p.Label), "."), ".")
			if u.Username == "" {
				u.Username = "user"
			}
			u.Username += "." + p.ID[:min(4, len(p.ID))]
		}
		if taken[u.Username] {
			u.Username += "." + p.ID[:min(8, len(p.ID))]
			u.Email = ""
		}
		taken[u.Username] = true
		out = append(out, u)
	}
	for _, r := range roles {
		if !taken[r] {
			out = append(out, User{Username: r, Enabled: true, FirstName: r, RealmRoles: []string{r},
				Credentials: []Credential{{Type: "password", Value: password}}})
		}
	}
	return out
}
