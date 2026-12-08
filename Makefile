# The module is checked with the released framework tools: reasonr (the
# compiler) and reasonrd (the standard engine) from PATH; make tools installs
# them into $(go env GOPATH)/bin.
# reasonr from reasonr-compiler at COMPILER, reasonrd from reasonr-dist at REASONR.
COMPILER ?= v0.7.1
REASONR ?= v0.7.1

.PHONY: check tools web publish

check: web
	reasonr fmt --check src
	reasonr check
	reasonrd test src

# The sign-in portal (web/, npm @tycheg/reasonr-auth-web): types and tests.
web:
	cd web && npm ci --no-audit --no-fund && npm run typecheck && npm test

# The portal to npmjs.com (an account that owns the @tycheg scope); the
# runtime builds (reasonr-web) take it from there.
publish:
	cd web && npm publish

tools:
	go install github.com/tycheg/reasonr-compiler/cmd/reasonr@$(COMPILER)
	go install github.com/tycheg/reasonr-dist/cmd/reasonrd@$(REASONR)
