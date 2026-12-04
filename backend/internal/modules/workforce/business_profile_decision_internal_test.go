package workforce

import (
	"errors"
	"testing"

	"github.com/tesserix/onboarding-service/api/customercontract"
)

// The handler's decision is pinned on its own, apart from the SQL version guard that backs it up.
func TestBusinessProfileDecision(t *testing.T) {
	saved := customercontract.OrganizationProfile{Contact: customercontract.BusinessContact{Phone: "+919876543210", Email: "office@example.test"}}
	other := saved
	other.Contact.Email = "other@example.test"
	at := func(p *customercontract.OrganizationProfile, v int64) customercontract.BusinessProfileView {
		return customercontract.BusinessProfileView{Profile: p, Version: v}
	}
	for _, tc := range []struct {
		name    string
		current customercontract.BusinessProfileView
		in      customercontract.BusinessProfileUpdate
		write   bool
		stale   bool
	}{
		{"first save", at(nil, 0), customercontract.BusinessProfileUpdate{Profile: saved}, true, false},
		{"update at version", at(&saved, 3), customercontract.BusinessProfileUpdate{Profile: other, ExpectedVersion: 3}, true, false},
		{"unchanged", at(&saved, 3), customercontract.BusinessProfileUpdate{Profile: saved, ExpectedVersion: 3}, false, false},
		{"committed retry", at(&saved, 3), customercontract.BusinessProfileUpdate{Profile: saved, ExpectedVersion: 2}, false, false},
		{"stale", at(&saved, 3), customercontract.BusinessProfileUpdate{Profile: other, ExpectedVersion: 2}, false, true},
		{"stale first save", at(&saved, 1), customercontract.BusinessProfileUpdate{Profile: other}, false, true},
		{"future version", at(&saved, 3), customercontract.BusinessProfileUpdate{Profile: other, ExpectedVersion: 4}, false, true},
		{"old equal content", at(&saved, 3), customercontract.BusinessProfileUpdate{Profile: saved, ExpectedVersion: 1}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write, err := businessProfileDecision(tc.current, tc.in)
			if write != tc.write || errors.Is(err, errBusinessProfileVersion) != tc.stale {
				t.Fatalf("write=%v err=%v", write, err)
			}
		})
	}
	if got := businessProfileChanges(&saved, other); len(got) != 1 || got[0] != "contact.email" {
		t.Fatalf("changes = %v", got)
	}
}
