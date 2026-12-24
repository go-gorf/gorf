// Package diagram checks that an image exported from a Draw.io file is of
// that file as it now stands.
//
// Draw.io can put a copy of the diagram inside the SVG it exports
// (--embed-diagram). The copy is compared with the source cell by cell, so
// an image that was not exported again after the source changed is found,
// whatever machine or version of Draw.io drew it.
package diagram

import (
	"encoding/xml"
	"fmt"
	"os"
	"sort"
	"strings"
)

// cell is one shape or connector of a diagram: its attributes and those of
// its geometry, by name.
type cell map[string]string

type mxFile struct {
	Diagrams []struct {
		ID    string `xml:"id,attr"`
		Cells []struct {
			Attrs    []xml.Attr `xml:",any,attr"`
			Geometry struct {
				Attrs []xml.Attr `xml:",any,attr"`
			} `xml:"mxGeometry"`
		} `xml:"mxGraphModel>root>mxCell"`
	} `xml:"diagram"`
}

// cells reads the cells of every page of a Draw.io file, by page and id.
func cells(source []byte) (map[string]cell, error) {
	var file mxFile
	if err := xml.Unmarshal(source, &file); err != nil {
		return nil, err
	}
	out := map[string]cell{}
	for _, d := range file.Diagrams {
		for _, c := range d.Cells {
			attrs := cell{}
			for _, a := range c.Attrs {
				attrs[a.Name.Local] = a.Value
			}
			for _, a := range c.Geometry.Attrs {
				attrs["geometry."+a.Name.Local] = a.Value
			}
			out[d.ID+"/"+attrs["id"]] = attrs
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no diagram found; a compressed file must be saved uncompressed")
	}
	return out, nil
}

// embedded returns the copy of the diagram that Draw.io put in an SVG.
func embedded(svg []byte) ([]byte, error) {
	var root struct {
		Content string `xml:"content,attr"`
	}
	if err := xml.Unmarshal(svg, &root); err != nil {
		return nil, err
	}
	if strings.TrimSpace(root.Content) == "" {
		return nil, fmt.Errorf("the image holds no copy of its diagram: export it with --embed-diagram")
	}
	return []byte(root.Content), nil
}

// Differences says how the diagram inside the image at svgPath differs
// from the Draw.io file at sourcePath. It is empty when the image is of
// the file as it stands.
func Differences(sourcePath, svgPath string) ([]string, error) {
	source, err := os.ReadFile(sourcePath)
	if err != nil {
		return nil, err
	}
	svg, err := os.ReadFile(svgPath)
	if err != nil {
		return nil, err
	}
	want, err := cells(source)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", sourcePath, err)
	}
	copyOf, err := embedded(svg)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", svgPath, err)
	}
	got, err := cells(copyOf)
	if err != nil {
		return nil, fmt.Errorf("%s: the diagram inside it: %w", svgPath, err)
	}

	var out []string
	for id, w := range want {
		g, ok := got[id]
		switch {
		case !ok:
			out = append(out, id+" is in the source and not in the image")
		case !same(w, g):
			out = append(out, id+" has changed in the source since the image was exported")
		}
	}
	for id := range got {
		if _, ok := want[id]; !ok {
			out = append(out, id+" is in the image and no longer in the source")
		}
	}
	sort.Strings(out)
	return out, nil
}

func same(a, b cell) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if other, ok := b[k]; !ok || other != v {
			return false
		}
	}
	return true
}
