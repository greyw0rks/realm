package guard

import "testing"

func TestDeterministicReport(t *testing.T) {
	target := "gno.land/r/realm/test/v1"
	in := Input{Target: target, Files: map[string]string{
		"b.gno": "package example\n",
		"a.gno": "package example\nfunc Review(cur realm) {}\n",
	}}
	first, err := Analyze(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Findings) != 2 || first.Findings[0].Rule != "RG005" || first.Findings[0].Line != 2 {
		t.Fatalf("unexpected findings %+v", first.Findings)
	}
	h1, _, _ := Artifact(first)
	again, err := Analyze(in)
	if err != nil {
		t.Fatal(err)
	}
	h2, _, _ := Artifact(again)
	if h1 != h2 {
		t.Fatal("equivalent reports differ")
	}
	in.Files["a_test.gno"] = "package example\n"
	if SourceHash(in.Files) != first.SourceHash {
		t.Fatal("test file was included in production source digest")
	}
}

func TestRejectsInvalidInputs(t *testing.T) {
	for _, in := range []Input{
		{Target: "https://example.com", Files: map[string]string{"a.gno": "package example\n"}},
		{Target: "gno.land/r/realm/test/v1", Files: map[string]string{"../a.gno": "package example\n"}},
		{Target: "gno.land/r/realm/test/v1", Files: map[string]string{"a_test.gno": "package example\n"}},
	} {
		if _, err := Analyze(in); err == nil {
			t.Fatalf("unexpected acceptance of %+v", in)
		}
	}
}
