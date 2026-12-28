package matrix

const (
	scannerInitialBufferSize = 64 * 1024
	scannerMaxBufferSize     = 16 * 1024 * 1024

	attrConversationID    = "conversation.id"
	attrGenAIConversation = "gen_ai.conversation.id"
	attrUsageIn           = "gen_ai.usage.input_tokens"
	attrUsageOut          = "gen_ai.usage.output_tokens"
	attrUsageCost         = "gen_ai.usage.cost"
	attrCopilotCost       = "github.copilot.cost"
	attrToolName          = "gen_ai.tool.name"
	attrResolvedCommand   = "resolved_command"
	attrArguments         = "arguments"
	attrToolCallArguments = "gen_ai.tool.call.arguments"
	attrFunctionArgs      = "function_args"
	nameAPIError          = "api_error"
	nameAPIRequest        = "api_request"
	nameAgentCall         = "agent_call"
	nameExecuteTool       = "execute_tool"
	effectNone            = "none"
)
