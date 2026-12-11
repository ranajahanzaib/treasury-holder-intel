package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math/big"
	"math/rand"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const chainID int64 = 1

var (
	transferTopic = crypto.Keccak256Hash([]byte("Transfer(address,address,uint256)"))
	totalSelector = []byte{0x18, 0x16, 0x0d, 0xdd}
	zeroAddress   = common.Address{}
)

type config struct {
	rpcURL      string
	databaseURL string
	address     common.Address
	deployment  uint64
	rangeSize   uint64
}

type transferEvent struct {
	From   common.Address
	To     common.Address
	Amount *big.Int
}

type balanceDelta struct {
	Address common.Address
	Amount  *big.Int
}

func transferDeltas(event transferEvent) []balanceDelta {
	if event.Amount.Sign() == 0 || event.From == event.To {
		return nil
	}
	deltas := make([]balanceDelta, 0, 2)
	if event.From != zeroAddress {
		deltas = append(deltas, balanceDelta{Address: event.From, Amount: new(big.Int).Neg(new(big.Int).Set(event.Amount))})
	}
	if event.To != zeroAddress {
		deltas = append(deltas, balanceDelta{Address: event.To, Amount: new(big.Int).Set(event.Amount)})
	}
	return deltas
}

func decodeTransfer(entry types.Log) (transferEvent, error) {
	if len(entry.Topics) != 3 || entry.Topics[0] != transferTopic || len(entry.Data) != 32 {
		return transferEvent{}, fmt.Errorf("unsupported ERC-20 Transfer encoding at block %d, log %d", entry.BlockNumber, entry.Index)
	}
	return transferEvent{
		From:   common.BytesToAddress(entry.Topics[1].Bytes()[12:]),
		To:     common.BytesToAddress(entry.Topics[2].Bytes()[12:]),
		Amount: new(big.Int).SetBytes(entry.Data),
	}, nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := execute(os.Args[1:], logger); err != nil {
		logger.Error("command failed", "error", err)
		os.Exit(1)
	}
}

func execute(args []string, logger *slog.Logger) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		fmt.Println("treasury-verifier migrate | index | status")
		fmt.Println("index --rpc-url URL --database-url URL --address 0x… --deployment-block N [--range 5000]")
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch args[0] {
	case "migrate":
		return migrate(ctx, os.Getenv("DATABASE_URL"), logger)
	case "index":
		cfg, err := parseConfig(args[1:])
		if err != nil {
			return err
		}
		return runIndexer(ctx, cfg, logger)
	case "status":
		return showStatus(ctx, args[1:], logger)
	default:
		return fmt.Errorf("unknown command %q (use treasury-verifier help)", args[0])
	}
}

func parseConfig(args []string) (config, error) {
	var cfg config
	fs := flag.NewFlagSet("index", flag.ContinueOnError)
	fs.StringVar(&cfg.rpcURL, "rpc-url", os.Getenv("ETHEREUM_RPC_URL"), "Ethereum JSON-RPC URL")
	fs.StringVar(&cfg.databaseURL, "database-url", os.Getenv("DATABASE_URL"), "PostgreSQL URL")
	address := fs.String("address", "", "ERC-20 contract address")
	fs.Uint64Var(&cfg.deployment, "deployment-block", 0, "first contract block")
	fs.Uint64Var(&cfg.rangeSize, "range", 5000, "starting getLogs range")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	if strings.TrimSpace(cfg.rpcURL) == "" || strings.TrimSpace(cfg.databaseURL) == "" {
		return cfg, errors.New("--rpc-url/ETHEREUM_RPC_URL and --database-url/DATABASE_URL are required")
	}
	if !common.IsHexAddress(*address) {
		return cfg, errors.New("--address must be a valid 20-byte address")
	}
	if cfg.deployment == 0 || cfg.rangeSize == 0 {
		return cfg, errors.New("--deployment-block and --range must be greater than zero")
	}
	cfg.address = common.HexToAddress(*address)
	return cfg, nil
}

