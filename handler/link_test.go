package handler

import "testing"

func TestManualOpeningRequiresWebLinkWithoutCredentials(t *testing.T) {
	remote := false
	for _, link := range []string{"file:///tmp/test", "javascript:void(0)", "https://login:secret@example.org/", "//example.org/path", "https://:443/path"} {
		req := CreateOpeningRequest{Company: "Demo", Role: "Developer", Location: "BR", Remote: &remote, Link: link, Salary: 1}
		if req.Validate() == nil {
			t.Errorf("creation allowed unsafe link %q", link)
		}
		update := UpdateOpeningRequest{Company: "Demo", Link: link}
		if update.Validate() == nil {
			t.Errorf("update allowed unsafe link %q", link)
		}
	}
	for _, link := range []string{"http://example.org/path", "https://example.org/jobs?id=1"} {
		update := UpdateOpeningRequest{Link: link}
		if err := update.Validate(); err != nil {
			t.Errorf("valid link: %v", err)
		}
	}
}
