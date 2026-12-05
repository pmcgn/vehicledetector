package train

import (
	"math/rand/v2"
	"strings"
	"testing"

	"vehicledetector/internal/store"
)

var names = [2]string{"car1", "car2"}

func samples(days []string, perDay int) []Sample {
	r := rand.New(rand.NewPCG(3, 4))
	var out []Sample
	for _, day := range days {
		for i := range perDay {
			s := Sample{Day: day, Night: i%2 == 1}
			for spot := range 2 {
				occ := (i/2>>spot)&1 == 1
				s.Marks[spot] = store.Empty
				if occ {
					s.Marks[spot] = store.Occupied
				}
				s.Features[spot] = point(r, occ, 32)
			}
			out = append(out, s)
		}
	}
	return out
}

func TestBuildAndGates(t *testing.T) {
	data := samples([]string{"2026-01-01", "2026-01-02", "2026-01-03"}, 80)
	models, m, err := Build(data, names, 0.9)
	if err != nil {
		t.Fatal(err)
	}
	if m.Pictures != 240 || m.Days != 3 || m.Cases != [4]bool{true, true, true, true} {
		t.Fatalf("%+v", m)
	}
	if f := (store.Gates{MinPictures: 200, MinAccuracy: 0.99, MaxUnknown: 0.05}).Check(m, names); len(f) != 0 {
		t.Fatal(f)
	}
	for spot := range 2 {
		if m.Spots[spot].Total != 240 || models[spot] == nil {
			t.Fatalf("every picture must be scored once: %+v", m.Spots[spot])
		}
	}
	if got := Regression(data, models, 0.9); got.Spots[0].DayAccuracy() != 1 {
		t.Fatalf("%+v", got.Spots[0])
	}
}

func TestUnclearAndDark(t *testing.T) {
	data := samples([]string{"d1", "d2"}, 40)
	data[0].Marks[0] = store.Unclear
	data[1].Dark[1] = true
	_, m, err := Build(data, names, 0.9)
	if err != nil {
		t.Fatal(err)
	}
	if m.Pictures != 79 || m.Spots[0].Total != 79 || m.Spots[1].Total != 80 || m.Spots[1].Unknown < 1 {
		t.Fatalf("%+v", m)
	}
}

func TestMissingExamplesFailWithAMessage(t *testing.T) {
	_, _, err := Build(samples([]string{"d1"}, 40), names, 0.9)
	if err == nil || !strings.Contains(err.Error(), "2 days") {
		t.Fatal(err)
	}
	data := samples([]string{"d1", "d2"}, 40)
	for i := range data {
		if data[i].Day == "d2" {
			data[i].Marks[1] = store.Empty
		}
	}
	_, _, err = Build(data, names, 0.9)
	if err == nil || !strings.Contains(err.Error(), "car2") || !strings.Contains(err.Error(), "occupied") || !strings.Contains(err.Error(), "d1") {
		t.Fatal(err)
	}
}
