// Tests MySQLStore validation and agent_control database operations.
// Integration tests run when AGENT_CONTROL_TEST_MYSQL_DSN is configured (CI uses mysql:8.4).
package agentgw

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/ssh-mobile/cloud-agent/internal/sandbox"
)

// TestRejectUnscopedDatabase ensures OpenMySQL fails closed for empty, invalid,
// or non-agent_control database DSNs.
func TestRejectUnscopedDatabase(t *testing.T) {
	for _, dsn := range []string{"", "user@tcp(localhost:3306)/relay", "invalid"} {
		if db, err := OpenMySQL(context.Background(), dsn); err == nil || db != nil {
			t.Fatal("expected dedicated database")
		}
	}
}

// TestMySQLStoreLifecycle exercises account CRUD, policy updates, device binding,
// duplicate conflict handling, and anti-replay nonce storage against MySQL.
func TestMySQLStoreLifecycle(t *testing.T) {
	dsn := os.Getenv("AGENT_CONTROL_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENT_CONTROL_TEST_MYSQL_DSN not set")
	}
	ctx := context.Background()
	store, err := OpenMySQL(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenMySQL failed: %v", err)
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("Close failed: %v", closeErr)
		}
	}()

	accountID := "acct-test-" + time.Now().UTC().Format("20060102150405.000000000")
	email := accountID + "@example.invalid"
	now := time.Now().UTC().Truncate(time.Second)
	acct := Account{
		ID:            accountID,
		Email:         email,
		PasswordHash:  "derived-hash-fixture",
		PasswordSalt:  "salt-fixture",
		MaxActiveRuns: 2,
		EgressMode:    sandbox.EgressModeBlacklist,
		CreatedAt:     now,
	}

	if err := store.CreateAccount(ctx, acct); err != nil {
		t.Fatalf("CreateAccount failed: %v", err)
	}
	if err := store.CreateAccount(ctx, acct); !errors.Is(err, ErrAccountExists) {
		t.Fatalf("expected ErrAccountExists, got %v", err)
	}

	gotByID, err := store.GetAccountByID(ctx, accountID)
	if err != nil || gotByID.Email != email {
		t.Fatalf("GetAccountByID unexpected result: %+v, err=%v", gotByID, err)
	}
	gotByEmail, err := store.GetAccountByEmail(ctx, email)
	if err != nil || gotByEmail.ID != accountID {
		t.Fatalf("GetAccountByEmail unexpected result: %+v, err=%v", gotByEmail, err)
	}
	if _, err := store.GetAccountByID(ctx, "acct-does-not-exist"); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound, got %v", err)
	}

	accounts, err := store.ListAccounts(ctx)
	if err != nil {
		t.Fatalf("ListAccounts failed: %v", err)
	}
	found := false
	for _, item := range accounts {
		if item.ID == accountID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ListAccounts missing %s", accountID)
	}

	if err := store.UpdateAccountPolicy(ctx, accountID, 5, sandbox.EgressModeWhitelist); err != nil {
		t.Fatalf("UpdateAccountPolicy failed: %v", err)
	}
	updated, err := store.GetAccountByID(ctx, accountID)
	if err != nil || updated.MaxActiveRuns != 5 || updated.EgressMode != sandbox.EgressModeWhitelist {
		t.Fatalf("unexpected updated account: %+v, err=%v", updated, err)
	}

	pubKey := make([]byte, 32)
	for i := range pubKey {
		pubKey[i] = byte(i + 1)
	}
	device := BoundDevice{
		AccountID:  accountID,
		DeviceID:   "dev-1",
		PublicKey:  pubKey,
		BoundAt:    now,
		LastSeenAt: now,
	}
	if _, err := store.GetBoundDevice(ctx, accountID, "dev-missing"); !errors.Is(err, ErrDeviceNotBound) {
		t.Fatalf("expected ErrDeviceNotBound, got %v", err)
	}
	if err := store.BindDevice(ctx, device); err != nil {
		t.Fatalf("BindDevice failed: %v", err)
	}
	gotDevice, err := store.GetBoundDevice(ctx, accountID, "dev-1")
	if err != nil || gotDevice.DeviceID != "dev-1" || len(gotDevice.PublicKey) != 32 {
		t.Fatalf("GetBoundDevice unexpected result: %+v, err=%v", gotDevice, err)
	}

	nonce := "nonce-" + accountID
	if err := store.ConsumeNonce(ctx, "auth", nonce, time.Minute); err != nil {
		t.Fatalf("first ConsumeNonce failed: %v", err)
	}
	if err := store.ConsumeNonce(ctx, "auth", nonce, time.Minute); !errors.Is(err, ErrReplayDetected) {
		t.Fatalf("expected ErrReplayDetected, got %v", err)
	}
}
