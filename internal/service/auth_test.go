package service

import "testing"

func TestPasswordRules(t *testing.T) {
	for password, want := range map[string]bool{"Good123!": true, "good123!": false, "GOOD123!": false, "GoodPass!": false, "Good1234": false, "Ab1!": false} {
		if valid(password) != want {
			t.Errorf("unexpected validity for %q", password)
		}
	}
}
