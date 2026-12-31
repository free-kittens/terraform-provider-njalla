# OpenTofu is the default. Every test also runs with Terraform in CI.
TOFU      ?= $(shell command -v tofu)
TERRAFORM ?= $(shell command -v terraform)

.PHONY: build test test-tofu test-terraform test-all testacc testacc-terraform sweep fmt vet docs

build:
	go build ./...

# Tests against the fake Njalla API. No account needed.
test: test-tofu

test-tofu:
	TF_ACC_TERRAFORM_PATH=$(TOFU) TF_ACC_PROVIDER_HOST=registry.opentofu.org go test ./... -count=1

test-terraform:
	TF_ACC_TERRAFORM_PATH=$(TERRAFORM) go test ./... -count=1

test-all: test-tofu test-terraform

# Tests against the real API. Needs NJALLA_API_TOKEN and NJALLA_TEST_DOMAIN,
# and creates and deletes records in that domain. With NJALLA_TEST_SERVERS=1
# it also orders real servers, which Njalla bills for.
# 60 minutes, because DNSSEC and name server changes take minutes each when
# Njalla is slow: on 2026-12-30 a run hit the old 30-minute limit.
testacc:
	@test -n "$$NJALLA_API_TOKEN" -a -n "$$NJALLA_TEST_DOMAIN" || (echo "Set NJALLA_API_TOKEN and NJALLA_TEST_DOMAIN" && exit 1)
	TF_ACC=1 TF_ACC_TERRAFORM_PATH=$(TOFU) TF_ACC_PROVIDER_HOST=registry.opentofu.org go test ./internal/provider/ -count=1 -v -timeout 60m

testacc-terraform:
	@test -n "$$NJALLA_API_TOKEN" -a -n "$$NJALLA_TEST_DOMAIN" || (echo "Set NJALLA_API_TOKEN and NJALLA_TEST_DOMAIN" && exit 1)
	TF_ACC=1 TF_ACC_TERRAFORM_PATH=$(TERRAFORM) go test ./internal/provider/ -count=1 -v -timeout 60m

# Removes records a failed real-API run left on the test domain. Only touches
# records the tests create (names starting with tfacc-).
sweep:
	@test -n "$$NJALLA_API_TOKEN" -a -n "$$NJALLA_TEST_DOMAIN" || (echo "Set NJALLA_API_TOKEN and NJALLA_TEST_DOMAIN" && exit 1)
	go test ./internal/provider/ -v -sweep=all -count=1

fmt:
	gofmt -w .
	$(TOFU) fmt -recursive examples

# Generates docs/ from the schema, templates/ and examples/, with OpenTofu.
docs:
	TOFU=$(TOFU) ./scripts/docs.sh

vet:
	go vet ./...
