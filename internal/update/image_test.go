package update

import "testing"

func TestImageIsTheReleasesOwnTag(t *testing.T) {
	if got := Image("0.1.4479"); got != "" {
		t.Errorf("Image with empty default ImageRepo = %q, want empty", got)
	}
	old := ImageRepo
	ImageRepo = "ghcr.io/example/app"
	t.Cleanup(func() { ImageRepo = old })
	for in, want := range map[string]string{
		"0.1.4479":  "ghcr.io/example/app:0.1.4479",
		"v0.1.4479": "ghcr.io/example/app:0.1.4479",
	} {
		if got := Image(in); got != want {
			t.Errorf("Image(%q) = %q, want %q", in, got, want)
		}
	}
}
