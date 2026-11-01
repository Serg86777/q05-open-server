package fleet

import (
	"context"
	"math"
	"time"

	"q05/internal/mqtt"
	"q05/internal/store"
	"q05/internal/vehicle"
)

func (s *Service) RecordCommand(ctx context.Context, user, carID, code, label string) {
	if s.DB == nil || carID == "" || code == "" {
		return
	}
	name, _ := s.DB.PersonName(ctx, user)
	if label == "" {
		label = code
	}
	_ = s.DB.LogCommand(ctx, store.CommandLog{
		CarID: carID, UserID: user, Name: name, Code: code, Label: label, At: time.Now().UTC(),
	})
}

func (s *Service) Observe(sess *mqtt.Session, plain []byte) {
	if s.DB == nil || sess == nil {
		return
	}
	sample := vehicle.ReadSample(plain)
	sess.Mu.Lock()
	carID, fp := sess.CarID, sess.FP
	sess.Mu.Unlock()
	if carID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	now := time.Now().UTC()
	if sample.Lat != nil && sample.Lng != nil && s.wantTrack(fp, now, *sample.Lat, *sample.Lng) {
		_ = s.DB.AddTrack(ctx, store.TrackPoint{
			CarID: carID, At: now, Lat: *sample.Lat, Lng: *sample.Lng,
			SOC: sample.SOC, OdometerKm: sample.OdometerKm, Speed: sample.Speed,
		})
		s.mu.Lock()
		if s.trackAt == nil {
			s.trackAt = map[string]trackMark{}
		}
		s.trackAt[fp] = trackMark{at: now, lat: *sample.Lat, lng: *sample.Lng}
		s.mu.Unlock()
	}
	if sample.Charging == nil {
		return
	}
	_ = s.DB.NoteCharge(ctx, store.ChargeNote{
		CarID: carID, At: now, On: *sample.Charging, Kind: sample.Kind,
		PowerKW: sample.PowerKW, SOC: sample.SOC, Lat: sample.Lat, Lng: sample.Lng,
	})
}

func (s *Service) wantTrack(fp string, now time.Time, lat, lng float64) bool {
	s.mu.Lock()
	prev, ok := s.trackAt[fp]
	s.mu.Unlock()
	if !ok {
		return true
	}
	moved := Haversine(prev.lat, prev.lng, lat, lng)
	if moved >= 0.025 {
		return true
	}
	return now.Sub(prev.at) >= 3*time.Minute && moved >= 0.008
}

func Haversine(lat1, lng1, lat2, lng2 float64) float64 {
	const earth = 6371.0
	r := math.Pi / 180
	dLat := (lat2 - lat1) * r
	dLng := (lng2 - lng1) * r
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*r)*math.Cos(lat2*r)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earth * math.Asin(math.Sqrt(a))
}
