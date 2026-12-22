BINARY=terraform-provider-wrexer
VERSION?=0.1.0

.PHONY: tidy build install-dev test clean

tidy:
	go mod tidy

build:
	go build -ldflags "-X main.version=$(VERSION)" -o $(BINARY) .

test:
	go test -v ./...

# Writes ~/.terraformrc dev_overrides pointing to this directory so you never need
# to publish the provider to the Terraform Registry while developing or learning.
install-dev: build
	@printf 'provider_installation {\n  dev_overrides {\n    "registry.terraform.io/wrexer/wrexer" = "%s"\n  }\n  direct {}\n}\n' "$(CURDIR)" > "$(HOME)/.terraformrc"
	@echo "Built $(CURDIR)/$(BINARY) and configured $(HOME)/.terraformrc dev_overrides."
	@echo "Note: With dev_overrides enabled, skip 'terraform init' and run 'terraform plan'/'apply' directly."

clean:
	rm -f $(BINARY)
