package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/originals"
)

func TestDuplicatesScreenRemovesOnlyAfterTickAndConfirmation(t *testing.T) {
	dir := t.TempDir()
	store, err := database.NewSQLiteStore(filepath.Join(dir, "test.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	// The contents differ, so that no test can move a file.
	kept, other := filepath.Join(dir, "kept.avi"), filepath.Join(dir, "a_rather_long_name_of_a_video_for_a_phone.avi")
	for path, text := range map[string]string{kept: "one", other: "two"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveDuplicate(context.Background(), database.Duplicate{Path: other, SameAs: kept, FileHash: "h", DriveRoot: "D:\\", Size: 3, RunID: 7}); err != nil {
		t.Fatal(err)
	}
	var m tea.Model = newDuplicatesModel(originals.New(store, 92, true, nil), 7, subcommandLogger())
	settle := func(cmd tea.Cmd) {
		for cmd != nil {
			msg := cmd()
			if batch, ok := msg.(tea.BatchMsg); ok {
				msg = batch[0]()
			}
			m, cmd = m.Update(msg)
		}
	}
	press := func(key string) duplicatesModel {
		next, cmd := m.(duplicatesModel).updateKey(key)
		m = next
		settle(cmd)
		return m.(duplicatesModel)
	}
	settle(m.Init())
	for _, width := range []int{40, 120} {
		m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		if w, h := lipgloss.Width(m.View()), lipgloss.Height(m.View()); w > width || h > 24 {
			t.Errorf("%d columns: the screen takes %dx%d", width, w, h)
		}
	}
	if got := m.(duplicatesModel); len(got.items) != 1 || len(got.selected()) != 0 || !strings.Contains(m.View(), "kept.avi") {
		t.Fatalf("items %+v, want one that is not ticked, with the one that stays\n%s", got.items, m.View())
	}
	if got := press("enter"); got.state != originalsList || got.message == "" {
		t.Error("Enter without a tick must only explain what to do")
	}
	press(" ")
	if got := press("enter"); got.state != originalsConfirm {
		t.Fatal("no confirmation asked")
	}
	if got := press("enter"); got.state != originalsList || len(got.failures) != 0 {
		t.Error("Enter must not confirm")
	}
	press("enter")
	if got := press("y"); got.removed != 0 || len(got.failures) != 1 || got.state != originalsList {
		t.Errorf("removed %d, failures %v", got.removed, got.failures)
	}
}
