package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type CommandSend struct {
	ActionID, CarID, Code, RequestID, Status string
	Ambiguous                                bool
}

func actionStatus(row CommandLog, sends []CommandSend) string {
	if row.Finished && len(sends) < row.Expected {
		return "incomplete"
	}
	for _, s := range sends {
		if s.Status == "rejected" {
			return "rejected"
		}
	}
	for _, s := range sends {
		if s.Status == "unknown" {
			return "unknown"
		}
	}
	if len(sends) < row.Expected {
		return "pending"
	}
	for _, s := range sends {
		if s.Status != "confirmed" {
			return "pending"
		}
	}
	return "confirmed"
}

func (m *Memory) CreateAction(_ context.Context, row CommandLog) (string, error) {
	id, err := newID()
	if err != nil {
		return "", err
	}
	row.ID = id
	row.Status = "pending"
	row.At = time.Now().UTC()
	row.UpdatedAt = row.At
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cmds = append(m.cmds, row)
	return id, nil
}
func (m *Memory) refreshAction(id string) {
	for i := range m.cmds {
		if m.cmds[i].ID != id {
			continue
		}
		var sends []CommandSend
		for _, s := range m.sends {
			if s.ActionID == id {
				sends = append(sends, s)
			}
		}
		next := actionStatus(m.cmds[i], sends)
		if next != m.cmds[i].Status {
			if m.cmds[i].Status == "unknown" && (next == "confirmed" || next == "rejected") {
				m.cmds[i].Late = true
			}
			m.cmds[i].Status = next
			m.cmds[i].UpdatedAt = time.Now().UTC()
		}
		return
	}
}
func (m *Memory) BeginCommandSend(_ context.Context, actionID, carID, code, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	exists := false
	for _, a := range m.cmds {
		if a.ID == actionID && a.CarID == carID {
			exists = true
		}
	}
	if !exists {
		return false, errors.New("action not found")
	}
	allow := !m.commandBarriers[carID+"\x00"+code]
	for _, s := range m.sends {
		if s.RequestID == id {
			return false, errors.New("duplicate request")
		}
		if s.CarID == carID && s.Code == code && (s.Ambiguous || s.Status == "pending" || s.Status == "unknown") {
			allow = false
		}
	}
	m.sends = append(m.sends, CommandSend{ActionID: actionID, CarID: carID, Code: code, RequestID: id, Status: "pending"})
	return allow, nil
}
func (m *Memory) MarkCommandAmbiguous(_ context.Context, carID, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.commandBarriers == nil {
		m.commandBarriers = make(map[string]bool)
	}
	m.commandBarriers[carID+"\x00"+code] = true
	return nil
}
func (m *Memory) ResolveCommandSend(_ context.Context, carID, code, id, status string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.sends {
		s := &m.sends[i]
		if s.CarID == carID && s.Code == code && s.RequestID == id && (s.Status == "pending" || s.Status == "unknown") {
			s.Status = status
			m.refreshAction(s.ActionID)
			break
		}
	}
	return nil
}
func (m *Memory) UnknownCommandSend(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.sends {
		s := &m.sends[i]
		if s.RequestID == id && s.Status == "pending" {
			s.Status = "unknown"
			s.Ambiguous = true
			m.refreshAction(s.ActionID)
			break
		}
	}
	return nil
}
func (m *Memory) FinishCommandAction(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.cmds {
		if m.cmds[i].ID == "" {
			continue
		}
		if m.cmds[i].ID == id {
			m.cmds[i].Finished = true
			m.refreshAction(id)
			break
		}
	}
	return nil
}
func (m *Memory) RecoverCommandActions(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.sends {
		if m.sends[i].Status == "pending" {
			m.sends[i].Status = "unknown"
			m.sends[i].Ambiguous = true
		}
	}
	for i := range m.cmds {
		if m.cmds[i].ID == "" {
			continue
		}
		if m.cmds[i].ID != "" && !m.cmds[i].Finished {
			m.cmds[i].Finished = true
		}
		m.refreshAction(m.cmds[i].ID)
	}
	return nil
}

