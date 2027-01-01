package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/types"
)

func TestRenderStatsShowsSizesPerCodec(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.English) })
	ctx := context.Background()
	store, err := database.NewSQLiteStore(filepath.Join(t.TempDir(), "c.db"), subcommandLogger())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const gb = 1 << 30
	for hash, rec := range map[string]types.Record{
		"a": {OriginalSize: 600 * gb, ConvertedSize: 300 * gb, TargetCodec: "hevc"},
		"b": {OriginalSize: 200 * gb, ConvertedSize: 50 * gb, TargetCodec: "av1"},
	} {
		if err := store.UpdateRecord(ctx, `D:\`, hash, rec); err != nil {
			t.Fatal(err)
		}
	}
	for lang, header := range map[string]string{
		"en": "Converted to    Files     Before      After   Saved",
		"fr": "Converti en  Fichiers      Avant      Après   Gagné",
	} {
		i18n.Set(lang)
		var out strings.Builder
		if err := RenderStats(ctx, &out, store, ""); err != nil {
			t.Fatal(err)
		}
		for _, line := range []string{
			header,
			"H265 (HEVC)         1   600.0 GB   300.0 GB   300.0 GB (50.0%)",
			"AV1                 1   200.0 GB    50.0 GB   150.0 GB (75.0%)",
			"Total               2   800.0 GB   350.0 GB   450.0 GB (56.2%)",
		} {
			if lang == "fr" {
				line = strings.ReplaceAll(line, "GB", "Go")
			}
			if !strings.Contains(out.String(), line+"\n") {
				t.Errorf("%s: missing %q in:\n%s", lang, line, out.String())
			}
		}
	}
}
