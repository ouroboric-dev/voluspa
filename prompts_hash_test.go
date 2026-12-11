// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"
)

// legacyPromptHashes pins each prompt of software/prompts/, with the jormungandr step whose steps/<step>/prompt.md is
// its byte-for-byte copy (spec §3.12 of the process library). Until slice 3 retires this pack the same bytes live
// twice, and jormungandr's prompts_test.go pins the same twelve hashes: a change in either repo fails that repo's own
// CI until the other is changed on purpose.
var legacyPromptHashes = []struct{ file, step, sha256 string }{
	{"design.md", "design", "a38e7b6197460e46e92ac51bba71c377d95804bdd4f4c489a65149d15a1f6122"},
	{"spec.md", "spec", "f9cc47a5af102afda32c6b94c638a2948c98e4bc7f3ffd134756833cf25b9e21"},
	{"conformance.md", "conformance", "e2bd0d7cf85313bb817580cdbdf04f158149e7b233377efff11128d323b917c4"},
	{"plan.md", "plan", "1219adeb500e38629aa898297a070b02945c72ce19fcd82b8a67e39805878180"},
	{"reuse-review.md", "reuse-review", "bc4c236cbc7866171918578b47621f6fc67c63315b9afe3735317b89f296667a"},
	{"ui-outline.md", "ui-outline", "d466bb35439376db33bab3dae6cb1d7c8dbbba3ec516e63ea7e5dc56f231aa12"},
	{"ui-recipes.md", "ui-recipes", "59231c0964b25d158cb9cb0aa0dd9c5875d4422a672bf09df82aeeb73ccc1bee"},
	{"ui-screen.md", "ui-screen", "a71ab9dc4cc5fd604817a40928b27e6d1c00fa2788c7905e3b77261b1207455a"},
	{"retro.md", "retro", "0044fa22a3a5342e5acddd6fb9903ddd14fe462b87640d9802dde49a761b7be9"},
	{"reviewer-spec.md", "spec-compliance", "dd5f85ea8cc25042c2fbd624b85220bb54e06371d1d1d723fe823de814ab7a70"},
	{"reviewer-simplicity.md", "simplicity", "9caf77e32bd68cc3fd29aed8aa031e6b9b736b2a3acc164741557ce38a42d014"},
	{"reviewer-quality.md", "quality", "c8f08b0bb82ccdb8041f722eda31699b0c71179fe9edd4970cb815d5a495d12f"},
}

func TestEachLegacyPromptIsTheLibraryPromptByteForByte(t *testing.T) {
	for _, p := range legacyPromptHashes {
		sum := sha256.Sum256([]byte(prompt(t, p.file)))
		if got := hex.EncodeToString(sum[:]); got != p.sha256 {
			t.Errorf("software/prompts/%s changed: sha256 %s, pinned %s. The jormungandr copy is steps/%s/prompt.md "+
				"(spec §3.12); both must change together: change that file the same way and update both repos' hash tables",
				p.file, got, p.sha256, p.step)
		}
	}
	files, err := filepath.Glob(filepath.Join(softwareDir, "prompts", "*.md"))
	if err != nil || len(files) != len(legacyPromptHashes) {
		t.Errorf("software/prompts holds %d files (%v), the table pins %d", len(files), err, len(legacyPromptHashes))
	}
}
