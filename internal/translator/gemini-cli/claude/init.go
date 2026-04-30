package claude

import (
	. "github.com/superaddmin/SuperCliProxy/v6/internal/constant"
	"github.com/superaddmin/SuperCliProxy/v6/internal/interfaces"
	"github.com/superaddmin/SuperCliProxy/v6/internal/translator/translator"
)

func init() {
	translator.Register(
		Claude,
		GeminiCLI,
		ConvertClaudeRequestToCLI,
		interfaces.TranslateResponse{
			Stream:     ConvertGeminiCLIResponseToClaude,
			NonStream:  ConvertGeminiCLIResponseToClaudeNonStream,
			TokenCount: ClaudeTokenCount,
		},
	)
}
