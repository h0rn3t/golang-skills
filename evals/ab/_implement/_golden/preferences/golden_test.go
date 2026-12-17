package preferences

import "testing"

func TestGoldenPartialChanges(t *testing.T) {
	for _, tc := range []struct {
		patch map[string]any
		want  Settings
	}{
		{map[string]any{}, Settings{"Ann", "123", "reader"}},
		{map[string]any{"phone": nil}, Settings{"Ann", "", "reader"}},
		{map[string]any{"name": "Bo"}, Settings{"Bo", "123", "reader"}},
		{map[string]any{"phone": "456", "name": "Bo"}, Settings{"Bo", "456", "reader"}},
	} {
		got := Settings{"Ann", "123", "reader"}
		if err := Apply(&got, tc.patch); err != nil || got != tc.want {
			t.Errorf("Apply(%v) = %+v, %v, want %+v, nil", tc.patch, got, err, tc.want)
		}
	}
}

func TestGoldenInvalidPatchIsAtomic(t *testing.T) {
	before := Settings{"Ann", "123", "reader"}
	for _, patch := range []map[string]any{
		{"name": "Bo", "role": "admin"}, {"name": "Bo", "phone": 12},
		{"phone": nil, "name": nil}, {"name": ""}, {"Name": "Bo"}, {"other": true},
	} {
		got := before
		if err := Apply(&got, patch); err == nil || got != before {
			t.Errorf("Apply(%v) = %+v, %v, want unchanged settings and an error", patch, got, err)
		}
	}
}
