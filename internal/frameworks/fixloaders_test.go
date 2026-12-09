package frameworks

import (
	"strings"
	"testing"
)

func TestSetOverrides(t *testing.T) {
	in := "WINE REGISTRY Version 2\n\n[Software\\\\Wine\\\\DllOverrides] 1796770554\n#time=1dd\n\"*msvcp140\"=\"native,builtin\"\n\"version\"=\"builtin\"\n\n[Software\\\\Wine\\\\X] 1\n\"a\"=\"b\"\n"
	out := setOverrides(in, []string{"version", "winmm"})
	want := "[Software\\\\Wine\\\\DllOverrides] 1796770554\n#time=1dd\n\"*msvcp140\"=\"native,builtin\"\n\"version\"=\"native,builtin\"\n\"winmm\"=\"native,builtin\"\n\n[Software\\\\Wine\\\\X] 1\n"
	if !strings.Contains(out, want) || strings.Count(out, "\"version\"") != 1 {
		t.Fatalf("got:\n%s", out)
	}
	out = setOverrides("WINE REGISTRY Version 2\n\n[Other] 1\n\"a\"=\"b\"\n", []string{"winmm"})
	if !strings.Contains(out, "\n\n[Software\\\\Wine\\\\DllOverrides] ") || !strings.HasSuffix(out, "\"winmm\"=\"native,builtin\"\n") {
		t.Fatalf("new section:\n%s", out)
	}
}
