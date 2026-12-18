package db

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	_ "github.com/lib/pq"
)

// SetupTestDB conecta ao banco de teste e aplica as migrations reais.
// Requer banco PostgreSQL rodando na porta 5433 (docker-compose.test.yml).
// Uso: db := SetupTestDB(t) — Close() e CleanTestDB são chamados automaticamente via t.Cleanup.
func SetupTestDB(t *testing.T) *sql.DB {
	t.Helper()

	host := getEnv("TEST_DB_HOST", "localhost")
	port := getEnv("TEST_DB_PORT", "5433")
	user := getEnv("TEST_DB_USER", "test")
	password := getEnv("TEST_DB_PASSWORD", "test")
	dbname := getEnv("TEST_DB_NAME", "volurya_test")

	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		host, port, user, password, dbname,
	)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}

	if err := db.Ping(); err != nil {
		t.Skipf("test database not available (start with docker compose -f local/docker-compose.test.yml up -d): %v", err)
	}

	// Confirma o banco real antes de executar migrations ou limpeza.
	if err := ensureTestDatabase(db); err != nil {
		_ = db.Close()
		t.Fatalf("configuração insegura do banco de testes: %v", err)
	}

	// go test ./... roda pacotes em paralelo, todos no mesmo banco.
	// Sem esta trava, a limpeza de um pacote apaga os dados de outro.
	// Registrada antes da limpeza: t.Cleanup roda em ordem inversa,
	// então a trava só é solta depois de limpar e fechar o banco,
	// mesmo se as migrations falharem.
	t.Cleanup(lockTestDatabase(t, dsn))

	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)

	// Aplica migrations reais — mesmo schema de produção
	if err := RunMigrations(db); err != nil {
		t.Fatalf("failed to run migrations on test db: %v", err)
	}

	t.Cleanup(func() {
		CleanTestDB(t, db)
		db.Close()
	})

	return db
}

// testDatabaseLockKey identifica a trava consultiva dos testes de integração.
const testDatabaseLockKey int64 = 0x766f6c7572796131 // "volurya1"

// lockTestDatabase segura uma trava consultiva do PostgreSQL até o fim do
// teste, serializando os testes de integração de pacotes diferentes.
// A trava usa uma conexão própria para não ocupar o pool do teste.
func lockTestDatabase(t *testing.T, dsn string) func() {
	t.Helper()
	lockDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("abrir conexão da trava de testes: %v", err)
	}
	ctx := context.Background()
	conn, err := lockDB.Conn(ctx)
	if err != nil {
		_ = lockDB.Close()
		t.Fatalf("conectar para a trava de testes: %v", err)
	}
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", testDatabaseLockKey); err != nil {
		_ = conn.Close()
		_ = lockDB.Close()
		t.Fatalf("obter trava do banco de testes: %v", err)
	}
	return func() {
		_, _ = conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", testDatabaseLockKey)
		_ = conn.Close()
		_ = lockDB.Close()
	}
}
