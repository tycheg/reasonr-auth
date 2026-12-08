package keycloak_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"slices"
	"testing"

	"github.com/tycheg/reasonr-auth/keycloak"
	reasonr "github.com/tycheg/reasonr-compiler"
)

// admin is the Admin API of the Keycloak at REASONR_KEYCLOAK (the module's
// env/compose.yaml); the test is skipped without it. The administrator is
// admin, the password KEYCLOAK_ADMIN_PASSWORD (admin by default).
func admin(t *testing.T) *keycloak.Admin {
	url := os.Getenv("REASONR_KEYCLOAK")
	if url == "" {
		t.Skip("REASONR_KEYCLOAK is not set: no Keycloak to test against")
	}
	pw := os.Getenv("KEYCLOAK_ADMIN_PASSWORD")
	if pw == "" {
		pw = "admin"
	}
	return &keycloak.Admin{URL: url, User: "admin", Password: pw}
}

// ephemeral is a realm of a test, as an ephemeral tenant has: deleted after.
func ephemeral(t *testing.T, k *keycloak.Admin) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "t" + hex.EncodeToString(b)
	t.Cleanup(func() { _ = k.Delete(context.Background(), name) })
	return name
}

// TestApply: a realm is created from the model, applied again without
// change, and its users are added once, with their ids.
func TestApply(t *testing.T) {
	k := admin(t)
	ctx := context.Background()
	m, err := reasonr.Build("../src", reasonr.Options{})
	if err != nil {
		t.Fatal(err)
	}
	realm := ephemeral(t, k)
	r := keycloak.Generate(m, keycloak.Options{Tenant: realm, Engine: "http://localhost:8080"})
	if created, err := k.Apply(ctx, r); err != nil || !created {
		t.Fatalf("create: %v %v", created, err)
	}
	if created, err := k.Apply(ctx, r); err != nil || created {
		t.Fatalf("again: %v %v", created, err)
	}
	clients, err := k.Clients(ctx, realm)
	if err != nil || !slices.Contains(clients, "Account") {
		t.Fatalf("the clients: %v %v", clients, err)
	}
	users := keycloak.Seed([]keycloak.Person{{ID: "0f7a3c52-1d2e-4c1b-9a77-3c9d6b0e4a10", Label: "Emma Moore", Detail: "+15125550101"}},
		keycloak.PeopleRoles(m.Schema()), "demo")
	if added, err := k.AddUsers(ctx, realm, users); err != nil || added != 2 {
		t.Fatalf("users: %d %v", added, err)
	}
	if added, err := k.AddUsers(ctx, realm, users); err != nil || added != 0 {
		t.Fatalf("users again: %d %v", added, err)
	}
}
