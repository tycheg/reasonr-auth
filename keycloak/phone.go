package keycloak

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// The phone sign-in (plan 0035, §4.9, D5): a customer app's client signs
// in through the engine's phone provider, which Keycloak brokers to, and
// Keycloak never shows its pages:
//   - the identity provider phone: the engine at /auth/phone; Keycloak
//     authenticates to it with the realm's key (private_key_jwt) and checks
//     the engine's ID tokens by its JWKS;
//   - the first sign-in is silent: a new phone becomes a user (the phone is
//     its username), a known phone links to its user;
//   - the apps' browser flow: an earlier session, else straight to phone.

// IdentityProvider is a realm's identity provider.
type IdentityProvider struct {
	Alias                     string            `json:"alias"`
	DisplayName               string            `json:"displayName,omitempty"`
	ProviderID                string            `json:"providerId"`
	Enabled                   bool              `json:"enabled"`
	TrustEmail                bool              `json:"trustEmail"`
	StoreToken                bool              `json:"storeToken"`
	HideOnLogin               bool              `json:"hideOnLogin"`
	FirstBrokerLoginFlowAlias string            `json:"firstBrokerLoginFlowAlias"`
	Config                    map[string]string `json:"config"`
}

// IdentityProviderMapper maps the provider's claims to the user.
type IdentityProviderMapper struct {
	Name                   string            `json:"name"`
	IdentityProviderAlias  string            `json:"identityProviderAlias"`
	IdentityProviderMapper string            `json:"identityProviderMapper"`
	Config                 map[string]string `json:"config"`
}

// Flow is an authentication flow.
type Flow struct {
	ID          string      `json:"id,omitempty"`
	Alias       string      `json:"alias"`
	Description string      `json:"description,omitempty"`
	ProviderID  string      `json:"providerId"`
	TopLevel    bool        `json:"topLevel"`
	BuiltIn     bool        `json:"builtIn"`
	Executions  []Execution `json:"authenticationExecutions"`
}

// Execution is a step of a flow: an authenticator or a subflow.
type Execution struct {
	Authenticator       string `json:"authenticator,omitempty"`
	AuthenticatorConfig string `json:"authenticatorConfig,omitempty"`
	Requirement         string `json:"requirement"`
	Priority            int    `json:"priority"`
	AuthenticatorFlow   bool   `json:"authenticatorFlow"`
	FlowAlias           string `json:"flowAlias,omitempty"`
	UserSetupAllowed    bool   `json:"userSetupAllowed"`
}

// AuthenticatorConfig configures an authenticator of a flow.
type AuthenticatorConfig struct {
	Alias  string            `json:"alias"`
	Config map[string]string `json:"config"`
}

// The phone sign-in's names in a realm.
const (
	PhoneProvider   = "phone"
	phoneFirst      = "phone first sign-in"
	PhoneBrowser    = "phone browser"
	phoneRedirector = "phone redirector"
)

// flowID is the id of a flow of the realm: ids are unique in all of
// Keycloak, and a client names its flow by id.
func flowID(realm, alias string) string {
	h := sha256.Sum256([]byte("reasonr-auth/" + realm + "/" + alias))
	h[6], h[8] = h[6]&0x0f|0x50, h[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// phone adds the phone sign-in to the realm and gives the apps' clients its
// browser flow.
func phone(r *Realm, engine, internal string, apps []string) {
	r.IdentityProviders = append(r.IdentityProviders, IdentityProvider{
		Alias: PhoneProvider, DisplayName: "Phone", ProviderID: "oidc", Enabled: true, HideOnLogin: true,
		FirstBrokerLoginFlowAlias: phoneFirst,
		Config: map[string]string{
			"issuer":                    engine + "/auth/phone",
			"authorizationUrl":          engine + "/auth/phone/authorize",
			"tokenUrl":                  internal + "/auth/phone/token",
			"jwksUrl":                   internal + "/.well-known/jwks.json",
			"useJwksUrl":                "true",
			"validateSignature":         "true",
			"clientId":                  "keycloak",
			"clientAuthMethod":          "private_key_jwt",
			"clientAssertionSigningAlg": "RS256",
			"loginHint":                 "true",
			"disableUserInfo":           "true",
			"syncMode":                  "FORCE",
			"defaultScope":              "openid",
			"hideOnLoginPage":           "true",
		},
	})
	r.IdentityProviderMappers = append(r.IdentityProviderMappers,
		IdentityProviderMapper{Name: "username from the phone", IdentityProviderAlias: PhoneProvider, IdentityProviderMapper: "oidc-username-idp-mapper",
			Config: map[string]string{"syncMode": "IMPORT", "template": "${CLAIM.phone_number}"}},
		IdentityProviderMapper{Name: "phone number", IdentityProviderAlias: PhoneProvider, IdentityProviderMapper: "oidc-user-attribute-idp-mapper",
			Config: map[string]string{"syncMode": "FORCE", "claim": "phone_number", "user.attribute": "phone_number"}})
	r.AuthenticationFlows = append(r.AuthenticationFlows,
		// Keycloak's "automatically link existing first login flow": a new
		// phone makes a user; a taken username (the phone) is that user.
		Flow{ID: flowID(r.Realm, phoneFirst), Alias: phoneFirst, Description: "A verified phone: a new user, or the user with that phone",
			ProviderID: "basic-flow", TopLevel: true, Executions: []Execution{
				{Authenticator: "idp-create-user-if-unique", Requirement: "ALTERNATIVE", Priority: 10},
				{Authenticator: "idp-auto-link", Requirement: "ALTERNATIVE", Priority: 20},
			}},
		Flow{ID: flowID(r.Realm, PhoneBrowser), Alias: PhoneBrowser, Description: "A customer app: an earlier session, else the phone",
			ProviderID: "basic-flow", TopLevel: true, Executions: []Execution{
				{Authenticator: "auth-cookie", Requirement: "ALTERNATIVE", Priority: 10},
				{Authenticator: "identity-provider-redirector", AuthenticatorConfig: phoneRedirector, Requirement: "ALTERNATIVE", Priority: 20},
			}})
	r.AuthenticatorConfig = append(r.AuthenticatorConfig, AuthenticatorConfig{Alias: phoneRedirector,
		Config: map[string]string{"defaultProvider": PhoneProvider}})
	for i := range r.Clients {
		for _, app := range apps {
			if strings.EqualFold(r.Clients[i].ClientID, app) {
				r.Clients[i].FlowOverrides = map[string]string{"browser": flowID(r.Realm, PhoneBrowser)}
			}
		}
	}
}
