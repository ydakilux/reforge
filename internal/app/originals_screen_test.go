package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/originals"
	"github.com/ydakilux/reforge/internal/types"
)

// originalsFixture has two originals of run 7 and one of run 3. Every copy
// fails the check, so that no test can move a file.
func originalsFixture(t *testing.T) originalsModel {
	t.Helper()
	dir := t.TempDir()
	store, err := database.NewSQLiteStore(filepath.Join(dir, "test.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := os.Mkdir(filepath.Join(dir, "REFORGED"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, run := range []int64{7, 7, 3} {
		rec := types.Record{
			SourcePath: filepath.Join(dir, fmt.Sprintf("video%d.avi", i)), Output: filepath.Join(dir, "REFORGED", fmt.Sprintf("video%d.mp4", i)),
			OriginalSize: 100, ConvertedSize: 40, RunID: run, ConvertedAt: time.Now().UTC().Format(time.RFC3339),
		}
		for path, size := range map[string]int{rec.SourcePath: 100, rec.Output: 40} {
			if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := store.UpdateRecord(context.Background(), "D:\\", fmt.Sprint("hash", i), rec); err != nil {
			t.Fatal(err)
		}
	}
	f := originals.New(store, 92, true, func(context.Context, string, string) string { return "too short" })
	m := newOriginalsModel(f, 7, subcommandLogger())
	m.width, m.height = 80, 24
	return settle(m, m.Init())
}

// settle runs the commands of the screen until it waits for a key.
func settle(m originalsModel, cmd tea.Cmd) originalsModel {
	for cmd != nil {
		var next tea.Model
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			msg = batch[0]() // without the clock that redraws the progress
		}
		next, cmd = m.Update(msg)
		m = next.(originalsModel)
	}
	return m
}

func press(m originalsModel, keys ...string) originalsModel {
	for _, k := range keys {
		next, cmd := m.updateKey(k)
		m = settle(next.(originalsModel), cmd)
	}
	return m
}

func TestOriginalsScreenMovesOnlyAfterTickAndConfirmation(t *testing.T) {
	m := originalsFixture(t)
	if len(m.shown) != 2 || len(m.selected()) != 0 {
		t.Fatalf("shown %d, ticked %d; want 2 of this run and none ticked", len(m.shown), len(m.selected()))
	}
	if m = press(m, "enter"); m.state != originalsList || m.message == "" {
		t.Error("Enter without a tick must only explain what to do")
	}
	if m = press(m, " ", "enter"); m.state != originalsConfirm {
		t.Fatal("no confirmation asked")
	}
	if m = press(m, "enter"); m.state != originalsList || m.failed+m.moved != 0 {
		t.Error("Enter must not confirm the move")
	}
	m = press(m, "enter", "y")
	if m.failed != 1 || m.moved != 0 || len(m.shown) != 2 {
		t.Errorf("failed %d, moved %d, shown %d; want the original with a bad copy left in place", m.failed, m.moved, len(m.shown))
	}
	if m = press(m, "home"); !strings.Contains(m.View(), "too short") {
		t.Error("the reason is not shown")
	}
}

func TestOriginalsScreenForgetsTicksOutsideTheList(t *testing.T) {
	m := press(originalsFixture(t), "tab", "a")
	if len(m.selected()) != 3 {
		t.Fatalf("ticked %d of all runs, want 3", len(m.selected()))
	}
	if m = press(m, "tab"); len(m.ticked) != 2 {
		t.Errorf("ticked %d after going back to this run, want 2", len(m.ticked))
	}
}

func TestOriginalsScreenFitsTheTerminal(t *testing.T) {
	m := originalsFixture(t)
	for _, state := range []originalsState{originalsLoading, originalsList, originalsConfirm, originalsMoving} {
		m.state = state
		view := m.View()
		if h, w := lipgloss.Height(view), lipgloss.Width(view); h >= m.height || w >= m.width {
			t.Errorf("state %d is %d x %d in a terminal of %d x %d", state, w, h, m.width, m.height)
		}
	}
}

func TestProgressFollowsTheDataCopied(t *testing.T) {
	m := originalsFixture(t)
	m.ticked[m.shown[0].ID], m.ticked[m.shown[1].ID] = true, true
	m = press(m, "enter")
	next, _ := m.updateKey("y")
	m = next.(originalsModel)
	for _, width := range []int{44, 100} {
		m.width = width
		m.copying.Store(nil)
		if view := m.View(); !strings.Contains(view, "Video 1 of 2") || !strings.Contains(view, " 0 %") {
			t.Errorf("before the copy:\n%s", view)
		}
		m.copying.Store(&originals.Progress{ID: m.queue[0], Copied: 20, Size: 40})
		if view := m.View(); !strings.Contains(view, "25 %") || !strings.Contains(view, "Copying to D:\\, 20 B of 40 B") {
			t.Errorf("half of the first of two:\n%s", view)
		}
	}
}
