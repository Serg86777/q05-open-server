package store

import "testing"

func TestValidTitle(t *testing.T) {
	ok := []string{"B216", "б216", "Ёлка", "ПавелАвто1", "A"}
	bad := []string{"", " ", "B 216", "B-216", "машина!", "абвгдежзикл", "🚗", "name\n", "ёлка ", " tenchars!"}
	for _, name := range ok {
		if !ValidTitle(name) {
			t.Fatalf("want ok %q", name)
		}
	}
	for _, name := range bad {
		if ValidTitle(name) {
			t.Fatalf("want reject %q", name)
		}
	}
	if ValidTitle("абвгдежзик") != true {
		t.Fatal("ten cyrillic letters")
	}
}
