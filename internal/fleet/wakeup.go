package fleet

import (
	"context"
	"log"
	"time"

	"q05/internal/mqtt"
	"q05/internal/vehicle"
)

// WakeOnAppLogin sends one wake-up to each of the user's command-ready cars.
func (s *Service) WakeOnAppLogin(ctx context.Context, user string) {
	cars, err := s.DB.Cars(ctx, user)
	if err != nil {
		log.Printf("app wake-up cars: %v", err)
		return
	}
	for _, car := range cars {
		sess := s.MQTT.SessionByFP(car.Fingerprint)
		if sess == nil {
			log.Printf("RemoteWakeUp skipped car_id=%q: no MQTT command session", car.CarID)
			continue
		}
		sess.Mu.Lock()
		ready := sess.DID != "" && sess.SessionKey != ""
		sess.Mu.Unlock()
		if !ready {
			sess.Logf("RemoteWakeUp skipped car_id=%q: MQTT login incomplete", car.CarID)
			continue
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := s.wakeCar(ctx, user, car.CarID, sess); err != nil {
				sess.Logf("RemoteWakeUp not sent car_id=%q: %v", car.CarID, err)
			}
		}()
	}
}

func (s *Service) wakeCar(ctx context.Context, user, carID string, active *mqtt.Session) error {
	sess, did, key, err := s.OwnedSession(ctx, user, carID)
	if err != nil {
		return err
	}
	if sess != active || did == "" || key == "" {
		return ErrOffline
	}
	topics, err := s.MQTT.CommandTopics(sess, false)
	if err != nil {
		return err
	}
	plain, err := vehicle.Build(did, vehicle.Request{Code: vehicle.RemoteWakeUp, Confirm: true})
	if err != nil {
		return err
	}
	body, err := vehicle.Wire(did, "", key, plain)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.MQTT.SessionByFP(sess.FP) != sess {
		return ErrOffline
	}
	if err := s.MQTT.PublishTo(sess, topics[0], body); err != nil {
		return err
	}
	sess.Logf("command sent user_id=%q car_id=%q topic=%q body=%s", user, carID, topics[0], plain)
	return nil
}
