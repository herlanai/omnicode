package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"omnicode/internal/ui"
)

func TestAIBackupEmptyRefreshAndDeletedRestore(t *testing.T) {
	a := newApp(t.TempDir())
	store, err := openProjectStore(filepath.Join(t.TempDir(), "backups.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	a.projects = store
	a.showAIBackups(a.root, true)
	view := ui.NewTester(a.backupView, 1180, 760)
	if !view.HasText("暂无 AI 审批前的备份") || !view.HasText("新建文件、手动保存及“完全控制”模式不生成审批备份。") {
		t.Fatal("empty state does not explain scope")
	}
	bounds, ok := view.Find("暂无 AI 审批前的备份")
	if !ok || bounds.X < 24 || bounds.Y < 50 || bounds.W <= 0 || bounds.X+bounds.W > 1156 {
		t.Fatalf("empty state padding: %+v", bounds)
	}
	path := filepath.Join(a.root, "restorable.txt")
	if err := os.WriteFile(path, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	before := &aiFile{[]byte("original"), 0644}
	after := &aiFile{[]byte("changed"), 0644}
	if err = a.applyApprovedChange(a.root, aiChange{Path: "restorable.txt", Before: before, After: after}); err != nil {
		t.Fatal(err)
	}
	if err = a.applyApprovedChange(a.root, aiChange{Path: "restorable.txt", Before: after}); err != nil {
		t.Fatal(err)
	}
	if err = view.Click("刷新备份"); err != nil {
		t.Fatal(err)
	}
	if len(a.backups.versions) != 2 || !view.HasText("恢复已删除的文件") {
		t.Fatal("refresh did not load persisted deleted versions", a.backups.err)
	}
	older := a.backups.versions[1]
	label := time.Unix(0, older.created).Format("2006-01-02 15:04:05.000") + " · 修改前 · restorable.txt"
	if err = view.Click(label); err != nil {
		t.Fatal(err)
	}
	if a.backups.diff.New.String() != "original" || a.backups.current != nil {
		t.Fatal("version selection did not update preview")
	}
	if err = view.Click("恢复已删除的文件"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatalf("deleted restore: %q %v", data, err)
	}
}

func TestAIBackupLoadErrorDoesNotShowEmptyState(t *testing.T) {
	a := newApp(t.TempDir())
	a.showAIBackups(a.root, true)
	view := ui.NewTester(a.backupView, 1180, 760)
	if !view.HasText("未能加载备份") || !view.HasText("本地备份数据库不可用") || view.HasText("暂无 AI 审批前的备份") {
		t.Fatal("storage error presented as an empty history")
	}
}

func TestAIBackupRestoreRefusesUnsavedAndRedirectedFiles(t *testing.T) {
	for _, kind := range []string{"unsaved", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			a := newApp(t.TempDir())
			store, err := openProjectStore(filepath.Join(t.TempDir(), "backups.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer store.db.Close()
			a.projects = store
			path := filepath.Join(a.root, "note.txt")
			if err := os.WriteFile(path, []byte("original"), 0644); err != nil {
				t.Fatal(err)
			}
			if err = a.applyApprovedChange(a.root, aiChange{Path: "note.txt", Before: &aiFile{[]byte("original"), 0644}, After: &aiFile{[]byte("changed"), 0644}}); err != nil {
				t.Fatal(err)
			}
			a.showAIBackups(path, false)
			if kind == "unsaved" {
				a.open(path)
				a.current().state.Buffer.Set("unsaved")
			} else {
				external := filepath.Join(t.TempDir(), "external")
				put(t, external, "external")
				if err = os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(external, path); err != nil {
					t.Fatal(err)
				}
			}
			if err = a.restoreAIBackup(); err == nil {
				t.Fatal("unsafe restore allowed")
			}
			data, err := os.ReadFile(path)
			expected := "changed"
			if kind == "symlink" {
				expected = "external"
			}
			if err != nil || string(data) != expected {
				t.Fatal("refused restore mutated file", string(data), err)
			}
		})
	}
}
