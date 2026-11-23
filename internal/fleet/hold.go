package fleet

import (
	"context"
	"errors"
	"log"
	"time"

	"q05/internal/store"
)

func (s *Service) SetHoldMinutes(ctx context.Context, user, carID string, minutes int) (time.Time, error) {
	owned, err := s.DB.Owns(ctx, user, carID)
	if err != nil {
		return time.Time{}, err
	}
	if !owned {
		return time.Time{}, ErrNotOwner
	}
	now := time.Now()
	if err := s.DB.SetHoldMinutes(ctx, user, carID, minutes, now); err != nil || minutes == 0 {
		return time.Time{}, err
	}
	fp, err := s.DB.Fingerprint(ctx, carID)
	if err != nil {
		return time.Time{}, err
	}
	if s.MQTT.Online(fp) {
		if err := s.activateHold(ctx, carID); err != nil {
			return time.Time{}, err
		}
	}
	_, until, err := s.DB.HoldSettings(ctx, carID, time.Now())
	return until, err
}

func (s *Service) activateHold(ctx context.Context, carID string) error {
	hold, err := s.DB.ActivateHold(ctx, carID, time.Now())
	if err == nil && !hold.Until.IsZero() {
		s.sendHold(ctx, hold)
	}
	return err
}

func (s *Service) RunHolds(ctx context.Context) {
	since := time.Now()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		s.runDueHolds(ctx, time.Now(), since)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) runDueHolds(ctx context.Context, now, since time.Time) {
	holds, err := s.DB.ClaimHolds(ctx, now, since)
	if err != nil {
		log.Printf("claim vehicle holds: %v", err)
		return
	}
	for _, hold := range holds {
		s.sendHold(ctx, hold)
	}
}

func (s *Service) sendHold(ctx context.Context, hold store.Hold) {
	ctx, cancel := context.WithDeadline(ctx, hold.Until)
	defer cancel()

	_, until, err := s.DB.HoldSettings(ctx, hold.CarID, time.Now())
	if err == nil && until.Equal(hold.Until) {
		_, err = s.askReport(ctx, hold.User, hold.CarID, true)
	}
	if err != nil && !errors.Is(err, ErrOffline) && !errors.Is(err, ErrNotOwner) &&
		!errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		log.Printf("vehicle hold car=%s: %v", hold.CarID, err)
	}
}
