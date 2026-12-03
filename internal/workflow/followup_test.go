package workflow

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestFollowupConfigDefaults (follow-up plan, section 3; rulings R36, R50
// and ruling 10): a config that names neither setting, as every config
// before the follow-up, reads others_may_answer as on, so a human keeps
// answering a request addressed to another human (R49's behaviour), and
// provisioning_grants as off, so no admin may grant an agent the right to
// provision until one turns it on. A config that names them reads as
// named, and a config without them stores neither. Guards
// authority_defaults (others_may_answer) and grants_default_off.
func TestFollowupConfigDefaults(t *testing.T) {
	old := Basic()
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"others_may_answer", "provisioning_grants"} {
		if strings.Contains(string(b), f) {
			t.Errorf("a config without the setting stores %q", f)
		}
	}
	if !old.OthersMayAnswerOn() {
		t.Error("others_may_answer reads off in a config that does not name it; R50 makes it on when absent")
	}
	if old.ProvisioningGrantsOn() {
		t.Error("provisioning_grants reads on in a config that does not name it; it is off until an admin turns it on")
	}

	on, off := true, false
	named := Basic()
	named.OthersMayAnswer, named.ProvisioningGrants = &off, &on
	if named.OthersMayAnswerOn() || !named.ProvisioningGrantsOn() {
		t.Errorf("named settings read as others_may_answer %v, provisioning_grants %v; want false, true",
			named.OthersMayAnswerOn(), named.ProvisioningGrantsOn())
	}
	b, err = json.Marshal(named)
	if err != nil {
		t.Fatal(err)
	}
	var back Config
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.OthersMayAnswerOn() || !back.ProvisioningGrantsOn() {
		t.Errorf("the settings do not survive a round trip: %s", b)
	}
}
