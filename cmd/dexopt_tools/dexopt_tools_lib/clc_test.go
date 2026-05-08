package dexopt_tools_lib

import (
	"testing"
)

// A simple mock for Context to test CLC encoding
func TestEncodeClc(t *testing.T) {
	ctx := &Context{
		SharedLibraries: map[string]*SharedLibrary{
			"libA": {
				Name: "libA",
				Path: DevicePath("/system/framework/libA.jar"),
				Deps: []string{},
			},
			"libB": {
				Name: "libB",
				Path: DevicePath("/system/framework/libB.jar"),
				Deps: []string{"libA"},
			},
		},
		Fs: &mockFsForProps{hostRoot: "/mock_host"},
	}

	classpath := []DevicePath{DevicePath("/system/framework/foo.jar"), DevicePath("/system/framework/bar.jar")}

	// Test on device
	res, files, err := EncodeClc(ctx, classpath, []string{"libB"}, false)
	if err != nil {
		t.Fatal(err)
	}

	expected := "PCL[/system/framework/foo.jar:/system/framework/bar.jar]{PCL[/system/framework/libB.jar]{PCL[/system/framework/libA.jar]}}"
	if res != expected {
		t.Errorf("expected %q, got %q", expected, res)
	}

	expectedFiles := []string{"/mock_host/system/framework/libB.jar", "/mock_host/system/framework/libA.jar"}
	if len(files) != len(expectedFiles) {
		t.Errorf("expected %d files, got %d", len(expectedFiles), len(files))
	} else {
		for i, f := range files {
			if f != expectedFiles[i] {
				t.Errorf("expected file %d to be %q, got %q", i, expectedFiles[i], f)
			}
		}
	}

	// Test on host
	resHost, filesHost, err := EncodeClc(ctx, classpath, []string{"libB"}, true)
	if err != nil {
		t.Fatal(err)
	}

	expectedHost := "PCL[/system/framework/foo.jar:/system/framework/bar.jar]{PCL[/mock_host/system/framework/libB.jar]{PCL[/mock_host/system/framework/libA.jar]}}"
	if resHost != expectedHost {
		t.Errorf("expected %q, got %q", expectedHost, resHost)
	}

	if len(filesHost) != len(expectedFiles) {
		t.Errorf("expected %d files on host, got %d", len(expectedFiles), len(filesHost))
	} else {
		for i, f := range filesHost {
			if f != expectedFiles[i] {
				t.Errorf("expected file %d on host to be %q, got %q", i, expectedFiles[i], f)
			}
		}
	}
}

func TestEncodeSharedLibraries_MissingLib(t *testing.T) {
	ctx := &Context{
		SharedLibraries: map[string]*SharedLibrary{},
	}

	_, _, err := EncodeSharedLibraries(ctx, []string{"missingLib"}, false)
	if err == nil {
		t.Errorf("expected error for missing library")
	}
}
