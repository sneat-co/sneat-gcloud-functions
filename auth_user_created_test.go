package gfuncs

import (
	"cloud.google.com/go/firestore"
	"context"
	"errors"
	"testing"
)

type dbClientMock struct {
	txRunCount int
	runErr     error
	invokeFn   bool
}

func (db *dbClientMock) RunTransaction(ctx context.Context, f func(ctx context.Context, transaction *firestore.Transaction) error, _ ...firestore.TransactionOption) error {
	db.txRunCount++
	if db.invokeFn {
		if err := f(ctx, nil); err != nil {
			return err
		}
	}
	return db.runErr
}

func (db *dbClientMock) Collection(string) *firestore.CollectionRef {
	return nil
}

var _ dbClient = (*dbClientMock)(nil)

// restore swaps back package-level seams mutated by a test.
func restore() (func(), dbClient) {
	origDb := db
	origNewDbClient := newDbClient
	origCreateUser := createUser
	origLogFatalf := logFatalf
	return func() {
		db = origDb
		newDbClient = origNewDbClient
		createUser = origCreateUser
		logFatalf = origLogFatalf
	}, origDb
}

func TestAuthUserCreated_EmptyUID(t *testing.T) {
	cleanup, _ := restore()
	defer cleanup()

	dbMock := new(dbClientMock)
	db = dbMock
	if err := AuthUserCreated(context.Background(), AuthEvent{}); err != nil {
		t.Fatalf("failed on a call with empty AuthEvent{}: %v", err)
	}
	if dbMock.txRunCount > 0 {
		t.Fatalf("was not expecting calls to RunTransaction but got %v", dbMock.txRunCount)
	}
}

func TestAuthUserCreated_Success(t *testing.T) {
	cleanup, _ := restore()
	defer cleanup()

	dbMock := &dbClientMock{invokeFn: true}
	db = dbMock
	// createUser needs a real *firestore.Transaction; stub it out so the
	// transaction closure can be exercised with a nil transaction.
	createUser = func(*firestore.Transaction, AuthEvent) error { return nil }

	if err := AuthUserCreated(context.Background(), AuthEvent{UID: "test-user"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dbMock.txRunCount != 1 {
		t.Fatalf("db transaction expected to be called once, got %v", dbMock.txRunCount)
	}
}

func TestAuthUserCreated_TransactionError(t *testing.T) {
	cleanup, _ := restore()
	defer cleanup()

	wantErr := errors.New("boom")
	dbMock := &dbClientMock{invokeFn: true}
	db = dbMock
	createUser = func(*firestore.Transaction, AuthEvent) error { return wantErr }

	err := AuthUserCreated(context.Background(), AuthEvent{UID: "test-user"})
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
}

func TestAuthUserCreated_InitDbWhenNil(t *testing.T) {
	cleanup, _ := restore()
	defer cleanup()

	dbMock := &dbClientMock{invokeFn: true}
	db = nil
	newDbClient = func() (dbClient, error) { return dbMock, nil }
	createUser = func(*firestore.Transaction, AuthEvent) error { return nil }

	if err := AuthUserCreated(context.Background(), AuthEvent{UID: "test-user"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if db != dbMock {
		t.Fatal("expected initDb to assign the db client")
	}
	if dbMock.txRunCount != 1 {
		t.Fatalf("expected one transaction, got %v", dbMock.txRunCount)
	}
}

func TestInitDb_NewClientError(t *testing.T) {
	cleanup, _ := restore()
	defer cleanup()

	var fatalMsg string
	logFatalf = func(format string, _ ...any) { fatalMsg = format }
	newDbClient = func() (dbClient, error) { return nil, errors.New("no creds") }

	initDb()

	if fatalMsg == "" {
		t.Fatal("expected logFatalf to be invoked on client init error")
	}
}

func TestNewDbClient_Default(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "localhost:8080")
	c, err := newDbClient()
	if err != nil {
		t.Fatalf("unexpected error from default newDbClient with emulator: %v", err)
	}
	if c == nil {
		t.Fatal("expected non-nil dbClient")
	}
}

func TestCreateUser_Default(t *testing.T) {
	cleanup, _ := restore()
	defer cleanup()

	t.Setenv("FIRESTORE_EMULATOR_HOST", "localhost:8080")
	fc, err := firestore.NewClient(context.Background(), "sneat-team")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = fc.Close() }()

	users = fc.Collection("users")
	tx := &firestore.Transaction{}
	err = createUser(tx, AuthEvent{
		UID:           "u123",
		DisplayName:   "Alice",
		Email:         "alice@example.com",
		EmailVerified: true,
	})
	if err != nil {
		t.Fatalf("unexpected error from createUser: %v", err)
	}
}
