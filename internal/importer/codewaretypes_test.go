package importer

import (
	"strings"
	"testing"
)

func TestCodewareTypesUsed(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"air traffic fix", "let d: ref<ResourceDepot> = GameInstance.GetResourceDepot();\nlet t = new ResourceToken();\nWorldStateSystem.Get(game);", "ResourceDepot,ResourceToken,WorldStateSystem"},
		{"generic word as a variable", "let Point = 3; let x = Point + 1;", ""},
		{"inside a string", `let s = "a: ResourceDepot";`, ""},
		{"own declaration", "public class ResourceDepot {}\nlet d: ref<ResourceDepot>;", ""},
		{"vanilla types", "let p: ref<PlayerPuppet>; let v: Vector4; GameInstance.GetPlayerSystem(g);", ""},
	}
	for _, c := range cases {
		if got := strings.Join(codewareTypesUsed(c.src), ","); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if len(codewareTypes) < 1000 {
		t.Fatalf("only %d Codeware types loaded", len(codewareTypes))
	}
}
