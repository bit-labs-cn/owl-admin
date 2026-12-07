package sms_provider

import (
	"fmt"
	"testing"
)

func TestIsFrequencyError(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{fmt.Errorf("other error"), false},
		{fmt.Errorf("aliyun_pnvs send failed: [biz.FREQUENCY] check frequency failed"), true},
		{FrequencyError("aliyun_pnvs", 60), true},
	}
	for _, tc := range cases {
		if got := IsFrequencyError(tc.err); got != tc.want {
			t.Fatalf("IsFrequencyError(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
