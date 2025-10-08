

run:
	docker compose up

build:
	docker compose build

down:
	docker compose down -v

test:
	go test ./... -v -cover

check:
	go fmt ./... || exit 1
	goimports -w . || exit 1
	go vet ./... || exit 1
	golangci-lint run ./... || exit 1
	go test -race ./... || exit 1

bench-post:
	wrk -t8 -c100 -d30s -s benchmark/wrk-scripts/rps_wallet_post.lua http://localhost:8080/api/v1/wallet

bench-get:
	wrk -t8 -c100 -d30s -s benchmark/wrk-scripts/rps_wallet_get.lua http://localhost:8080/api/v1/wallet

bench-create:
	curl -X POST http://localhost:8080/api/v1/create \
		-H "Content-Type: application/json" \
		-d '{"walletId":"a8a32603-c793-4c5f-9028-dcbf72287a58","balance":1000}'
