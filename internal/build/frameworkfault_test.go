package build

import (
	"strings"
	"testing"
)

const codewareLog = `[INFO - 2026-12-09T23:31:45Z] Compiling 3 files:
r6/scripts/patchwire/hello/hello.reds
red4ext/plugins/Codeware/Scripts/Codeware.Global.reds
[ERROR - 2026-12-09T23:31:45Z] error[OVERRIDE_RETURN_TYPE_MISMATCH]: override return type mismatch
 --> /g/Cyberpunk 2077/red4ext/plugins/Codeware/Scripts/Codeware.Global.reds:42168:24
      |
42168 |     public native func GetInnerNode(index: Int32) -> script_ref<X>

note: overridden method is declared here
 --> /g/Cyberpunk 2077/red4ext/plugins/Codeware/Scripts/Codeware.Global.reds:42188:24

[ERROR - 2026-12-09T23:31:45Z] error[DUP_FN_ANN]: this annotation duplicates an existing method
 --> /g/Cyberpunk 2077/red4ext/plugins/Codeware/Scripts/Codeware.UI.reds:10:13
`

func TestFrameworkFaults(t *testing.T) {
	f := FrameworkFaults(codewareLog)
	if len(f) != 1 || f[0].Plugin != "Codeware" || f[0].Errors != 2 {
		t.Fatalf("faults = %+v", f)
	}
	if !strings.Contains(f[0].Sentence, "issues/70") || !strings.Contains(f[0].Sentence, "not in your mods") {
		t.Fatalf("sentence = %s", f[0].Sentence)
	}
	if got := attribute(codewareLog, "r6/scripts/patchwire", []string{"hello"}); len(got) != 0 {
		t.Fatalf("the file list blamed a mod: %v", got)
	}
}
