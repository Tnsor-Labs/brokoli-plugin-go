package config

import (
	"strings"
	"testing"
)

type settings struct {
	Name Text            `json:"name"`
	Size Number          `json:"size"`
	Fast Flag            `json:"fast"`
	Conf map[string]Text `json:"conf"`
}

func TestDecode(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want settings
		err  string
	}{
		{`{"name":"a","size":3,"fast":true,"timeout":60}`, settings{Name: "a", Size: 3, Fast: true}, ""},
		{`{"name":7,"size":"3","fast":"true"}`, settings{Name: "7", Size: 3, Fast: true}, ""},
		{`{"size":"${param.size}","fast":"${param.fast}"}`, settings{}, ""},
		{`{"nmae":"a"}`, settings{}, `unknown field "nmae"`},
		{`{"size":"many"}`, settings{}, "not a whole number"},
		{`{"fast":"yes"}`, settings{}, "not true or false"},
		{`{"conf":{"a":{"b":1}}}`, settings{}, "not a text"},
		{`[]`, settings{}, "the config of the step"},
	} {
		var got settings
		err := Decode([]byte(tc.in), &got)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%s: %v, want %q", tc.in, err, tc.err)
			}
			continue
		}
		if err != nil || got.Name != tc.want.Name || got.Size != tc.want.Size || got.Fast != tc.want.Fast {
			t.Errorf("%s: %+v, %v", tc.in, got, err)
		}
	}
}

func TestOneOf(t *testing.T) {
	if !OneOf("a", "a", "b") || !OneOf("${param.mode}", "a") || OneOf("c", "a", "b") {
		t.Error("a value is allowed if it is in the list, or not known yet")
	}
}

func TestRestore(t *testing.T) {
	var got settings
	if err := Restore(nil, &got); err != nil {
		t.Error(err)
	}
	if err := Restore([]byte(`{"size":2}`), &got); err != nil || got.Size != 2 {
		t.Errorf("%+v, %v", got, err)
	}
	if err := Restore([]byte(`{`), &got); err == nil {
		t.Error("a state that cannot be read is ignored")
	}
}
