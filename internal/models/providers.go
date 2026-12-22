package models

// Provider is a company whose models an entry can call, with what an entry
// for it holds. It is an offer to a form and nothing more: an entry is
// checked by Check alone, and may name any endpoint and any key.
type Provider struct {
	// Name is how the provider is told from the others.
	Name string
	// Label is its name on a screen.
	Label string
	// Adapter speaks the provider's API, at Endpoint.
	Adapter  string
	Endpoint string
	// Key is the name its key is kept under when nobody chooses another.
	Key string
}

// Providers returns the providers a form offers by name. Each speaks an API
// one of the adapters does. The base addresses are the providers' own.
func Providers() []Provider {
	return []Provider{
		{"anthropic", "Anthropic (Claude)", AdapterAnthropic, "https://api.anthropic.com", "provider.anthropic"},
		{"openai", "OpenAI (GPT)", AdapterResponses, "https://api.openai.com/v1", "provider.openai"},
		{"google", "Google (Gemini)", AdapterChatCompletions, "https://generativelanguage.googleapis.com/v1beta/openai", "provider.google"},
		{"xai", "xAI (Grok)", AdapterChatCompletions, "https://api.x.ai/v1", "provider.xai"},
		{"openrouter", "OpenRouter", AdapterChatCompletions, "https://openrouter.ai/api/v1", "provider.openrouter"},
		{"mistral", "Mistral", AdapterChatCompletions, "https://api.mistral.ai/v1", "provider.mistral"},
		{"deepseek", "DeepSeek", AdapterChatCompletions, "https://api.deepseek.com/v1", "provider.deepseek"},
		{"groq", "Groq", AdapterChatCompletions, "https://api.groq.com/openai/v1", "provider.groq"},
	}
}