func migrate(ctx context.Context, databaseURL string, logger *slog.Logger) error {
	if strings.TrimSpace(databaseURL) == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect PostgreSQL: %w", err)
	}
	defer pool.Close()
	files, err := filepath.Glob(filepath.Join("database", "postgres", "migrations", "*.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return errors.New("no migrations found under database/postgres/migrations")
	}
	for _, path := range files {
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("apply %s: %w", path, err)
		}
		logger.Info("migration applied", "file", path)
	}
	return nil
}

func showStatus(ctx context.Context, args []string, logger *slog.Logger) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	databaseURL := fs.String("database-url", os.Getenv("DATABASE_URL"), "PostgreSQL URL")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*databaseURL) == "" {
		return errors.New("--database-url or DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, *databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	rows, err := pool.Query(ctx, `SELECT chain_id,encode(contract_address,'hex'),deployment_block::text,next_block::text,finalized_block::text,encode(finalized_block_hash,'hex'),updated_at FROM indexer_checkpoints ORDER BY chain_id,contract_address`)
	if err != nil {
		return fmt.Errorf("query checkpoints (run migrate first): %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var chain int64
		var address, deployment, next string
		var finalized, hash *string
		var updated time.Time
		if err := rows.Scan(&chain, &address, &deployment, &next, &finalized, &hash, &updated); err != nil {
			return err
		}
		logger.Info("checkpoint", "chain_id", chain, "address", "0x"+address, "deployment_block", deployment, "next_block", next, "finalized_block", finalized, "block_hash", hash, "updated_at", updated.UTC().Format(time.RFC3339))
	}
	return rows.Err()
}

func runIndexer(ctx context.Context, cfg config, logger *slog.Logger) error {
	client, err := ethclient.DialContext(ctx, cfg.rpcURL)
	if err != nil {
		return fmt.Errorf("connect Ethereum RPC: %w", err)
	}
	defer client.Close()
	actualChainID, err := client.ChainID(ctx)
	if err != nil {
		return fmt.Errorf("eth_chainId: %w", err)
	}
	if actualChainID.Cmp(big.NewInt(chainID)) != 0 {
		return fmt.Errorf("only Ethereum mainnet is enabled; RPC returned chain ID %s", actualChainID)
	}
	code, err := client.CodeAt(ctx, cfg.address, nil)
	if err != nil {
		return fmt.Errorf("eth_getCode: %w", err)
	}
	if len(code) == 0 {
		return fmt.Errorf("%s has no bytecode at latest block", cfg.address.Hex())
	}
	finalized, err := client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err != nil {
		return fmt.Errorf("provider must support finalized block tags: %w", err)
	}
	if !finalized.Number.IsUint64() || finalized.Number.Uint64() < cfg.deployment {
		return errors.New("deployment block is later than the finalized chain head")
	}
	pool, err := pgxpool.New(ctx, cfg.databaseURL)
	if err != nil {
		return fmt.Errorf("connect PostgreSQL: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("PostgreSQL unavailable (run migrate first): %w", err)
	}
	lock, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer lock.Release()
	lockName := fmt.Sprintf("treasury-verifier:%d:%s", chainID, cfg.address.Hex())
	var acquired bool
	if err := lock.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1,0))`, lockName).Scan(&acquired); err != nil {
		return fmt.Errorf("acquire index lock: %w", err)
	}
	if !acquired {
		return errors.New("another indexer is already processing this token")
	}
	defer func() {
		_, _ = lock.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtextextended($1,0))`, lockName)
	}()

	next, lastBlock, lastHash, err := loadCheckpoint(ctx, pool, cfg)
	if err != nil {
		return err
	}
	if lastBlock != nil {
		canonical, err := client.HeaderByNumber(ctx, new(big.Int).SetUint64(*lastBlock))
		if err != nil {
			return fmt.Errorf("verify checkpoint block %d: %w", *lastBlock, err)
		}
		if canonical.Hash() != common.BytesToHash(lastHash) {
			logger.Warn("checkpoint reorganization detected; resetting this contract and replaying finalized history", "block", *lastBlock)
			if err := resetToken(ctx, pool, cfg); err != nil {
				return fmt.Errorf("rollback reorganization: %w", err)
			}
			next, lastBlock, lastHash = cfg.deployment, nil, nil
		}
	}
	if next > finalized.Number.Uint64() {
		logger.Info("index is current", "finalized_block", finalized.Number.Uint64())
		return nil
	}
	runID, err := startRun(ctx, pool, cfg, next)
	if err != nil {
		return err
	}
	status, indexed := "failed", int64(0)
	var runErr error
	defer func() { finishRun(context.Background(), pool, runID, indexed, status, runErr) }()
	step := cfg.rangeSize
	for next <= finalized.Number.Uint64() {
		if err := ctx.Err(); err != nil {
			status, runErr = "interrupted", err
			return err
		}
		from := next
		to := from + step - 1
		if to < from || to > finalized.Number.Uint64() {
			to = finalized.Number.Uint64()
		}
		logs, err := adaptiveLogs(ctx, client, cfg.address, from, to)
		if err != nil {
			runErr = err
			return err
		}
		end, err := client.HeaderByNumber(ctx, new(big.Int).SetUint64(to))
		if err != nil {
			runErr = err
			return err
		}
		if to == finalized.Number.Uint64() && end.Hash() != finalized.Hash() {
			runErr = errors.New("finalized head changed during indexing; retry against a consistent provider")
			return runErr
		}
		headers := map[uint64]*types.Header{to: end}
		for _, entry := range logs {
			if entry.Removed {
				runErr = fmt.Errorf("provider returned a removed log in finalized block %d", entry.BlockNumber)
				return runErr
			}
			if _, ok := headers[entry.BlockNumber]; ok {
				continue
			}
			header, err := client.HeaderByNumber(ctx, new(big.Int).SetUint64(entry.BlockNumber))
			if err != nil {
				runErr = err
				return err
			}
			if header.Hash() != entry.BlockHash {
				runErr = fmt.Errorf("log block hash mismatch at block %d", entry.BlockNumber)
				return runErr
			}
			headers[entry.BlockNumber] = header
		}
		supply, err := totalSupply(ctx, client, cfg.address, to)
		if err != nil {
			runErr = fmt.Errorf("totalSupply at block %d: %w", to, err)
			return runErr
		}
		count, err := persistRange(ctx, pool, cfg, to, end, headers, logs, supply)
		if err != nil {
			runErr = fmt.Errorf("blocks %d-%d: %w", from, to, err)
			return runErr
		}
		indexed += count
		next = to + 1
		lastBlock, lastHash = &to, end.Hash().Bytes()
		logger.Info("finalized range indexed and reconciled", "from_block", from, "to_block", to, "logs", count, "total_supply", supply.String(), "block_hash", end.Hash().Hex())
		if step < cfg.rangeSize {
			step *= 2
			if step > cfg.rangeSize {
				step = cfg.rangeSize
			}
		}
	}
	status = "complete"
	return nil
}

