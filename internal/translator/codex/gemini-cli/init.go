package geminiCLI

import (
	. "github.com/superaddmin/SuperCliProxy/v6/internal/constant"
	"github.com/superaddmin/SuperCliProxy/v6/internal/interfaces"
	"github.com/superaddmin/SuperCliProxy/v6/internal/translator/translator"
)

func init() {
	translator.Register(
		GeminiCLI,
		Codex,
		ConvertGeminiCLIRequestToCodex,
		interfaces.TranslateResponse{
			Stream:     ConvertCodexResponseToGeminiCLI,
			NonStream:  ConvertCodexResponseToGeminiCLINonStream,
			TokenCount: GeminiCLITokenCount,
		},
	)
}