func (p *PG) CreateAction(ctx context.Context, row CommandLog) (string, error) {
	id, err := newID()
	if err != nil {
		return "", err
	}
	_, err = p.pool.Exec(ctx, `INSERT INTO command_log(action_id,car_id,max_user_id,name,code,label,at,status,updated_at,expected) VALUES($1,$2,$3,$4,$5,$6,now(),'pending',now(),$7)`, id, row.CarID, row.UserID, cleanName(row.Name), row.Code, row.Label, row.Expected)
	return id, err
}
func (p *PG) BeginCommandSend(ctx context.Context, actionID, carID, code, id string) (bool, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var exists bool
	err = tx.QueryRow(ctx, `SELECT true FROM command_log WHERE action_id=$1 AND car_id=$2 FOR UPDATE`, actionID, carID).Scan(&exists)
	if err != nil {
		return false, err
	}
	var ambiguous bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM command_send WHERE car_id=$1 AND code=$2 AND (ambiguous OR status IN ('pending','unknown'))) OR EXISTS(SELECT 1 FROM command_ambiguity WHERE car_id=$1 AND code=$2)`, carID, code).Scan(&ambiguous)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO command_send(request_id,action_id,car_id,code,status) VALUES($1,$2,$3,$4,'pending')`, id, actionID, carID, code)
	if err != nil {
		return false, err
	}
	return !ambiguous, tx.Commit(ctx)
}
func (p *PG) MarkCommandAmbiguous(ctx context.Context, carID, code string) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO command_ambiguity(car_id,code) VALUES($1,$2) ON CONFLICT DO NOTHING`, carID, code)
	return err
}
func refreshPGAction(ctx context.Context, tx pgx.Tx, id string) error {
	var row CommandLog
	if err := tx.QueryRow(ctx, `SELECT expected,finished,status FROM command_log WHERE action_id=$1 FOR UPDATE`, id).Scan(&row.Expected, &row.Finished, &row.Status); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT status FROM command_send WHERE action_id=$1`, id)
	if err != nil {
		return err
	}
	var sends []CommandSend
	for rows.Next() {
		var s CommandSend
		if err = rows.Scan(&s.Status); err != nil {
			rows.Close()
			return err
		}
		sends = append(sends, s)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	status := actionStatus(row, sends)
	if status != row.Status {
		_, err = tx.Exec(ctx, `UPDATE command_log SET status=$2,updated_at=now(),late=late OR (status='unknown' AND $2 IN ('confirmed','rejected')) WHERE action_id=$1`, id, status)
	}
	return err
}
func (p *PG) changeSend(ctx context.Context, carID, code, id, status string, unknown bool) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var action string
	err = tx.QueryRow(ctx, `SELECT action_id FROM command_send WHERE request_id=$1 AND ($2='' OR car_id=$2) AND ($3='' OR code=$3)`, id, carID, code).Scan(&action)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var locked string
	if err = tx.QueryRow(ctx, `SELECT action_id FROM command_log WHERE action_id=$1 FOR UPDATE`, action).Scan(&locked); err != nil {
		return err
	}
	if unknown {
		_, err = tx.Exec(ctx, `UPDATE command_send SET status='unknown',ambiguous=true WHERE request_id=$1 AND status='pending'`, id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE command_send SET status=$2 WHERE request_id=$1 AND status IN ('pending','unknown')`, id, status)
	}
	if err != nil {
		return err
	}
	if err = refreshPGAction(ctx, tx, action); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (p *PG) ResolveCommandSend(ctx context.Context, carID, code, id, status string) error {
	return p.changeSend(ctx, carID, code, id, status, false)
}
func (p *PG) UnknownCommandSend(ctx context.Context, id string) error {
	return p.changeSend(ctx, "", "", id, "unknown", true)
}
func (p *PG) FinishCommandAction(ctx context.Context, id string) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `UPDATE command_log SET finished=true WHERE action_id=$1`, id)
	if err != nil {
		return err
	}
	if err = refreshPGAction(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (p *PG) RecoverCommandActions(ctx context.Context) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `UPDATE command_send SET status='unknown',ambiguous=true WHERE status='pending'`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE command_log SET finished=true WHERE action_id IS NOT NULL AND NOT finished`)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT action_id FROM command_log WHERE action_id IS NOT NULL AND status IN ('pending','unknown')`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = refreshPGAction(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
