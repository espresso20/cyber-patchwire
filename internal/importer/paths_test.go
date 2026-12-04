package importer

import (
	"strings"
	"testing"
)

func TestClassifyPathsArchiveXL(t *testing.T) {
	v := ClassifyPaths([]string{"archive/pc/mod/a.archive", "resources/a.xl"})
	if v.OK || v.Kind != KindArchiveXL || len(v.Reasons) != 1 || !strings.HasPrefix(v.Reasons[0], "Needs ArchiveXL (.xl files)") {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestClassifyPathsPlainArchiveIsOK(t *testing.T) {
	v := ClassifyPaths([]string{"archive/pc/mod/a.archive", "readme.txt"})
	if !v.OK || v.Kind != KindArchive || len(v.Reasons) != 0 {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestClassifyPathsCET(t *testing.T) {
	v := ClassifyPaths([]string{"bin/x64/plugins/cyber_engine_tweaks/mods/x/init.lua"})
	if v.OK || v.Kind != KindCET || !strings.HasPrefix(v.Reasons[0], "Needs Cyber Engine Tweaks") {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestClassifyPathsRedscriptAndMixed(t *testing.T) {
	if v := ClassifyPaths([]string{"r6/scripts/x/a.reds"}); !v.OK || v.Kind != KindRedscript {
		t.Fatalf("redscript = %+v", v)
	}
	if v := ClassifyPaths([]string{"r6/scripts/x/a.reds", "archive/pc/mod/a.archive"}); !v.OK || v.Kind != KindMixed {
		t.Fatalf("mixed = %+v", v)
	}
}

func TestClassifyPathsOtherGame(t *testing.T) {
	v := ClassifyPaths([]string{"Data/Skyrim.esp"})
	if v.OK || !v.OtherGame || len(v.Reasons) != 1 || v.Reasons[0] != otherGameReason {
		t.Fatalf("verdict = %+v", v)
	}
}
