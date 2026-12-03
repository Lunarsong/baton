package workflow

import "testing"

// TestPickupSettings: pick-up is off with no block, reading the default
// times; a block turns it on, each absent time reading its default; a time
// outside its bounds is a violation naming it.
func TestPickupSettings(t *testing.T) {
	cfg := Basic()
	s, on := cfg.PickupSettings()
	if on || s != PickupDefaults {
		t.Fatalf("absent: %+v on %v, want the defaults, off", s, on)
	}
	cfg.Pickup = &Pickup{QuestionS: 600}
	s, on = cfg.PickupSettings()
	if !on || s.QuestionS != 600 || s.AssignedS != PickupDefaults.AssignedS {
		t.Fatalf("set: %+v on %v, want question_s 600, the rest default, on", s, on)
	}
	for _, c := range []struct {
		p     Pickup
		field string
	}{{Pickup{QuestionS: 299}, "pickup.question_s"}, {Pickup{ReviewS: 604801}, "pickup.review_s"},
		{Pickup{AssignedS: -1}, "pickup.assigned_s"}, {Pickup{TakeMaxS: 86401}, "pickup.take_max_s"}, {Pickup{QuestionS: 300}, ""}} {
		cfg.Pickup = &c.p
		var got string
		for _, v := range Validate(cfg) {
			if len(v.Field) > 7 && v.Field[:7] == "pickup." {
				got = v.Field
			}
		}
		if got != c.field {
			t.Errorf("%+v: violation %q, want %q", c.p, got, c.field)
		}
	}
}
