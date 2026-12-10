package store

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
)

func TestAccessInvitePostgres(t *testing.T) {
	dsn := os.Getenv("Q05_SHARE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database")
	}
	ctx := context.Background()
	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.pool.Close()
	owner, guest, other := "web:owner", "web:guest", "web:other"
	fp := repeatFP(0xa7)
	car, err := db.Adopt(ctx, fp, owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.CreateShare(ctx, other, car); !errors.Is(err, ErrBadCode) {
		t.Fatalf("non-owner could invite: %v", err)
	}
	if _, err = db.Adopt(ctx, fp, guest); !errors.Is(err, ErrTaken) {
		t.Fatalf("normal QR must not admit another account: %v", err)
	}
	code, err := db.CreateShare(ctx, owner, car)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, user := range []string{guest, other} {
		wg.Add(1)
		go func(user string) {
			defer wg.Done()
			_, err := db.AcceptShare(ctx, user, code)
			results <- err
		}(user)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrBadCode) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("expected exactly one successful claim, got %d", success)
	}
	if _, err = db.CreateShare(ctx, guest, car); !errors.Is(err, ErrBadCode) {
		t.Fatalf("guest could invite: %v", err)
	}
	code, err = db.CreateShare(ctx, owner, car)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.RevokeShares(ctx, owner, car); err != nil {
		t.Fatal(err)
	}
	if _, err = db.AcceptShare(ctx, guest, code); !errors.Is(err, ErrBadCode) {
		t.Fatalf("revoked QR worked: %v", err)
	}
	for _, user := range []string{guest, other} {
		if ok, err := db.Owns(ctx, user, car); err != nil || ok {
			t.Fatalf("revoked user still has access: %v %v", ok, err)
		}
	}
}
