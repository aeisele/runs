package main

import (
	"testing"

	"runs/internal/model"
)

func TestInspect(t *testing.T) {
	data := []byte(`<component><configuration name="Demo" type="Application"><option name="MAIN_CLASS_NAME" value="example.Main"/></configuration><configuration name="Other" type="Plugin"/></component>`)
	for _, path := range []string{".run/Demo.run.xml", ".idea/runConfigurations/Demo.xml"} {
		specs, ds, err := inspect(path, data)
		if err != nil || len(ds) > 0 || len(specs) != 2 || specs[0].Status != model.Deferred || reasons(specs[0].Diagnostics) != "-" || reasons(specs[1].Diagnostics) != "E_UNSUPPORTED_TYPE(type)" {
			t.Fatalf("scan %s: %v %+v %+v", path, err, ds, specs)
		}
		if settings(specs[0]) != "JVM main, make" || settings(specs[1]) != "-" {
			t.Fatal("unexpected execution settings")
		}
	}
	specs, ds, err := inspect(".run/Demo.run.xml", []byte("<malformed>"))
	if err != nil || len(specs) > 0 || reasons(ds) != "E_INVALID_XML" {
		t.Fatal(err, ds, specs)
	}
}
