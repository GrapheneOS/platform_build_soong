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
	res, err := EncodeClc(ctx, classpath, []string{"libB"}, false)
	if err != nil {
		t.Fatal(err)
	}

	expected := "PCL[/system/framework/foo.jar:/system/framework/bar.jar]{PCL[/system/framework/libB.jar]{PCL[/system/framework/libA.jar]}}"
	if res != expected {
		t.Errorf("expected %q, got %q", expected, res)
	}

	// Test on host
	resHost, err := EncodeClc(ctx, classpath, []string{"libB"}, true)
	if err != nil {
		t.Fatal(err)
	}

	expectedHost := "PCL[/system/framework/foo.jar:/system/framework/bar.jar]{PCL[/mock_host/system/framework/libB.jar]{PCL[/mock_host/system/framework/libA.jar]}}"
	if resHost != expectedHost {
		t.Errorf("expected %q, got %q", expectedHost, resHost)
	}
}

func TestEncodeSharedLibraries_MissingLib(t *testing.T) {
	ctx := &Context{
		SharedLibraries: map[string]*SharedLibrary{},
	}

	_, err := EncodeSharedLibraries(ctx, []string{"missingLib"}, false)
	if err == nil {
		t.Errorf("expected error for missing library")
	}
}
