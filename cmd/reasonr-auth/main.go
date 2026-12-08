// Command reasonr-auth is the authentication module's tool (plan 0035):
//
//	reasonr-auth realm [--engine URL] [--internal URL] [--tenant T] [--check file] [dir]
//	    print the tenant's Keycloak realm made from the model in dir (src by
//	    default); --check compares it with a file and fails on a difference
//	reasonr-auth apply --keycloak URL [--admin user] [--engine URL] [--internal URL] [--tenant T] [dir]
//	    create the realm in Keycloak, or bring it to the model
//	reasonr-auth seed --keycloak URL [--admin user] --engine URL [--tenant T] [--password P] [dir]
//	    add the people of the engine's sign-in portal (test mode or a demo
//	    tenant) as the realm's users with the same ids and one password
//
// The administrator's password is in KEYCLOAK_ADMIN_PASSWORD.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/tycheg/reasonr-auth/keycloak"
	reasonr "github.com/tycheg/reasonr-compiler"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	engine := fs.String("engine", "http://localhost:8080", "the engine's address as browsers see it")
	internal := fs.String("internal", "", "the engine's address as Keycloak reaches it; --engine by default")
	tenant := fs.String("tenant", "default", "the tenant: the realm's name")
	title := fs.String("title", "", "the realm's display name")
	check := fs.String("check", "", "realm: compare with this file")
	kc := fs.String("keycloak", "", "Keycloak's address")
	admin := fs.String("admin", "admin", "Keycloak's administrator (master realm); the password in KEYCLOAK_ADMIN_PASSWORD")
	password := fs.String("password", "demo", "seed: the users' password")
	_ = fs.Parse(args)
	dir := "src"
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}
	ctx := context.Background()
	opts := keycloak.Options{Tenant: *tenant, Engine: *engine, Internal: *internal, Title: *title}
	k := &keycloak.Admin{URL: *kc, User: *admin, Password: os.Getenv("KEYCLOAK_ADMIN_PASSWORD")}
	switch cmd {
	case "realm":
		data := realmJSON(dir, opts)
		if *check != "" {
			old, err := os.ReadFile(*check)
			fail(err)
			if !bytes.Equal(bytes.TrimSpace(old), bytes.TrimSpace(data)) {
				fmt.Fprintf(os.Stderr, "reasonr-auth: the model changed the realm: regenerate %s (reasonr-auth realm > %s) and apply it\n", *check, *check)
				os.Exit(1)
			}
			return
		}
		_, _ = os.Stdout.Write(data)
	case "apply":
		need(*kc, "--keycloak")
		m := build(dir)
		created, err := k.Apply(ctx, keycloak.Generate(m, opts))
		fail(err)
		fmt.Printf("realm %s %s\n", *tenant, map[bool]string{true: "created", false: "updated"}[created])
	case "seed":
		need(*kc, "--keycloak")
		m := build(dir)
		people, err := keycloak.People(ctx, *engine, *tenant, nil)
		fail(err)
		added, err := k.AddUsers(ctx, *tenant, keycloak.Seed(people, keycloak.PeopleRoles(m.Schema()), *password))
		fail(err)
		fmt.Printf("realm %s: %d users added of %d people, password %q\n", *tenant, added, len(people), *password)
	default:
		usage()
	}
}

func realmJSON(dir string, o keycloak.Options) []byte {
	data, err := json.MarshalIndent(keycloak.Generate(build(dir), o), "", "  ")
	fail(err)
	return append(data, '\n')
}

func build(dir string) *reasonr.Model {
	m, err := reasonr.Build(dir, reasonr.Options{})
	if err != nil {
		var errs *reasonr.Errors
		if e, ok := err.(*reasonr.Errors); ok {
			errs = e
			_, _ = os.Stderr.Write(errs.Text)
			os.Exit(1)
		}
		fail(err)
	}
	return m
}

func need(v, flag string) {
	if v == "" {
		fmt.Fprintf(os.Stderr, "reasonr-auth: %s is needed\n", flag)
		os.Exit(2)
	}
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "reasonr-auth:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: reasonr-auth realm|apply|seed [flags] [dir]")
	os.Exit(2)
}
