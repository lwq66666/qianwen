package store

const (
	ResearchAgentKey  = "research_agent"
	ResearchAgentName = "调研 Agent"
	WritingAgentKey   = "writing_agent"
	WritingAgentName  = "写作校对 Agent"
)

func IsTaskAgentKey(key string) bool {
	return key == ResearchAgentKey || key == WritingAgentKey
}

func AgentDisplayName(key string) string {
	switch key {
	case ProjectManagerAgentKey:
		return ProjectManagerAgentName
	case ResearchAgentKey:
		return ResearchAgentName
	case WritingAgentKey:
		return WritingAgentName
	default:
		return key
	}
}
