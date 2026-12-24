package diagram

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const docs = "../../docs"

// The architecture diagram in the README is exported from a Draw.io file,
// once for light pages and once for dark ones. This fails when the file
// was changed and the images were not exported again: run `just diagram`
// and commit them.
//
// CI also exports the file itself and sets DIAGRAM_DIR to where it put
// the images, to prove that the file still exports.
func TestArchitectureImagesAreOfTheirSource(t *testing.T) {
	dir := filepath.Join(docs, "img")
	if other := os.Getenv("DIAGRAM_DIR"); other != "" {
		dir = other
	}
	for _, name := range []string{"architecture-light.svg", "architecture-dark.svg"} {
		svg := filepath.Join(dir, name)
		differences, err := Differences(filepath.Join(docs, "architecture.drawio"), svg)
		if err != nil {
			t.Error(err)
			continue
		}
		if len(differences) > 0 {
			t.Errorf("%s is not of docs/architecture.drawio as it stands; run `just diagram` and commit the images:\n  %s",
				svg, strings.Join(differences, "\n  "))
		}
	}
}

func TestTheReadmeShowsTheDiagram(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"docs/img/architecture-light.svg", "docs/img/architecture-dark.svg"} {
		if !strings.Contains(string(readme), name) {
			t.Errorf("README.md does not show %s", name)
		}
	}
}

const source = `<mxfile><diagram id="d"><mxGraphModel><root>
<mxCell id="0" /><mxCell id="1" parent="0" />
<mxCell id="a" value="Box" style="rounded=1;" vertex="1" parent="1"><mxGeometry x="10" y="20" width="100" height="40" as="geometry" /></mxCell>
%s
</root></mxGraphModel></diagram></mxfile>`

// image writes an SVG holding a copy of the diagram, as Draw.io does.
func image(t *testing.T, diagram string) string {
	t.Helper()
	escaped := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(diagram)
	path := filepath.Join(t.TempDir(), "image.svg")
	if err := os.WriteFile(path, []byte(`<svg xmlns="http://www.w3.org/2000/svg" content="`+escaped+`"><g/></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func file(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "diagram.drawio")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDifferences(t *testing.T) {
	original := strings.Replace(source, "%s", "", 1)
	// Draw.io writes attributes in another order; that is no difference.
	reordered := strings.Replace(original,
		`<mxCell id="a" value="Box" style="rounded=1;" vertex="1" parent="1">`,
		`<mxCell parent="1" vertex="1" id="a" style="rounded=1;" value="Box">`, 1)
	moved := strings.Replace(original, `x="10"`, `x="50"`, 1)
	renamed := strings.Replace(original, `value="Box"`, `value="Circle"`, 1)
	added := strings.Replace(source, "%s", `<mxCell id="b" value="New" vertex="1" parent="1" />`, 1)

	cases := []struct {
		name, source, image string
		want                string
	}{
		{"the same", original, original, ""},
		{"attributes in another order", original, reordered, ""},
		{"a box moved", moved, original, "d/a has changed"},
		{"a box renamed", renamed, original, "d/a has changed"},
		{"a box added", added, original, "d/b is in the source and not in the image"},
		{"a box removed", original, added, "d/b is in the image and no longer in the source"},
	}
	for _, tc := range cases {
		got, err := Differences(file(t, tc.source), image(t, tc.image))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		joined := strings.Join(got, "; ")
		if (tc.want == "") != (len(got) == 0) || !strings.Contains(joined, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, joined, tc.want)
		}
	}

	plain := filepath.Join(t.TempDir(), "plain.svg")
	_ = os.WriteFile(plain, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><g/></svg>`), 0o644)
	if _, err := Differences(file(t, original), plain); err == nil {
		t.Error("an image with no diagram inside was accepted")
	}
}
