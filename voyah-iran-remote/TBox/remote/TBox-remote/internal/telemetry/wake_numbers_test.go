package telemetry

import "testing"

func TestWakeNumberFormats(t *testing.T) {
	for _, v := range []string{"۰۹۳۵۸۶۲۴۴۱۱", "٠٩٣٥٨٦٢٤٤١١", "09358624411", "+989358624411", "00989358624411", "989358624411", "+98 (935) 862-4411"} {
		if got := WakeNumber(v); got != "+989358624411" {
			t.Fatalf("%q => %q", v, got)
		}
	}
	for _, v := range []string{"", "1000", "Service", "+98935862441x", "++989358624411", "093586244110", "9358624411"} {
		if got := WakeNumber(v); got != "" {
			t.Fatalf("accepted %q", v)
		}
	}
	if _, err := WakeNumbers([]string{"1", "2", "3"}); err == nil {
		t.Fatal("more than two")
	}
	got, err := WakeNumbers([]string{"۰۹۳۵۸۶۲۴۴۱۱", "+989358624411"})
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
}
