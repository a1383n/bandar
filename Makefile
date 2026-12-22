.PHONY: build check integration e2e live-apt benchmark stress
build:
	CGO_ENABLED=0 go build -trimpath -o bin/bandar ./cmd/bandar
check:
	test -z "$$(gofmt -l cmd internal tests)"
	go vet ./...
	go test ./...
	go test -race ./...
integration:
	go test -count=1 ./tests/integration
e2e:
	BANDAR_APT_E2E=1 go test -count=1 ./tests/e2e
live-apt:
	BANDAR_APT_LIVE=1 go test -count=1 -v -run '^TestLiveAPT$$' ./tests/e2e
benchmark:
	go test -run='^$$' -bench=. -benchmem ./tests/integration

stress:
	BANDAR_STRESS=1 go test -count=1 -v -run '^TestProxyBurst$$' ./tests/integration
