// 本文件验证 SQLite 事务批量存盘及 WAL 同步模式配置。
package storage

import (
	"path/filepath"
	"testing"
)

func TestOpenUsesNormalSyncWithWAL(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	var journalMode string
	if err := db.db.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}
	var syncMode int
	if err := db.db.QueryRow(`PRAGMA synchronous`).Scan(&syncMode); err != nil {
		t.Fatalf("PRAGMA synchronous: %v", err)
	}
	// SQLite: 0=OFF, 1=NORMAL, 2=FULL
	if syncMode != 1 {
		t.Fatalf("synchronous = %d, want 1 (NORMAL)", syncMode)
	}
}

func TestSaveNpcDataBatch(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	records := []NpcDataRecord{
		{NpcKey: "shop1-0", DataType: "goods", JSONData: []byte(`{"potion":1}`)},
		{NpcKey: "shop1-0", DataType: "prices", JSONData: []byte(`{"1":100}`)},
		{NpcKey: "shop2-3", DataType: "goods", JSONData: []byte(`{"sword":2}`)},
	}
	if err := db.SaveNpcDataBatch(records); err != nil {
		t.Fatalf("SaveNpcDataBatch: %v", err)
	}

	for _, want := range records {
		got, err := db.LoadNpcData(want.NpcKey, want.DataType)
		if err != nil {
			t.Fatalf("LoadNpcData(%s,%s): %v", want.NpcKey, want.DataType, err)
		}
		if string(got) != string(want.JSONData) {
			t.Fatalf("LoadNpcData(%s,%s) = %q, want %q", want.NpcKey, want.DataType, got, want.JSONData)
		}
	}
}
