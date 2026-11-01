package vehicle

import (
	"errors"
	"fmt"
)

// Seat is one SeatHeating frame. cmdSeatsControl keeps a single function
// for every seat: Mode 1 is heat, Mode 2 is ventilation. Anything else,
// including 0, is logged as "invalid seat control type" and fails with 1000.
// Each level is the 3-bit request for that seat. 0 is sent on as 6, which
// the seat module reports back as off. A level left at -1 would mean
// "do not touch", but this frame always names both front seats.
type Seat struct {
	LeftHeat  int
	RightHeat int
	LeftVent  int
	RightVent int
	Mode      int
}

func SeatCommand(s Seat) (map[string]any, error) {
	mode, err := seatMode(s)
	if err != nil {
		return nil, err
	}
	left, right := s.LeftHeat, s.RightHeat
	otherLeft, otherRight := s.LeftVent, s.RightVent
	if mode == 2 {
		left, right = s.LeftVent, s.RightVent
		otherLeft, otherRight = s.LeftHeat, s.RightHeat
	}
	if err := seatLevel(left); err != nil {
		return nil, err
	}
	if err := seatLevel(right); err != nil {
		return nil, err
	}
	if otherLeft > 0 || otherRight > 0 {
		return nil, errors.New("подогрев и вентиляция в одной команде")
	}
	return map[string]any{
		"SeatStatus":   mode,
		"lfSeatStatus": left,
		"rfSeatStatus": right,
	}, nil
}

func seatMode(s Seat) (int, error) {
	switch s.Mode {
	case 1, 2:
		return s.Mode, nil
	case 0:
	default:
		return 0, errors.New("режим сиденья")
	}
	heat := s.LeftHeat > 0 || s.RightHeat > 0
	vent := s.LeftVent > 0 || s.RightVent > 0
	if heat && vent {
		return 0, errors.New("подогрев и вентиляция в одной команде")
	}
	if vent {
		return 2, nil
	}
	return 1, nil
}

func seatLevel(level int) error {
	if level < 0 || level > 3 {
		return errors.New("уровень сиденья от 0 до 3")
	}
	return nil
}

func SeatPhrase(s Seat) string {
	return "Сиденья: водитель " + seatSide(s.LeftHeat, s.LeftVent) + ", пассажир " + seatSide(s.RightHeat, s.RightVent)
}

func seatSide(heat, vent int) string {
	if vent > 0 {
		return fmt.Sprintf("вентиляция %d", vent)
	}
	if heat > 0 {
		return fmt.Sprintf("обогрев %d", heat)
	}
	return "выкл"
}
