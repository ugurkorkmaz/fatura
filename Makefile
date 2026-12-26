GO ?= go

.PHONY: fmt fmt-check build vet test race cover cover-check lint vuln fuzz integration-compile readme-check ci

fmt:
	gofmt -w .

fmt-check:
	@files=$$(gofmt -l .); if [ -n "$$files" ]; then echo "Unformatted files:"; echo "$$files"; exit 1; fi

build:
	$(GO) build ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

cover:
	$(GO) test -race -coverpkg=./entity/...,./ -covermode=atomic -coverprofile=coverage.out ./...

cover-check: cover
	@$(GO) tool cover -func=coverage.out | tail -1
	@total=$$($(GO) tool cover -func=coverage.out | tail -1 | awk '{print $$3}' | tr -d '%'); \
		awk -v t="$$total" 'BEGIN { if (t+0 < 85) { print "Coverage below 85%: " t "%"; exit 1 } }'
	@total=$$($(GO) tool cover -func=coverage.out | tail -1 | awk '{print $$3}' | tr -d '%'); \
		for readme in README.md README.tr.md; do \
			badge=$$(grep -oE 'coverage-[0-9]+(\.[0-9]+)?%25' "$$readme" | head -1 | sed -E 's/coverage-([0-9.]+)%25/\1/'); \
			if [ "$$badge" != "$$total" ]; then \
				echo "Coverage badge in $$readme ($$badge%) does not match measured coverage ($$total%)"; \
				exit 1; \
			fi; \
		done

lint:
	$(GO) run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

fuzz:
	$(GO) test ./entity -run '^$$' -fuzz=FuzzPortalFieldHelpers -fuzztime=10s
	$(GO) test ./entity -run '^$$' -fuzz=FuzzMoneyHelpers -fuzztime=10s
	$(GO) test ./entity -run '^$$' -fuzz=FuzzInvoiceDetailDecode -fuzztime=10s
	$(GO) test ./entity -run '^$$' -fuzz=FuzzInvoiceSpecialPayload -fuzztime=10s
	$(GO) test ./entity -run '^$$' -fuzz=FuzzReceiptDetailDecode -fuzztime=10s
	$(GO) test . -run '^$$' -fuzz=FuzzMarshalJP -fuzztime=10s
	$(GO) test . -run '^$$' -fuzz=FuzzDecodeEnvelope -fuzztime=10s
	$(GO) test . -run '^$$' -fuzz=FuzzValidateStringResponse -fuzztime=10s

integration-compile:
	$(GO) test -tags integration -run '^$$' ./...

readme-check:
	$(GO) test -run '^TestReadmeParity$$' .

ci: fmt-check build vet race cover-check integration-compile readme-check
