# Wallet API

Microservice for wallet balance operations built with Go and PostgreSQL.

## Architecture

**Write-Ahead Log (WAL) Pattern:**
- Balance change requests are written to `wallet_transactions` queue table
- Background workers process the queue and update main balance
- Materialized View `wallet_current_balance` provides real-time balance

**Components:**
- HTTP API (Gin) - request handling
- WAL Worker - transaction queue processing
- Balance Refresher - Materialized View updates
- Repository Layer - PostgreSQL data access


**Data Flow:** 

0. `POST /create → INSERT wallets` → 201 Created
1. `POST /wallet` → write to `wallet_transactions` → 202 Accepted
2. WAL Worker reads `wallet_transactions` → updates `wallets.balance`
3. Balance Refresher updates `wallet_current_balance` every second
4. `GET /wallets/:id` → read from `wallet_current_balance`

## Performance

- **RPS:** ~4,800 operations per second
- **Latency:** < 50ms (p95)
- **Consistency:** eventual consistency (~1s)
- **Error Handling:** 3 retries with exponential backoff

## Installation

### Prerequisites
- Go 1.24
- PostgreSQL 16
- Docker 
- wrk (optional)

### Build from Source

1. **Clone the repository:**
```bash
git clone git@github.com:veranemoloko/WalletAPI.git
cd WalletAPI
```
2. **Build and run with Docker:**
```bash
make build    # Build containers
make run      # Start application
make down     # Stop and cleanup
```
3. **Local development:**
```bash
# Code quality checks
make check    # Format, vet, lint, and test
# Testing
make test     # Run all tests
```
4. **Performance testing:**
```bash
make bench-create  # Test wallet creation
make bench-post    # Load test balance operations
make bench-get     # Load test balance queries  
```

## Request Flow

### POST /wallet (balance change)
1. **Validation** - check operation type (DEPOSIT/WITHDRAW) and positive amount
2. **Wallet check** - verify wallet exists
3. **WAL write** - transaction added to `wallet_transactions` queue with retry logic (3 attempts)
4. **202 Response** - client receives "transaction accepted" without waiting for processing
5. **Background processing** - WAL Worker processes queue in batches and updates `wallets.balance`
6. **View update** - Materialized View `wallet_current_balance` refreshes every second

### GET /wallets/:id (balance check)
1. **Validation** - verify wallet UUID format
2. **View query** - read from `wallet_current_balance` (Materialized View)
3. **Real-time data** - balance includes main balance + pending transactions from WAL
4. **Fast response** - pre-calculated data, no JOIN queries required
5. **200 Response** - return current balance in JSON format