package dto

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestCreateLibraryRequestToLibrary_HDDSafeDefaults(t *testing.T) {
	req := &CreateLibraryRequest{Name: "Library", Root: "/books"}

	library := req.ToLibrary()

	if library.ImportBarcodeIsbn == nil || *library.ImportBarcodeIsbn {
		t.Fatalf("ImportBarcodeIsbn default = %v, want false", library.ImportBarcodeIsbn)
	}
	if library.HashFiles == nil || *library.HashFiles {
		t.Fatalf("HashFiles default = %v, want false", library.HashFiles)
	}
	if library.HashPages == nil || *library.HashPages {
		t.Fatalf("HashPages default = %v, want false", library.HashPages)
	}
	if library.RepairExtensions == nil || *library.RepairExtensions {
		t.Fatalf("RepairExtensions default = %v, want false", library.RepairExtensions)
	}
	if library.ConvertToCbz == nil || *library.ConvertToCbz {
		t.Fatalf("ConvertToCbz default = %v, want false", library.ConvertToCbz)
	}
	if library.ScanInterval == nil || *library.ScanInterval != model.ScanIntervalDisabled {
		t.Fatalf("ScanInterval default = %v, want %s", library.ScanInterval, model.ScanIntervalDisabled)
	}
}

func TestCreateLibraryRequestToLibrary_ExplicitHeavyOptionsArePreserved(t *testing.T) {
	enabled := true
	req := &CreateLibraryRequest{
		Name:              "Library",
		Root:              "/books",
		ImportBarcodeIsbn: &enabled,
		HashFiles:         &enabled,
		HashPages:         &enabled,
		RepairExtensions:  &enabled,
		ConvertToCbz:      &enabled,
		ScanInterval:      string(model.ScanIntervalDaily),
	}

	library := req.ToLibrary()

	if library.ImportBarcodeIsbn == nil || !*library.ImportBarcodeIsbn {
		t.Fatalf("ImportBarcodeIsbn explicit value not preserved")
	}
	if library.HashFiles == nil || !*library.HashFiles {
		t.Fatalf("HashFiles explicit value not preserved")
	}
	if library.HashPages == nil || !*library.HashPages {
		t.Fatalf("HashPages explicit value not preserved")
	}
	if library.RepairExtensions == nil || !*library.RepairExtensions {
		t.Fatalf("RepairExtensions explicit value not preserved")
	}
	if library.ConvertToCbz == nil || !*library.ConvertToCbz {
		t.Fatalf("ConvertToCbz explicit value not preserved")
	}
	if library.ScanInterval == nil || *library.ScanInterval != model.ScanIntervalDaily {
		t.Fatalf("ScanInterval explicit value = %v, want %s", library.ScanInterval, model.ScanIntervalDaily)
	}
}
