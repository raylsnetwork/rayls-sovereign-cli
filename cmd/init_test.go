package cmd

import (
	"testing"

	"github.com/raylsnetwork/rayls-sovereign-cli/internal/docker"
)

// Regression: `rayls init --full` on pulled images used to resolve to NO public
// chain, so the contracts service got no PUBLIC_CHAIN_ID and the published
// 3.0.1 deploy aborted with "PUBLIC_CHAIN_ID not set". Every flag combination
// must resolve to a public chain, and to a preset that actually exists.
func TestResolvePublicChainPreset(t *testing.T) {
	cases := []struct {
		name  string
		flag  string
		full  bool
		local bool
		want  string
	}{
		{name: "bare init (lean, pulled)", want: "rayls-testnet"},
		{name: "lean --local", local: true, want: "local"},
		{name: "--full on pulled images", full: true, want: "local"},
		{name: "--full --local", full: true, local: true, want: "local"},
		{name: "explicit flag wins over the lean default", flag: "local", want: "local"},
		{name: "explicit flag wins over the --full default", flag: "rayls-testnet", full: true, want: "rayls-testnet"},
		{name: "explicit flag wins over the --local default", flag: "rayls-testnet", local: true, want: "rayls-testnet"},
		{name: "explicit flag wins over --full --local", flag: "rayls-testnet", full: true, local: true, want: "rayls-testnet"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolvePublicChainPreset(tc.flag, tc.full, tc.local)
			if got != tc.want {
				t.Fatalf("resolvePublicChainPreset(%q, full=%v, local=%v) = %q, want %q", tc.flag, tc.full, tc.local, got, tc.want)
			}
			if _, ok := docker.PublicChainPresets[got]; !ok {
				t.Fatalf("resolved preset %q is not in docker.PublicChainPresets", got)
			}
		})
	}
}

// An unknown preset is passed through untouched so the caller can reject it by
// name; the resolver never silently substitutes a default for a typo.
func TestResolvePublicChainPresetKeepsUnknownFlag(t *testing.T) {
	if got := resolvePublicChainPreset("no-such-chain", true, false); got != "no-such-chain" {
		t.Fatalf("got %q, want the flag value returned unchanged", got)
	}
}
