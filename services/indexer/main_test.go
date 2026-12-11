package main

import (
	"context"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testTransfer(from, to common.Address, amount *big.Int) types.Log {
	word := func(address common.Address) common.Hash {
		return common.BytesToHash(common.LeftPadBytes(address.Bytes(), 32))
	}
	return types.Log{
		BlockNumber: 42,
		Index:       3,
		Topics:      []common.Hash{transferTopic, word(from), word(to)},
		Data:        amount.FillBytes(make([]byte, 32)),
	}
}

func TestDecodeTransferPreservesUint256Precision(t *testing.T) {
	max := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
	decoded, err := decodeTransfer(testTransfer(zeroAddress, common.HexToAddress("0x1234"), max))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.From != zeroAddress || decoded.To != common.HexToAddress("0x1234") {
		t.Fatalf("unexpected addresses: %#v", decoded)
	}
	if decoded.Amount.Cmp(max) != 0 {
		t.Fatalf("amount lost precision: got %s, want %s", decoded.Amount, max)
	}
}

func TestTransferDeltasHandleMintBurnAndOrdinaryTransfer(t *testing.T) {
	a, b := common.HexToAddress("0xa1"), common.HexToAddress("0xb2")
	mint := transferDeltas(transferEvent{From: zeroAddress, To: a, Amount: big.NewInt(8)})
	if len(mint) != 1 || mint[0].Address != a || mint[0].Amount.Cmp(big.NewInt(8)) != 0 {
		t.Fatalf("unexpected mint deltas: %#v", mint)
	}
	burn := transferDeltas(transferEvent{From: a, To: zeroAddress, Amount: big.NewInt(3)})
	if len(burn) != 1 || burn[0].Address != a || burn[0].Amount.Cmp(big.NewInt(-3)) != 0 {
		t.Fatalf("unexpected burn deltas: %#v", burn)
	}
	move := transferDeltas(transferEvent{From: a, To: b, Amount: big.NewInt(5)})
	if len(move) != 2 || move[0].Amount.Cmp(big.NewInt(-5)) != 0 || move[1].Amount.Cmp(big.NewInt(5)) != 0 {
		t.Fatalf("unexpected transfer deltas: %#v", move)
	}
}

func TestTransferDeltasIgnoreSelfAndZeroValueTransfers(t *testing.T) {
	a := common.HexToAddress("0xa1")
	if deltas := transferDeltas(transferEvent{From: a, To: a, Amount: big.NewInt(1)}); len(deltas) != 0 {
		t.Fatalf("self transfer changed balances: %#v", deltas)
	}
	if deltas := transferDeltas(transferEvent{From: a, To: common.HexToAddress("0xb2"), Amount: big.NewInt(0)}); len(deltas) != 0 {
		t.Fatalf("zero-value transfer changed balances: %#v", deltas)
	}
}

func TestDecodeTransferRejectsWrongTopicOrMalformedData(t *testing.T) {
	entry := testTransfer(zeroAddress, common.HexToAddress("0x1234"), big.NewInt(1))
	entry.Topics[0] = common.HexToHash("0x01")
	if _, err := decodeTransfer(entry); err == nil {
		t.Fatal("expected wrong event topic to be rejected")
	}
	entry = testTransfer(zeroAddress, common.HexToAddress("0x1234"), big.NewInt(1))
	entry.Data = []byte{0x01}
	if _, err := decodeTransfer(entry); err == nil {
		t.Fatal("expected malformed uint256 data to be rejected")
	}
}

func TestPersistRangeIsAtomicIdempotentAndReconciled(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = os.Getenv("DATABASE_URL")
	}
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration coverage")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	cfg := config{address: common.HexToAddress("0x000000000000000000000000000000000000d00d"), deployment: 100}
	if _, err := pool.Exec(ctx, `DELETE FROM raw_event_logs WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM holder_balances WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM data_quality_findings WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM indexer_checkpoints WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM raw_event_logs WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes())
		_, _ = pool.Exec(context.Background(), `DELETE FROM holder_balances WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes())
		_, _ = pool.Exec(context.Background(), `DELETE FROM indexer_checkpoints WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes())
		_, _ = pool.Exec(context.Background(), `DELETE FROM data_quality_findings WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes())
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO indexer_checkpoints(chain_id,contract_address,deployment_block,next_block) VALUES($1,$2,'100','100')`, chainID, cfg.address.Bytes()); err != nil {
		t.Fatal(err)
	}
	accountA, accountB := common.HexToAddress("0xa1"), common.HexToAddress("0xb2")
	header100 := &types.Header{Number: big.NewInt(100), Time: uint64(time.Now().Unix()), GasLimit: 30_000_000, Difficulty: big.NewInt(0)}
	header101 := &types.Header{Number: big.NewInt(101), ParentHash: header100.Hash(), Time: uint64(time.Now().Unix()), GasLimit: 30_000_000, Difficulty: big.NewInt(0)}
	header102 := &types.Header{Number: big.NewInt(102), ParentHash: header101.Hash(), Time: uint64(time.Now().Unix()), GasLimit: 30_000_000, Difficulty: big.NewInt(0)}
	defer func() {
		for _, blockHash := range [][]byte{header100.Hash().Bytes(), header101.Hash().Bytes(), header102.Hash().Bytes()} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM indexed_blocks WHERE chain_id=$1 AND block_hash=$2`, chainID, blockHash)
		}
	}()
	mint := testTransfer(zeroAddress, accountA, big.NewInt(1000))
	mint.Address, mint.BlockNumber, mint.BlockHash, mint.TxHash = cfg.address, 100, header100.Hash(), common.HexToHash("0x1001")
	count, err := persistRange(ctx, pool, cfg, 100, header100, map[uint64]*types.Header{100: header100}, []types.Log{mint}, big.NewInt(1000))
	if err != nil || count != 1 {
		t.Fatalf("persist mint range: count=%d error=%v", count, err)
	}
	if count, err = persistRange(ctx, pool, cfg, 100, header100, map[uint64]*types.Header{100: header100}, []types.Log{mint}, big.NewInt(1000)); err != nil || count != 0 {
		t.Fatalf("duplicate range should be idempotent: count=%d error=%v", count, err)
	}
	move := testTransfer(accountA, accountB, big.NewInt(250))
	move.Address, move.BlockNumber, move.BlockHash, move.TxHash = cfg.address, 101, header101.Hash(), common.HexToHash("0x1002")
	if _, err = persistRange(ctx, pool, cfg, 101, header101, map[uint64]*types.Header{101: header101}, []types.Log{move}, big.NewInt(1000)); err != nil {
		t.Fatalf("persist transfer range: %v", err)
	}
	var balanceA, balanceB string
	if err := pool.QueryRow(ctx, `SELECT balance::text FROM holder_balances WHERE chain_id=$1 AND contract_address=$2 AND holder_address=$3`, chainID, cfg.address.Bytes(), accountA.Bytes()).Scan(&balanceA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT balance::text FROM holder_balances WHERE chain_id=$1 AND contract_address=$2 AND holder_address=$3`, chainID, cfg.address.Bytes(), accountB.Bytes()).Scan(&balanceB); err != nil {
		t.Fatal(err)
	}
	if balanceA != "750" || balanceB != "250" {
		t.Fatalf("wrong holder balances: A=%s B=%s", balanceA, balanceB)
	}
	if _, err := persistRange(ctx, pool, cfg, 102, header102, map[uint64]*types.Header{102: header102}, nil, big.NewInt(999)); err == nil {
		t.Fatal("supply mismatch should reject the range")
	}
	var nextBlock, finalized string
	if err := pool.QueryRow(ctx, `SELECT next_block::text,finalized_block::text FROM indexer_checkpoints WHERE chain_id=$1 AND contract_address=$2`, chainID, cfg.address.Bytes()).Scan(&nextBlock, &finalized); err != nil {
		t.Fatal(err)
	}
	if nextBlock != "102" || finalized != "101" {
		t.Fatalf("failed range advanced checkpoint: next=%s finalized=%s", nextBlock, finalized)
	}
	var findings int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM data_quality_findings WHERE chain_id=$1 AND contract_address=$2 AND finding_type='supply_reconciliation'`, chainID, cfg.address.Bytes()).Scan(&findings); err != nil {
		t.Fatal(err)
	}
	if findings != 1 {
		t.Fatalf("supply mismatch finding count=%d, want 1", findings)
	}
}
