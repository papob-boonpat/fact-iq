package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateMonth(t *testing.T) {
	cases := map[string]bool{
		"2026-09": true, "2030-01": true,
		"": false, "2026-13": false, "2026-00": false, "2026-9": false,
		"2026-09-01": false, " 2026-09": false, "bad": false,
	}
	for input, valid := range cases {
		assertInput(t, "month", input, ValidateMonth(input), valid)
	}
}

func TestValidateDate(t *testing.T) {
	cases := map[string]bool{
		"2026-09-10": true, "2028-02-29": true,
		"": false, "2026-02-30": false, "2026-9-1": false,
		"2026-09": false, "2026-09-10T00:00:00Z": false, "bad": false,
	}
	for input, valid := range cases {
		assertInput(t, "date", input, ValidateDate(input), valid)
	}
}

func TestLoginRequestValidate(t *testing.T) {
	cases := []struct {
		req   LoginRequest
		valid bool
	}{
		{LoginRequest{Username: "admin", Password: "x"}, true},
		{LoginRequest{Username: "admin", Password: " "}, true},
		{LoginRequest{Username: "", Password: "x"}, false},
		{LoginRequest{Username: "   ", Password: "x"}, false},
		{LoginRequest{Username: "admin", Password: ""}, false},
		{LoginRequest{Username: strings.Repeat("u", maxUsernameBytes+1), Password: "x"}, false},
		{LoginRequest{Username: "admin", Password: strings.Repeat("p", maxPasswordBytes+1)}, false},
	}
	for _, c := range cases {
		assertInput(t, "login", c.req.Username, c.req.Validate(), c.valid)
	}
}

func assertInput(t *testing.T, kind, input string, err error, valid bool) {
	t.Helper()
	var inputErr *InputError
	switch {
	case valid && err != nil:
		t.Errorf("%s %q: unexpected error %v", kind, input, err)
	case !valid && !errors.As(err, &inputErr):
		t.Errorf("%s %q: want InputError, got %v", kind, input, err)
	}
}
