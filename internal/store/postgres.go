package store

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE TABLE IF NOT EXISTS cars (
    id TEXT PRIMARY KEY,
    fingerprint TEXT NOT NULL UNIQUE,
    did TEXT,
    model TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE cars ADD COLUMN IF NOT EXISTS model TEXT NOT NULL DEFAULT '';
ALTER TABLE cars ADD COLUMN IF NOT EXISTS title TEXT NOT NULL DEFAULT '';
ALTER TABLE cars ADD COLUMN IF NOT EXISTS seen_at TIMESTAMPTZ;
ALTER TABLE cars ADD COLUMN IF NOT EXISTS report JSONB;
ALTER TABLE cars ADD COLUMN IF NOT EXISTS report_at TIMESTAMPTZ;
ALTER TABLE cars ADD COLUMN IF NOT EXISTS event_received_at TIMESTAMPTZ;
CREATE TABLE IF NOT EXISTS people (
    max_user_id TEXT PRIMARY KEY,
    name TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS command_log (
    id BIGSERIAL PRIMARY KEY,
    car_id TEXT NOT NULL,
    max_user_id TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    code TEXT NOT NULL,
    label TEXT NOT NULL DEFAULT '',
    at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS command_log_car_idx ON command_log (car_id, at DESC);
ALTER TABLE command_log ADD COLUMN IF NOT EXISTS action_id TEXT UNIQUE;
ALTER TABLE command_log ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT '';
ALTER TABLE command_log ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ;
ALTER TABLE command_log ADD COLUMN IF NOT EXISTS expected INTEGER NOT NULL DEFAULT 1;
ALTER TABLE command_log ADD COLUMN IF NOT EXISTS finished BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE command_log ADD COLUMN IF NOT EXISTS late BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS command_send (
    request_id TEXT PRIMARY KEY,
    action_id TEXT NOT NULL REFERENCES command_log(action_id),
    car_id TEXT NOT NULL,
    code TEXT NOT NULL,
    status TEXT NOT NULL,
    ambiguous BOOLEAN NOT NULL DEFAULT false
);
CREATE INDEX IF NOT EXISTS command_send_car_code ON command_send (car_id, code);
CREATE TABLE IF NOT EXISTS command_ambiguity (
    car_id TEXT NOT NULL, code TEXT NOT NULL, PRIMARY KEY (car_id, code)
);
CREATE TABLE IF NOT EXISTS gps_log (
    id BIGSERIAL PRIMARY KEY,
    car_id TEXT NOT NULL,
    at TIMESTAMPTZ NOT NULL,
    lat DOUBLE PRECISION NOT NULL,
    lng DOUBLE PRECISION NOT NULL,
    soc DOUBLE PRECISION,
    odometer_km DOUBLE PRECISION,
    speed_kmh DOUBLE PRECISION
);
CREATE INDEX IF NOT EXISTS gps_log_car_idx ON gps_log (car_id, at);
CREATE TABLE IF NOT EXISTS charge_log (
    id BIGSERIAL PRIMARY KEY,
    car_id TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    ended_at TIMESTAMPTZ,
    kind TEXT NOT NULL DEFAULT '',
    soc_start DOUBLE PRECISION,
    soc_end DOUBLE PRECISION,
    power_min DOUBLE PRECISION,
    power_max DOUBLE PRECISION,
    power_sum DOUBLE PRECISION NOT NULL DEFAULT 0,
    power_n INTEGER NOT NULL DEFAULT 0,
    lat DOUBLE PRECISION,
    lng DOUBLE PRECISION
);
CREATE INDEX IF NOT EXISTS charge_log_car_idx ON charge_log (car_id, started_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS cars_did_idx ON cars (did) WHERE did IS NOT NULL AND did <> '';
CREATE TABLE IF NOT EXISTS members (
    max_user_id TEXT NOT NULL,
    car_id TEXT NOT NULL REFERENCES cars(id),
    role TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (max_user_id, car_id)
);
CREATE TABLE IF NOT EXISTS push_subscriptions (
    user_id TEXT PRIMARY KEY,
    subscription JSONB NOT NULL
);
CREATE TABLE IF NOT EXISTS push_online_watches (
    user_id TEXT NOT NULL REFERENCES push_subscriptions(user_id) ON DELETE CASCADE,
    car_id TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(user_id, car_id),
    FOREIGN KEY(user_id, car_id) REFERENCES members(max_user_id, car_id) ON DELETE CASCADE
);
ALTER TABLE push_online_watches ADD COLUMN IF NOT EXISTS next_attempt TIMESTAMPTZ NOT NULL DEFAULT now();
CREATE TABLE IF NOT EXISTS access_invites (
    car_id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL,
    code_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    FOREIGN KEY (owner_id, car_id) REFERENCES members(max_user_id, car_id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS vehicle_holds (
    car_id TEXT PRIMARY KEY,
    max_user_id TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    next_at TIMESTAMPTZ NOT NULL,
    FOREIGN KEY (max_user_id, car_id) REFERENCES members(max_user_id, car_id) ON DELETE CASCADE
);
ALTER TABLE vehicle_holds ADD COLUMN IF NOT EXISTS minutes INTEGER NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS pair_codes (
    code_hash TEXT PRIMARY KEY,
    car_id TEXT NOT NULL REFERENCES cars(id),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ
);
CREATE TABLE IF NOT EXISTS pins (
    max_user_id TEXT PRIMARY KEY,
    pin_hash TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT false,
    skip_seconds INTEGER NOT NULL DEFAULT 0,
    fails INTEGER NOT NULL DEFAULT 0,
    lock_until TIMESTAMPTZ,
    lock_step INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS web_devices (
    id TEXT PRIMARY KEY,
    pubkey TEXT NOT NULL UNIQUE,
    challenge TEXT NOT NULL DEFAULT '',
    challenge_exp TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS webauthn_creds (
    cred_id TEXT PRIMARY KEY,
    max_user_id TEXT NOT NULL,
    device_id TEXT NOT NULL,
    data BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS webauthn_creds_user_device_idx ON webauthn_creds (max_user_id, device_id);
`

// PG is the Postgres Store.
type PG struct {
	pool  *pgxpool.Pool
	mu    sync.Mutex
	cache codeCache
}

func Open(ctx context.Context, url string) (*PG, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	p := &PG{pool: pool}
	if err := p.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return p, nil
}

func (p *PG) migrate(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, schema)
	return err
}

func (p *PG) Enroll(ctx context.Context, fingerprint string) (string, string, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return "", "", err
	}
	var carID string
	err = p.pool.QueryRow(ctx, `SELECT id FROM cars WHERE fingerprint = $1`, fp).Scan(&carID)
	if errors.Is(err, pgx.ErrNoRows) {
		carID = ""
		err = nil
	}
	if err != nil {
		return "", "", err
	}
	code, err := newID()
	if err != nil {
		return "", "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	carID, err = p.cache.put(fp, carID, code, time.Now())
	if err != nil {
		return "", "", err
	}
	return carID, code, nil
}

func (p *PG) Lookup(_ context.Context, code string) (string, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cache.lookup(code, time.Now())
}

func (p *PG) Pair(ctx context.Context, code, maxUserID string) (string, string, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return "", "", err
	}
	p.mu.Lock()
	carID, fp, err := p.cache.take(code, time.Now())
	p.mu.Unlock()
	if err != nil {
		return "", "", err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, `
		INSERT INTO cars (id, fingerprint) VALUES ($1, $2)
		ON CONFLICT (fingerprint) DO UPDATE SET fingerprint = cars.fingerprint
		RETURNING id`, carID, fp).Scan(&carID)
	if err != nil {
		return "", "", err
	}
	if _, err = tx.Exec(ctx, `SELECT id FROM cars WHERE id = $1 FOR UPDATE`, carID); err != nil {
		return "", "", err
	}
	var taken bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE car_id = $1 AND role = 'owner' AND max_user_id <> $2)`, carID, user).Scan(&taken); err != nil {
		return "", "", err
	}
	if taken {
		return "", "", ErrTaken
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO members (max_user_id, car_id, role) VALUES ($1, $2, 'owner')
		ON CONFLICT DO NOTHING`, user, carID); err != nil {
		return "", "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return carID, fp, nil
}

func (p *PG) Adopt(ctx context.Context, fingerprint, maxUserID string) (string, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return "", err
	}
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return "", err
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var carID string
	err = tx.QueryRow(ctx, `
		INSERT INTO cars (id, fingerprint) VALUES ($1, $2)
		ON CONFLICT (fingerprint) DO UPDATE SET fingerprint = cars.fingerprint
		RETURNING id`, id, fp).Scan(&carID)
	if err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `SELECT id FROM cars WHERE id = $1 FOR UPDATE`, carID); err != nil {
		return "", err
	}
	var taken bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM members WHERE car_id = $1 AND role = 'owner' AND max_user_id <> $2)`, carID, user).Scan(&taken)
	if err != nil {
		return "", err
	}
	if taken {
		return "", ErrTaken
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO members (max_user_id, car_id, role) VALUES ($1, $2, 'owner')
		ON CONFLICT DO NOTHING`, user, carID); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return carID, nil
}

func (p *PG) Confirmed(ctx context.Context, fingerprint string) (bool, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return false, nil
	}
	var ok bool
	err = p.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM members m
			JOIN cars c ON c.id = m.car_id
			WHERE c.fingerprint = $1
		)`, fp).Scan(&ok)
	return ok, err
}

func (p *PG) Owns(ctx context.Context, maxUserID, carID string) (bool, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return false, err
	}
	var ok bool
	err = p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE max_user_id = $1 AND car_id = $2)`, user, carID).Scan(&ok)
	return ok, err
}

func (p *PG) Cars(ctx context.Context, maxUserID string) ([]Membership, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return nil, err
	}
	rows, err := p.pool.Query(ctx, `
		SELECT m.car_id, m.role, c.fingerprint
		FROM members m
		JOIN cars c ON c.id = m.car_id
		WHERE m.max_user_id = $1
		ORDER BY m.created_at`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Membership
	for rows.Next() {
		var row Membership
		if err := rows.Scan(&row.CarID, &row.Role, &row.Fingerprint); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (p *PG) Touch(ctx context.Context, fingerprint, did string) (string, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return "", err
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO cars (id, fingerprint) VALUES ($1, $2) ON CONFLICT (fingerprint) DO NOTHING`, id, fp); err != nil {
		return "", err
	}
	var carID string
	var stored *string
	if err := tx.QueryRow(ctx, `SELECT id, did FROM cars WHERE fingerprint = $1 FOR UPDATE`, fp).Scan(&carID, &stored); err != nil {
		return "", err
	}
	if did == "" || (stored != nil && *stored == did) {
		if err := tx.Commit(ctx); err != nil {
			return "", err
		}
		return carID, nil
	}
	if stored != nil && *stored != did {
		return "", ErrDID
	}
	var otherID string
	err = tx.QueryRow(ctx, `SELECT id FROM cars WHERE did = $1 AND fingerprint <> $2 FOR UPDATE`, did, fp).Scan(&otherID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if otherID != "" {
		var shared bool
		err = tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM members a
				JOIN members b ON b.max_user_id = a.max_user_id
				WHERE a.car_id = $1 AND b.car_id = $2
			)`, carID, otherID).Scan(&shared)
		if err != nil {
			return "", err
		}
		if !shared {
			return "", ErrDID
		}
		if _, err = tx.Exec(ctx, `UPDATE cars SET did = NULL WHERE id = $1`, otherID); err != nil {
			return "", err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE cars SET did = $1 WHERE id = $2 AND did IS NULL`, did, carID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return "", ErrDID
		}
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrDID
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return carID, nil
}

func (p *PG) Model(ctx context.Context, carID string) (string, error) {
	var model string
	err := p.pool.QueryRow(ctx, `SELECT model FROM cars WHERE id = $1`, carID).Scan(&model)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return model, err
}

func (p *PG) SetModel(ctx context.Context, carID, model string) error {
	model = strings.ToLower(strings.TrimSpace(model))
	if carID == "" || model == "" {
		return nil
	}
	_, err := p.pool.Exec(ctx, `UPDATE cars SET model = $1 WHERE id = $2`, model, carID)
	return err
}

func (p *PG) Title(ctx context.Context, carID string) (string, error) {
	var title string
	err := p.pool.QueryRow(ctx, `SELECT title FROM cars WHERE id = $1`, carID).Scan(&title)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return title, err
}

func (p *PG) SetTitle(ctx context.Context, carID, title string) error {
	if !ValidTitle(title) {
		return ErrTitle
	}
	_, err := p.pool.Exec(ctx, `UPDATE cars SET title = $1 WHERE id = $2`, title, carID)
	return err
}

func (p *PG) MarkSeen(ctx context.Context, fingerprint string) error {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return nil
	}
	_, err = p.pool.Exec(ctx, `UPDATE cars SET seen_at = now() WHERE fingerprint = $1 AND seen_at IS NULL`, fp)
	return err
}

func (p *PG) Seen(ctx context.Context, fingerprint string) (bool, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return false, nil
	}
	var seen bool
	err = p.pool.QueryRow(ctx, `SELECT seen_at IS NOT NULL FROM cars WHERE fingerprint = $1`, fp).Scan(&seen)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return seen, err
}

func (p *PG) Fingerprint(ctx context.Context, carID string) (string, error) {
	var fp string
	err := p.pool.QueryRow(ctx, `SELECT fingerprint FROM cars WHERE id = $1`, carID).Scan(&fp)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return fp, err
}

var _ Store = (*Memory)(nil)
var _ Store = (*PG)(nil)
