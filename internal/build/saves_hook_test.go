package build

import (
	"errors"
	"os"
	"testing"
)

func TestBackupSavesRunsFirstAndFailureStopsTheBuild(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})

	var order []string
	res, _ := f.build(Options{BackupSaves: func(notify func(string)) error {
		_, err := os.Stat(f.p.StockBackup)
		order = append(order, map[bool]string{true: "after-stock", false: "before-stock"}[err == nil])
		notify("Saves unchanged since the last backup.")
		return nil
	}})
	if res.Status != "ok" || len(order) != 1 || order[0] != "before-stock" {
		t.Fatalf("status %s, order %v", res.Status, order)
	}

	g := newFakeGame(t)
	g.addMod("good", map[string]string{"good.reds": goodReds})
	err := g.buildErr(Options{BackupSaves: func(func(string)) error { return errors.New("disk full") }})
	if err == nil || err.Error() != "disk full" {
		t.Fatalf("err = %v", err)
	}
	if g.sccRuns() != 0 {
		t.Fatal("the compiler ran after the backup failed")
	}
	if _, err := os.Stat(g.p.StockBackup); err == nil {
		t.Fatal("the build touched the stock backup after the backup failed")
	}
}
