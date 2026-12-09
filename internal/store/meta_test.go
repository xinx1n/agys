package store

import "testing"

func TestMetaStoreCRUD(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	id := "conv-1"
	pinned, err := st.TogglePin(id)
	if err != nil || !pinned {
		t.Fatalf("expected pinned=true, got %v err=%v", pinned, err)
	}
	if err := st.SetSectionOverride(id, "work"); err != nil {
		t.Fatalf("SetSectionOverride failed: %v", err)
	}
	if err := st.SetAlias(id, "自定义别名"); err != nil {
		t.Fatalf("SetAlias failed: %v", err)
	}
	if err := st.SetNote(id, "待验证 Windows"); err != nil {
		t.Fatalf("SetNote failed: %v", err)
	}
	if err := st.SetOverrideDir(id, "/tmp/newdir"); err != nil {
		t.Fatalf("SetOverrideDir failed: %v", err)
	}
	if err := st.SetTags(id, []string{"#文档处理", "待跟进", "文档处理"}); err != nil {
		t.Fatalf("SetTags failed: %v", err)
	}

	all, err := st.LoadAll()
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}
	m := all[id]
	if !m.Pinned || m.SectionOverride != "work" || m.Alias != "自定义别名" || m.OverrideDir != "/tmp/newdir" {
		t.Fatalf("unexpected meta: %+v", m)
	}
	if len(m.Tags) != 2 {
		t.Fatalf("expected 2 deduplicated tags, got %v", m.Tags)
	}

	tags, err := st.ListAllTags()
	if err != nil || len(tags) != 2 {
		t.Fatalf("ListAllTags failed: %v err=%v", tags, err)
	}

	if err := st.SetUIState("group_by_project", "false"); err != nil {
		t.Fatalf("SetUIState failed: %v", err)
	}
	if val, ok, err := st.GetUIState("group_by_project"); err != nil || !ok || val != "false" {
		t.Fatalf("GetUIState failed: val=%q ok=%v err=%v", val, ok, err)
	}

	collapsed := map[string]bool{"/Users/demo/work/a": true, "": true, "/Users/demo/work/b": false}
	if err := st.SaveCollapsedGroups(collapsed); err != nil {
		t.Fatalf("SaveCollapsedGroups failed: %v", err)
	}
	loaded, err := st.LoadCollapsedGroups()
	if err != nil {
		t.Fatalf("LoadCollapsedGroups failed: %v", err)
	}
	if !loaded["/Users/demo/work/a"] || !loaded[""] || loaded["/Users/demo/work/b"] {
		t.Fatalf("unexpected loaded collapsed groups: %+v", loaded)
	}

	// ListTagsForSessions & DeleteSession & PruneOrphans
	_ = st.AddTag("orphan-1", "GhostTag")
	activeTags, err := st.ListTagsForSessions(map[string]bool{id: true})
	if err != nil || len(activeTags) != 2 {
		t.Fatalf("expected 2 active tags, got %+v err=%v", activeTags, err)
	}
	for _, tc := range activeTags {
		if tc.Tag == "GhostTag" {
			t.Fatalf("expected GhostTag to be excluded from activeTags")
		}
	}

	pruned, err := st.PruneOrphans(map[string]bool{id: true})
	if err != nil || pruned != 1 {
		t.Fatalf("expected 1 pruned orphan, got %d err=%v", pruned, err)
	}

	if err := st.DeleteSession(id); err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}
	afterDel, err := st.LoadAll()
	if err != nil || len(afterDel) != 0 {
		t.Fatalf("expected empty store after DeleteSession, got %+v err=%v", afterDel, err)
	}
}
