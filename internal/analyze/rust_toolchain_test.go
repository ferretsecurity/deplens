package analyze

import "testing"

func TestRustToolchainSelectors(t *testing.T) {
	for _, tc := range []struct{ file, text, want string }{
		{"rust-toolchain", "1.90.0\r\n", "1.90.0"},
		{"rust-toolchain", "beta", "beta"},
		{"rust-toolchain", "[toolchain]\nchannel='stable'", "stable"},
		{"rust-toolchain.toml", "# compiler\n[toolchain]\nchannel='nightly-2024-02-29'\ncomponents=['clippy']", "nightly-2024-02-29"},
		{"rust-toolchain.toml", "toolchain.channel='1.92'", "1.92"},
		{"rust-toolchain.toml", "stable", ""},
		{"rust-toolchain.toml", "[Toolchain]\nchannel='stable'", ""},
		{"rust-toolchain.toml", "[toolchain]\nchannel='stable'\npath='local'", ""},
		{"rust-toolchain.toml", "[toolchain]\nchannel='stable'\nchannel='beta'", ""},
		{"rust-toolchain.toml", "[toolchain]\nchannel=1.92", ""},
		{"rust-toolchain", "stable\nnightly", ""},
		{"rust-toolchain", "nightly-2025-02-29", ""},
		{"rust-toolchain", "$VERSION", ""},
	} {
		result, err := (toolVersionParser{}).Analyze(tc.file, []byte(tc.text))
		if err != nil || result.Recognized != (tc.want != "") {
			t.Errorf("%q: %+v %v", tc.text, result, err)
			continue
		}
		if tc.want != "" && (len(result.Dependencies) != 1 || result.Dependencies[0].VersionConstraint != tc.want || result.Dependencies[0].Raw != tc.want) {
			t.Errorf("%q: %+v", tc.text, result)
		}
	}
}