func loadCheckpoint(ctx context.Context, pool *pgxpool.Pool, cfg config) (uint64, *uint64, []byte, error) {
	var deployment, next string
	var last *string
	var hash []byte
	err := pool.QueryRow(ctx, `SELECT deployment_block::text,next_block::text,finalized_block::text,finalized_block_hash FROM indexer_checkpoints WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()).Scan(&deployment, &next, &last, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		deploymentBlock := new(big.Int).SetUint64(cfg.deployment).String()
		_, err = pool.Exec(ctx, `INSERT INTO indexer_checkpoints(chain_id,contract_address,deployment_block,next_block) VALUES($1,$2,$3,$3) ON CONFLICT DO NOTHING`, chainID, cfg.address.Bytes(), deploymentBlock)
		if err != nil {
			return 0, nil, nil, err
		}
		return loadCheckpoint(ctx, pool, cfg)
	}
	if err != nil {
		return 0, nil, nil, err
	}
	if deployment != new(big.Int).SetUint64(cfg.deployment).String() {
		return 0, nil, nil, fmt.Errorf("deployment block conflicts with stored checkpoint %s", deployment)
	}
	nextNumber, err := parseUint(next)
	if err != nil {
		return 0, nil, nil, err
	}
	if last == nil {
		return nextNumber, nil, nil, nil
	}
	lastNumber, err := parseUint(*last)
	return nextNumber, &lastNumber, hash, err
}

func resetToken(ctx context.Context, pool *pgxpool.Pool, cfg config) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM raw_event_logs WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM holder_balances WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE indexer_checkpoints SET next_block=deployment_block,finalized_block=NULL,finalized_block_hash=NULL,updated_at=now() WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func adaptiveLogs(ctx context.Context, client *ethclient.Client, address common.Address, from, to uint64) ([]types.Log, error) {
	query := ethereum.FilterQuery{FromBlock: new(big.Int).SetUint64(from), ToBlock: new(big.Int).SetUint64(to), Addresses: []common.Address{address}, Topics: [][]common.Hash{{transferTopic}}}
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		logs, err := client.FilterLogs(ctx, query)
		if err == nil {
			return logs, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		wait := time.Duration(1<<attempt)*200*time.Millisecond + time.Duration(rand.Intn(200))*time.Millisecond
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	if from == to {
		return nil, fmt.Errorf("eth_getLogs failed at block %d after retries: %w", from, lastErr)
	}
	middle := from + (to-from)/2
	left, err := adaptiveLogs(ctx, client, address, from, middle)
	if err != nil {
		return nil, err
	}
	right, err := adaptiveLogs(ctx, client, address, middle+1, to)
	if err != nil {
		return nil, err
	}
	return append(left, right...), nil
}

func persistRange(ctx context.Context, pool *pgxpool.Pool, cfg config, to uint64, end *types.Header, headers map[uint64]*types.Header, logs []types.Log, supply *big.Int) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	for number, header := range headers {
		_, err := tx.Exec(ctx, `INSERT INTO indexed_blocks(chain_id,block_number,block_hash,parent_hash,block_time)
		VALUES($1,$2,$3,$4,to_timestamp($5))
		ON CONFLICT(chain_id,block_number) DO UPDATE SET block_hash=EXCLUDED.block_hash,parent_hash=EXCLUDED.parent_hash,block_time=EXCLUDED.block_time`, chainID, new(big.Int).SetUint64(number).String(), header.Hash().Bytes(), header.ParentHash.Bytes(), int64(header.Time))
		if err != nil {
			return 0, err
		}
	}
	var inserted int64
	for _, entry := range logs {
		decoded, err := decodeTransfer(entry)
		if err != nil {
			return 0, err
		}
		topics, err := json.Marshal([]string{entry.Topics[0].Hex(), entry.Topics[1].Hex(), entry.Topics[2].Hex()})
		if err != nil {
			return 0, err
		}
		result, err := tx.Exec(ctx, `INSERT INTO raw_event_logs(chain_id,contract_address,block_number,block_hash,transaction_hash,transaction_index,log_index,topics,data)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`, chainID, entry.Address.Bytes(), new(big.Int).SetUint64(entry.BlockNumber).String(), entry.BlockHash.Bytes(), entry.TxHash.Bytes(), int64(entry.TxIndex), int64(entry.Index), string(topics), entry.Data)
		if err != nil {
			return 0, err
		}
		if result.RowsAffected() == 0 {
			continue
		}
		from := decoded.From
		to := decoded.To
		amount := decoded.Amount
		amountText := amount.String()
		_, err = tx.Exec(ctx, `INSERT INTO token_transfers(chain_id,block_hash,transaction_hash,log_index,contract_address,block_number,from_address,to_address,amount)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, chainID, entry.BlockHash.Bytes(), entry.TxHash.Bytes(), int64(entry.Index), cfg.address.Bytes(), new(big.Int).SetUint64(entry.BlockNumber).String(), from.Bytes(), to.Bytes(), amountText)
		if err != nil {
			return 0, err
		}
		for _, delta := range transferDeltas(decoded) {
			if delta.Amount.Sign() < 0 {
				debit := new(big.Int).Neg(delta.Amount).String()
				updated, err := tx.Exec(ctx, `UPDATE holder_balances SET balance=balance-$4,updated_at=now()
					WHERE chain_id=$1 AND contract_address=$2 AND holder_address=$3 AND balance >= $4`, chainID, cfg.address.Bytes(), delta.Address.Bytes(), debit)
				if err != nil {
					return 0, err
				}
				if updated.RowsAffected() == 0 {
					return 0, fmt.Errorf("transfer exceeds reconstructed balance for %s at block %d", delta.Address.Hex(), entry.BlockNumber)
				}
			} else {
				_, err := tx.Exec(ctx, `INSERT INTO holder_balances(chain_id,contract_address,holder_address,balance)
					VALUES($1,$2,$3,$4) ON CONFLICT(chain_id,contract_address,holder_address)
					DO UPDATE SET balance=holder_balances.balance+EXCLUDED.balance,updated_at=now()`, chainID, cfg.address.Bytes(), delta.Address.Bytes(), delta.Amount.String())
				if err != nil {
					return 0, err
				}
			}
		}
		inserted++
	}
	var balanceSum string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(balance),0)::text FROM holder_balances WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()).Scan(&balanceSum); err != nil {
		return 0, err
	}
	reconstructed, ok := new(big.Int).SetString(balanceSum, 10)
	if !ok {
		return 0, fmt.Errorf("invalid reconstructed supply %q", balanceSum)
	}
	if reconstructed.Cmp(supply) != 0 {
		_ = tx.Rollback(ctx)
		_, findingErr := pool.Exec(ctx, `INSERT INTO data_quality_findings(chain_id,contract_address,finding_type,severity,block_number,expected_value,observed_value,details)
			VALUES($1,$2,'supply_reconciliation','critical',$3,$4,$5,jsonb_build_object('source','eth_call totalSupply','publication_block_hash',$6::text))`, chainID, cfg.address.Bytes(), new(big.Int).SetUint64(to).String(), supply.String(), reconstructed.String(), end.Hash().Hex())
		if findingErr != nil {
			return 0, fmt.Errorf("supply mismatch (reconstructed %s, totalSupply %s); also failed to record finding: %w", reconstructed, supply, findingErr)
		}
		return 0, fmt.Errorf("supply mismatch at block %d: reconstructed %s, on-chain totalSupply %s", to, reconstructed, supply)
	}
	if _, err := tx.Exec(ctx, `UPDATE indexer_checkpoints SET next_block=$3,finalized_block=$4,finalized_block_hash=$5,updated_at=now()
		WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes(), new(big.Int).SetUint64(to+1).String(), new(big.Int).SetUint64(to).String(), end.Hash().Bytes()); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return inserted, nil
}

func totalSupply(ctx context.Context, client *ethclient.Client, address common.Address, block uint64) (*big.Int, error) {
	number := new(big.Int).SetUint64(block)
	result, err := client.CallContract(ctx, ethereum.CallMsg{To: &address, Data: totalSelector}, number)
	if err != nil {
		return nil, err
	}
	if len(result) != 32 {
		return nil, fmt.Errorf("returned %d bytes, expected 32", len(result))
	}
	return new(big.Int).SetBytes(result), nil
}

func startRun(ctx context.Context, pool *pgxpool.Pool, cfg config, from uint64) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `INSERT INTO ingestion_runs(chain_id,contract_address,from_block,status) VALUES($1,$2,$3,'running') RETURNING id`, chainID, cfg.address.Bytes(), new(big.Int).SetUint64(from).String()).Scan(&id)
	return id, err
}

func finishRun(ctx context.Context, pool *pgxpool.Pool, id, logs int64, status string, runErr error) {
	var message any
	if runErr != nil {
		message = runErr.Error()
	}
	_, _ = pool.Exec(ctx, `UPDATE ingestion_runs SET completed_at=now(),logs_ingested=$2,status=$3,error_message=$4 WHERE id=$1`, id, logs, status, message)
}

func parseUint(value string) (uint64, error) {
	n, ok := new(big.Int).SetString(value, 10)
	if !ok || !n.IsUint64() {
		return 0, fmt.Errorf("invalid block number %q", value)
	}
	return n.Uint64(), nil
}
