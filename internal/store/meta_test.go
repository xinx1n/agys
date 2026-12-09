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
}
