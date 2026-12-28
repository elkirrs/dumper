package template

import (
	"strconv"
	"testing"
	"time"
)

func TestGetTemplateFileName(t *testing.T) {
	tests := []struct {
		name string
		data TemplateData
		want func(time.Time) string
	}{
		{
			name: "default template used when empty",
			data: TemplateData{
				Server:   "web",
				Database: "site",
			},
			want: func(now time.Time) string { return "web_site_" + now.Format("2006.01.02") },
		},
		{
			name: "custom template with date and time",
			data: TemplateData{
				Server:   "web",
				Database: "site",
				Template: "{%srv%}_{%db%}_{%date%}_{%time%}",
			},
			want: func(now time.Time) string { return "web_site_" + now.Format("2006.01.02_15-04-05") },
		},
		{
			name: "custom template with timestamp",
			data: TemplateData{
				Server:   "web",
				Database: "site",
				Template: "{%srv%}_{%db%}_{%ts%}",
			},
			want: func(now time.Time) string { return "web_site_" + strconv.FormatInt(now.Unix(), 10) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := time.Now()
			got := GetTemplateFileName(tt.data)
			after := time.Now()
			for candidate := before.Truncate(time.Second); !candidate.After(after); candidate = candidate.Add(time.Second) {
				if got == tt.want(candidate) {
					return
				}
			}
			t.Errorf("GetTemplateFileName() = %q; expected a name generated between %s and %s", got, before, after)
		})
	}
}
